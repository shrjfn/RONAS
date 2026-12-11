// Package auth is sign-up, sign-in, refresh, and two-factor verification.
// Passwords are argon2id hashes in account.password. They are not token claims.
package auth

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ronas/api/internal/consent"
	"github.com/ronas/api/internal/domain/roles"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/jwt"
	"github.com/ronas/api/internal/platform/password"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	errInvalid      = errors.New("invalid")
	errUnauthorized = errors.New("unauthorized")
	// errWeakPassword is a new password under the minimum length.
	errWeakPassword = errors.New("weak_password")
	// errEmailTaken is a sign-up with an address that already has an account.
	errEmailTaken = errors.New("email_taken")
	// errConsentRequired is a sign-up without the terms or the 18+ confirmation.
	errConsentRequired = errors.New("consent_required")
	errStore           = errors.New("auth store")
	// errProtected is a change to the super admin account. No route may make it.
	errProtected = errors.New("protected account")
)

// Result is a sign-in, sign-up, refresh, or two-factor verify outcome.
// ChallengeToken is set only when an access token must not be issued yet.
type Result struct {
	User           model.User
	AccessToken    string
	RefreshToken   string
	ChallengeToken string
}

// Service is the identity use cases. It does not write passwords or tokens to the log.
type Service struct {
	db     *gorm.DB
	tokens *jwt.Issuer
	dummy  string
	log    *slog.Logger
	// mailer and baseURL send the account links (SetMailer). dispatch runs a
	// send; nil means a goroutine.
	mailer   AccountMailer
	baseURL  string
	dispatch func(func())
	consents *consent.Store
}

// NewService prepares argon2id and the token issuer.
// accessSecret and refreshSecret must differ and be at least 32 characters.
func NewService(gdb *gorm.DB, accessSecret, refreshSecret string, log *slog.Logger) (*Service, error) {
	if gdb == nil {
		return nil, errors.New("auth database is required")
	}
	issuer, err := jwt.New(accessSecret, refreshSecret)
	if err != nil {
		return nil, err
	}
	dummy, err := password.Hash("ronas-password-timing-pad")
	if err != nil {
		return nil, errStore
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Service{db: gdb, tokens: issuer, dummy: dummy, log: log, consents: consent.New(gdb, log, nil)}, nil
}

// ParseAccess verifies an access token for the route gate.
func (s *Service) ParseAccess(raw string) (jwt.Access, error) {
	return s.tokens.ParseAccess(raw)
}

// SignUp stores role client or therapist. Any other role, including admin, is stored as client.
// Email verification is not required before a later sign-in. locale (fa or en)
// picks the language of the confirmation mail. consents must include the terms
// and the 18+ confirmation; a client may also give health-data consent here.
func (s *Service) SignUp(ctx context.Context, name, email, pw, role, locale string, consents []string) (Result, error) {
	if !consent.Covers(consents, consent.SignUpRequired) {
		return Result{}, errConsentRequired
	}
	name = trimName(name)
	if name == "" {
		return Result{}, errInvalid
	}
	email, ok := normalizeEmail(email)
	if !ok {
		return Result{}, errInvalid
	}
	if !passwordOK(pw) {
		return Result{}, errWeakPassword
	}
	role = coerceRole(role)
	pwHash, err := password.Hash(pw)
	if err != nil {
		return Result{}, errStore
	}
	now := s.nowUTC()
	var issued Result
	var verifyRaw string
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		user := model.User{
			ID:               uuid.New(),
			Name:             name,
			Email:            email,
			EmailVerified:    false,
			Role:             role,
			TwoFactorEnabled: false,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if err := tx.Create(&user).Error; err != nil {
			if isUnique(err) {
				return errEmailTaken
			}
			return s.store(err)
		}
		account := model.Account{
			ID:         uuid.New(),
			AccountID:  user.ID.String(),
			ProviderID: credentialProvider,
			UserID:     user.ID,
			Password:   &pwHash,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := tx.Create(&account).Error; err != nil {
			return s.store(err)
		}
		if err := s.consents.Record(tx, user.ID, signUpConsents(consents, role), "granted"); err != nil {
			return err
		}
		raw, err := s.insertEmailToken(tx, user.ID, now)
		if err != nil {
			return err
		}
		verifyRaw = raw
		issued, err = s.issuePair(tx, user, uuid.Nil, now)
		return err
	})
	if err != nil {
		return Result{}, err
	}
	s.sendVerifyEmail(email, locale, verifyRaw)
	return issued, nil
}

// SignIn checks the credential password. Verified TOTP returns a challenge and no access token.
// emailVerified false does not block sign-in.
func (s *Service) SignIn(ctx context.Context, email, pw string) (Result, error) {
	if !passwordOK(pw) {
		return Result{}, errInvalid
	}
	normalized, ok := normalizeEmail(email)
	if !ok {
		return Result{}, errInvalid
	}
	var user model.User
	err := s.db.WithContext(ctx).Where("lower(email) = ?", normalized).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Result{}, s.rejectPassword(pw)
	}
	if err != nil {
		return Result{}, s.store(err)
	}
	if !s.passwordMatches(ctx, user.ID, pw) {
		return Result{}, errUnauthorized
	}
	required, err := s.challengeRequired(ctx, user)
	if err != nil {
		return Result{}, err
	}
	now := s.nowUTC()
	if required {
		token, err := s.tokens.SignChallenge(user.ID, now)
		if err != nil {
			return Result{}, errStore
		}
		return Result{User: user, ChallengeToken: token}, nil
	}
	var issued Result
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var issueErr error
		issued, issueErr = s.issuePair(tx, user, uuid.Nil, now)
		return issueErr
	})
	if err != nil {
		return Result{}, err
	}
	return issued, nil
}

