// Package superadmin keeps the one protected account in step with the API
// environment.
//
// The account is created and updated only here, at startup, from
// SUPER_ADMIN_EMAIL and SUPER_ADMIN_PASSWORD. No route creates, edits, disables,
// or deletes it (see authz.RequireUnprotected and roles.IsProtected), so
// changing the email or password means changing the environment and restarting.
//
// Two-factor is the exception: staff routes need a two-factor token, so the
// account enrols its own TOTP factor in the app, and startup keeps it. A lost
// authenticator is recovered with a backup code, or by restarting once with
// SUPER_ADMIN_RESET_TWO_FACTOR=true, which removes the factor and ends every
// session of the account.
package superadmin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ronas/api/internal/domain/roles"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/password"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// Name is the fixed display name. A UI action cannot change it.
	Name = "RONAS Super Admin"
	// MinPasswordRunes is the shortest accepted SUPER_ADMIN_PASSWORD.
	MinPasswordRunes = 12

	credentialProvider = "credential"
)

var (
	// ErrNotConfigured means both variables are empty. The caller skips the seed.
	ErrNotConfigured = errors.New("super admin is not configured")
	// ErrEmailInvalid means SUPER_ADMIN_EMAIL is not an email address.
	ErrEmailInvalid = errors.New("SUPER_ADMIN_EMAIL is not a valid email address")
	// ErrPasswordShort means SUPER_ADMIN_PASSWORD is shorter than MinPasswordRunes.
	ErrPasswordShort = errors.New("SUPER_ADMIN_PASSWORD must be at least 12 characters")
	// ErrEmailTaken means another account already uses SUPER_ADMIN_EMAIL. The
	// account is never promoted; pick an unused address.
	ErrEmailTaken = errors.New("SUPER_ADMIN_EMAIL belongs to another account")
)

// Options are the startup switches for Ensure.
type Options struct {
	// ResetTwoFactor removes the account's two-factor factor and ends its
	// sessions. It is the break-glass path for a lost authenticator.
	ResetTwoFactor bool
}

// Result says what Ensure changed. It carries no email or password.
type Result struct {
	Created bool
	// Updated is true when an existing account was brought back in line with the
	// environment: email, password, or a protected field that had drifted.
	Updated bool
}

// Ensure creates the super admin or brings the existing one in line with the
// environment, and reports what it did. Both values empty returns
// ErrNotConfigured. The account is verified and has the fixed Name. Its
// two-factor factor is kept. A new password revokes every session of the
// account.
func Ensure(ctx context.Context, db *gorm.DB, email, plain string) (Result, error) {
	return EnsureWith(ctx, db, email, plain, Options{})
}

// EnsureWith is Ensure with startup options.
func EnsureWith(ctx context.Context, db *gorm.DB, email, plain string, opts Options) (Result, error) {
	if strings.TrimSpace(email) == "" && plain == "" {
		return Result{}, ErrNotConfigured
	}
	normalized, ok := normalizeEmail(email)
	if !ok {
		return Result{}, ErrEmailInvalid
	}
	if utf8.RuneCountInString(plain) < MinPasswordRunes {
		return Result{}, ErrPasswordShort
	}
	if db == nil {
		return Result{}, errors.New("super admin: no database handle")
	}
	// Two API instances can start together. The partial unique index lets one
	// insert win; the other retries and finds the row.
	var res Result
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		res, err = ensureOnce(ctx, db, normalized, plain, opts)
		if !isUnique(err) {
			break
		}
	}
	return res, err
}

func ensureOnce(ctx context.Context, db *gorm.DB, email, plain string, opts Options) (Result, error) {
	var res Result
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var user model.User
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("role = ?", roles.SuperAdmin).Take(&user).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			created, err := create(tx, email, plain, now)
			res.Created = created
			return err
		case err != nil:
			return err
		}
		changed, err := reconcile(tx, user, email, plain, opts, now)
		res.Updated = changed
		return err
	})
	if err != nil {
		if isUnique(err) {
			return Result{}, err
		}
		if errors.Is(err, ErrEmailTaken) {
			return Result{}, ErrEmailTaken
		}
		return Result{}, fmt.Errorf("super admin: %w", err)
	}
	return res, nil
}