// SessionUser loads the account behind an access token.
func (s *Service) SessionUser(ctx context.Context, id uuid.UUID) (model.User, error) {
	user, err := s.takeUser(s.db.WithContext(ctx), id)
	if err != nil {
		if errors.Is(err, errUnauthorized) {
			return model.User{}, err
		}
		return model.User{}, s.store(err)
	}
	return user, nil
}

func (s *Service) issuePair(tx *gorm.DB, user model.User, family uuid.UUID, now time.Time) (Result, error) {
	if family == uuid.Nil {
		family = uuid.New()
	}
	access, err := s.tokens.SignAccess(user.ID, user.Role, user.TwoFactorEnabled, now)
	if err != nil {
		return Result{}, errStore
	}
	jti := uuid.NewString()
	refresh, exp, err := s.tokens.SignRefresh(user.ID, jti, now)
	if err != nil {
		return Result{}, errStore
	}
	row := model.RefreshToken{
		ID:        uuid.New(),
		UserID:    user.ID,
		JTIHash:   hashSecret(jti),
		FamilyID:  family,
		ExpiresAt: exp,
		CreatedAt: now.UTC(),
	}
	if err := tx.Create(&row).Error; err != nil {
		return Result{}, s.store(err)
	}
	return Result{User: user, AccessToken: access, RefreshToken: refresh}, nil
}

func (s *Service) challengeRequired(ctx context.Context, user model.User) (bool, error) {
	if user.TwoFactorEnabled {
		return true, nil
	}
	var n int64
	err := s.db.WithContext(ctx).Model(&model.TwoFactor{}).
		Where("user_id = ? AND verified = ?", user.ID, true).
		Count(&n).Error
	if err != nil {
		return false, s.store(err)
	}
	return n > 0, nil
}

// VerifyPassword reports whether pw is the account's current password, for a
// step that must be confirmed again (deleting the account).
func (s *Service) VerifyPassword(ctx context.Context, userID uuid.UUID, pw string) bool {
	return s.passwordMatches(ctx, userID, pw)
}

func (s *Service) passwordMatches(ctx context.Context, userID uuid.UUID, pw string) bool {
	var account model.Account
	err := s.db.WithContext(ctx).Where("user_id = ? AND provider_id = ?", userID, credentialProvider).Take(&account).Error
	if err != nil || account.Password == nil || *account.Password == "" {
		_, _ = password.Verify(s.dummy, pw)
		return false
	}
	ok, verifyErr := password.Verify(*account.Password, pw)
	return verifyErr == nil && ok
}

func (s *Service) rejectPassword(pw string) error {
	_, _ = password.Verify(s.dummy, pw)
	return errUnauthorized
}

// guardMutable returns errProtected when the account is the super admin. Every
// service call that changes an account row or a credential calls it. Two-factor
// is the one exception (see guardFactor).
func (s *Service) guardMutable(tx *gorm.DB, userID uuid.UUID) error {
	user, err := s.takeUser(tx, userID)
	if err != nil {
		return err
	}
	if roles.IsProtected(user.Role) {
		return errProtected
	}
	return nil
}

// guardFactor is the two-factor routes' guard. It only requires the account to
// exist. Unlike guardMutable it lets the super admin through: staff routes
// need a two-factor token, so the super admin must be able to enrol, rotate,
// and remove its own factor. Every factor change still needs the password or a
// current code.
func (s *Service) guardFactor(tx *gorm.DB, userID uuid.UUID) error {
	_, err := s.takeUser(tx, userID)
	return err
}

func (s *Service) takeUser(tx *gorm.DB, id uuid.UUID) (model.User, error) {
	var user model.User
	err := tx.Where("id = ?", id).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, errUnauthorized
	}
	if err != nil {
		return model.User{}, err
	}
	return user, nil
}

func lockRefresh(tx *gorm.DB, jtiHash string) (model.RefreshToken, error) {
	var row model.RefreshToken
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("jti_hash = ?", jtiHash).Take(&row).Error
	return row, err
}

func lockFactor(tx *gorm.DB, userID uuid.UUID) (model.TwoFactor, error) {
	var row model.TwoFactor
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).Take(&row).Error
	return row, err
}

func revokeFamily(tx *gorm.DB, family uuid.UUID, now time.Time) error {
	return tx.Model(&model.RefreshToken{}).
		Where("family_id = ? AND revoked_at IS NULL", family).
		Update("revoked_at", now).Error
}

func revokeUserTokens(tx *gorm.DB, userID uuid.UUID, now time.Time) error {
	return tx.Model(&model.RefreshToken{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", now).Error
}

func (s *Service) nowUTC() time.Time {
	return time.Now().UTC()
}

func (s *Service) store(err error) error {
	if err == nil {
		return nil
	}
	if isUnique(err) {
		return errInvalid
	}
	s.logStore(err)
	return errStore
}

func (s *Service) logStore(err error) {
	if s.log == nil || err == nil {
		return
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code != "" {
		s.log.Error("auth", slog.String("code", "auth_store"), slog.String("sqlstate", pg.Code))
		return
	}
	s.log.Error("auth", slog.String("code", "auth_store"))
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// signUpConsents keeps the kinds a new account may give: the required ones,
// and health-data consent for a client. Anything else is dropped.
func signUpConsents(given []string, role string) []string {
	out := append([]string(nil), consent.SignUpRequired...)
	if role == "client" && consent.Covers(given, []string{consent.HealthData}) {
		out = append(out, consent.HealthData)
	}
	return out
}