func create(tx *gorm.DB, email, plain string, now time.Time) (bool, error) {
	taken, err := emailTaken(tx, email, uuid.Nil)
	if err != nil {
		return false, err
	}
	if taken {
		return false, ErrEmailTaken
	}
	user := model.User{
		ID:               uuid.New(),
		Name:             Name,
		Email:            email,
		EmailVerified:    true,
		Role:             roles.SuperAdmin,
		TwoFactorEnabled: false,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := tx.Create(&user).Error; err != nil {
		return false, err
	}
	hash, err := password.Hash(plain)
	if err != nil {
		return false, err
	}
	return true, createCredential(tx, user.ID, hash, now)
}

func createCredential(tx *gorm.DB, userID uuid.UUID, hash string, now time.Time) error {
	account := model.Account{
		ID:         uuid.New(),
		AccountID:  userID.String(),
		ProviderID: credentialProvider,
		UserID:     userID,
		Password:   &hash,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	return tx.Create(&account).Error
}

// reconcile makes the stored account match the environment and the protected
// invariants. It writes nothing when nothing differs.
func reconcile(tx *gorm.DB, user model.User, email, plain string, opts Options, now time.Time) (bool, error) {
	changed := false
	updates := map[string]any{}
	if user.Email != email {
		taken, err := emailTaken(tx, email, user.ID)
		if err != nil {
			return false, err
		}
		if taken {
			return false, ErrEmailTaken
		}
		updates["email"] = email
	}
	if user.Name != Name {
		updates["name"] = Name
	}
	if !user.EmailVerified {
		updates["email_verified"] = true
	}
	if opts.ResetTwoFactor && user.TwoFactorEnabled {
		updates["two_factor_enabled"] = false
	}
	if len(updates) > 0 {
		updates["updated_at"] = now
		if err := tx.Model(&model.User{}).Where("id = ?", user.ID).Updates(updates).Error; err != nil {
			return false, err
		}
		changed = true
	}

	factorReset := false
	if opts.ResetTwoFactor {
		factors := tx.Where("user_id = ?", user.ID).Delete(&model.TwoFactor{})
		if factors.Error != nil {
			return false, factors.Error
		}
		factorReset = factors.RowsAffected > 0 || user.TwoFactorEnabled
		if factorReset {
			changed = true
		}
	}

	passwordChanged, err := syncPassword(tx, user.ID, plain, now)
	if err != nil {
		return false, err
	}
	if passwordChanged || user.Email != email || factorReset {
		// A new credential, address, or a removed factor ends every open
		// session of the account.
		if err := tx.Model(&model.RefreshToken{}).
			Where("user_id = ? AND revoked_at IS NULL", user.ID).
			Update("revoked_at", now).Error; err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}

// syncPassword stores a hash of plain when the credential is missing or does
// not verify. It reports whether it wrote one.
func syncPassword(tx *gorm.DB, userID uuid.UUID, plain string, now time.Time) (bool, error) {
	var account model.Account
	err := tx.Where("user_id = ? AND provider_id = ?", userID, credentialProvider).Take(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		hash, err := password.Hash(plain)
		if err != nil {
			return false, err
		}
		return true, createCredential(tx, userID, hash, now)
	}
	if err != nil {
		return false, err
	}
	if account.Password != nil && *account.Password != "" {
		if ok, verr := password.Verify(*account.Password, plain); verr == nil && ok {
			return false, nil
		}
	}
	hash, err := password.Hash(plain)
	if err != nil {
		return false, err
	}
	err = tx.Model(&model.Account{}).Where("id = ?", account.ID).
		Updates(map[string]any{"password": hash, "updated_at": now}).Error
	return err == nil, err
}

func emailTaken(tx *gorm.DB, email string, except uuid.UUID) (bool, error) {
	var n int64
	err := tx.Model(&model.User{}).Where("lower(email) = ? AND id <> ?", email, except).Count(&n).Error
	return n > 0, err
}

func normalizeEmail(email string) (string, bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) < 3 || len(email) > 320 || strings.ContainsAny(email, " \t\r\n") {
		return "", false
	}
	at := strings.IndexByte(email, '@')
	if at <= 0 || at != strings.LastIndexByte(email, '@') || at == len(email)-1 {
		return "", false
	}
	return email, true
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
