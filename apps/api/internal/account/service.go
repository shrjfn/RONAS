// Package account is the signed-in person's own record: account details, client
// profile and preferences, the encrypted intake note, the intro-offer answer, and
// the therapist profile. The caller's id always comes from the access token.
package account

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/ronas/api/internal/domain/payments"
	"log/slog"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ronas/api/internal/domain/messaging"
	"github.com/ronas/api/internal/domain/onboarding"
	"github.com/ronas/api/internal/domain/roles"
	"github.com/ronas/api/internal/domain/vetting"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/crypto"
	"github.com/ronas/api/internal/platform/validate"
	"github.com/ronas/api/internal/safety"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrInvalid is a body that fails validation.
	ErrInvalid = errors.New("invalid")
	// ErrNoProfile means the profile row the call needs does not exist.
	ErrNoProfile = errors.New("no_profile")
	// ErrUnauthorized means the token names a user that no longer exists.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrStore is a database or cipher failure. It carries no cause.
	ErrStore = errors.New("account store")
)

const (
	maxConcerns         = 8
	minTherapistPrice   = 1000
	maxTherapistPrice   = 50000
	therapistCurrency   = "USD"
	pgForeignKeyFailure = "23503"
)

// Options configures the service. Classifier is used only when AnthropicKey is set.
// A key with a nil Classifier fails open, so main always passes both.
type Options struct {
	Cipher          *crypto.Cipher
	Log             *slog.Logger
	AnthropicKey    string
	ClassifierModel string
	Classifier      messaging.Classifier
}

// Service holds the use cases. It never logs profile text, notes, or license data.
type Service struct {
	db     *gorm.DB
	opts   Options
	log    *slog.Logger
	now    func() time.Time
	safety safety.Raiser
}

// SetSafety wires the follow-up a flagged intake note opens. Nil opens none.
func (s *Service) SetSafety(r safety.Raiser) { s.safety = r }

// NewService binds the database. A cipher is required: the intake note is encrypted.
func NewService(gdb *gorm.DB, opts Options) (*Service, error) {
	if gdb == nil {
		return nil, errors.New("account database is required")
	}
	if opts.Cipher == nil {
		return nil, errors.New("account cipher is required")
	}
	log := opts.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Service{db: gdb, opts: opts, log: log, now: func() time.Time { return time.Now().UTC() }}, nil
}

// ProfileRequest is PATCH /me/profile.
type ProfileRequest struct {
	Name             string   `json:"name"`
	Phone            string   `json:"phone"`
	Concerns         []string `json:"concerns"`
	PreferredDialect string   `json:"preferredDialect"`
	BudgetTier       string   `json:"budgetTier"`
}

// PreferencesRequest is PATCH /me/preferences.
type PreferencesRequest struct {
	Timezone                   string `json:"timezone"`
	PreferredLocale            string `json:"preferredLocale"`
	ShareProgressWithTherapist *bool  `json:"shareProgressWithTherapist"`
}

// IntakeRequest is PUT /me/intake.
type IntakeRequest struct {
	Concerns         []string `json:"concerns"`
	PreferredDialect string   `json:"preferredDialect"`
	BudgetTier       string   `json:"budgetTier"`
	Timezone         string   `json:"timezone"`
	PreferredLocale  string   `json:"preferredLocale"`
	Note             *string  `json:"note"`
}

// IntroRequest is POST /me/intro-offer.
type IntroRequest struct {
	OptIn *bool `json:"optIn"`
}

// TherapistProfileRequest is PUT /me/therapist-profile.
type TherapistProfileRequest struct {
	Headline          string   `json:"headline"`
	Bio               string   `json:"bio"`
	NameFa            *string  `json:"nameFa"`
	HeadlineFa        *string  `json:"headlineFa"`
	BioFa             *string  `json:"bioFa"`
	Specialties       []string `json:"specialties"`
	Dialects          []string `json:"dialects"`
	Approaches        []string `json:"approaches"`
	LicenseCountry    string   `json:"licenseCountry"`
	LicenseRegion     *string  `json:"licenseRegion"`
	LicenseNumber     string   `json:"licenseNumber"`
	SessionPriceCents *float64 `json:"sessionPriceCents"`
	Timezone          string   `json:"timezone"`
}

// Me loads the account row and the profile for the caller's role. A therapist
// reads the therapist profile and a client reads the client profile; either one
// is "onboarding" until that row exists. Staff (admin and super admin) have no
// profile and nothing to onboard: they are "admin" and never see an intake.
func (s *Service) Me(ctx context.Context, userID uuid.UUID) (MeView, error) {
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ?", userID).Take(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return MeView{}, ErrUnauthorized
		}
		return MeView{}, s.store("me_user", err)
	}
	view := MeView{
		OK: true,
		User: UserView{
			ID: user.ID.String(), Name: user.Name, Email: user.Email, Role: user.Role,
			Image: user.Image, TwoFactorEnabled: user.TwoFactorEnabled,
		},
		Account: AccountView{
			Name: user.Name, Email: user.Email, EmailVerified: user.EmailVerified, Phone: user.Phone,
			Image: user.Image, TwoFactorEnabled: user.TwoFactorEnabled, CreatedAt: user.CreatedAt.UTC().Format(time.RFC3339),
		},
		ContextRole: "onboarding",
	}
	if roles.IsStaff(user.Role) {
		view.ContextRole = "admin"
		return view, nil
	}
	if user.Role == "therapist" {
		var profile model.TherapistProfile
		err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&profile).Error
		switch {
		case err == nil:
			view.ContextRole = "therapist"
			view.Profile = therapistView(profile)
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return MeView{}, s.store("me_therapist", err)
		}
		return view, nil
	}
	var profile model.ClientProfile
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&profile).Error
	switch {
	case err == nil:
		view.ContextRole = "client"
		view.Profile = clientView(profile)
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return MeView{}, s.store("me_client", err)
	}
	return view, nil
}

// UpdateProfile changes the caller's name, phone, concerns, dialect, and budget tier.
func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, req ProfileRequest) error {
	name := validate.Trim(req.Name)
	phone := validate.Trim(req.Phone)
	if !validate.Len(name, 1, 80) || !validate.Len(phone, 0, 20) || (phone != "" && !validate.E164(phone)) {
		return ErrInvalid
	}
	if !validConcerns(req.Concerns) ||
		!validate.OneOf(req.PreferredDialect, onboarding.Dialects) ||
		!validate.OneOf(req.BudgetTier, onboarding.BudgetTiers) {
		return ErrInvalid
	}
	concerns, err := json.Marshal(req.Concerns)
	if err != nil {
		return s.store("profile_json", err)
	}
	now := s.now()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var profile model.ClientProfile
		if err := tx.Where("user_id = ?", userID).Take(&profile).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNoProfile
			}
			return s.store("profile_lookup", err)
		}
		var phoneValue any
		if phone != "" {
			phoneValue = phone
		}
		if err := tx.Model(&model.User{}).Where("id = ?", userID).
			Updates(map[string]any{"name": name, "phone": phoneValue, "updated_at": now}).Error; err != nil {
			return s.store("profile_user", err)
		}
		if err := tx.Model(&model.ClientProfile{}).Where("id = ?", profile.ID).Updates(map[string]any{
			"concerns":          datatypes.JSON(concerns),
			"preferred_dialect": req.PreferredDialect,
			"budget_tier":       req.BudgetTier,
			"updated_at":        now,
		}).Error; err != nil {
			return s.store("profile_update", err)
		}
		return nil
	})
}

// ConcernsChanged reports whether concerns differ, as a set, from the stored
// ones. A missing profile is ErrNoProfile.
func (s *Service) ConcernsChanged(ctx context.Context, userID uuid.UUID, concerns []string) (bool, error) {
	var profile model.ClientProfile
	if err := s.db.WithContext(ctx).Select("concerns").Where("user_id = ?", userID).Take(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, ErrNoProfile
		}
		return false, s.store("profile_lookup", err)
	}
	var stored []string
	if len(profile.Concerns) > 0 {
		if err := json.Unmarshal(profile.Concerns, &stored); err != nil {
			return true, nil
		}
	}
	if len(stored) != len(concerns) || hasDuplicate(concerns) {
		return true, nil
	}
	have := make(map[string]bool, len(stored))
	for _, c := range stored {
		have[c] = true
	}
	for _, c := range concerns {
		if !have[c] {
			return true, nil
		}
	}
	return false, nil
}

// UpdatePreferences changes timezone, locale, and the progress-sharing flag.
// A timezone change never moves a booking: only presentation follows the client.
func (s *Service) UpdatePreferences(ctx context.Context, userID uuid.UUID, req PreferencesRequest) error {
	if !validate.Timezone(req.Timezone) ||
		!validate.OneOf(req.PreferredLocale, []string{"fa", "en"}) ||
		req.ShareProgressWithTherapist == nil {
		return ErrInvalid
	}
	res := s.db.WithContext(ctx).Model(&model.ClientProfile{}).Where("user_id = ?", userID).Updates(map[string]any{
		"timezone":                      req.Timezone,
		"preferred_locale":              req.PreferredLocale,
		"share_progress_with_therapist": *req.ShareProgressWithTherapist,
		"updated_at":                    s.now(),
	})
	if res.Error != nil {
		return s.store("preferences", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNoProfile
	}
	return nil
}

// SaveIntake creates or replaces the client profile's intake answers. A
// non-empty note is crisis-screened, then encrypted. The flag never rejects the
// write; the caller returns it so the page can show emergency resources.
func (s *Service) SaveIntake(ctx context.Context, userID uuid.UUID, req IntakeRequest) (bool, error) {
	if !validConcerns(req.Concerns) ||
		!validate.OneOf(req.PreferredDialect, onboarding.Dialects) ||
		!validate.OneOf(req.BudgetTier, onboarding.BudgetTiers) ||
		!validate.Timezone(req.Timezone) ||
		!validate.OneOf(req.PreferredLocale, []string{"fa", "en"}) {
		return false, ErrInvalid
	}
	note := ""
	if req.Note != nil {
		note = validate.Trim(*req.Note)
	}
	if !validate.Len(note, 0, 2000) {
		return false, ErrInvalid
	}
	concerns, err := json.Marshal(req.Concerns)
	if err != nil {
		return false, s.store("intake_json", err)
	}

	var encrypted *string
	crisis := false
	if note != "" {
		crisis = messaging.DetectCrisisLanguage(ctx, note, s.opts.AnthropicKey, s.opts.ClassifierModel, s.opts.Classifier)
		sealed, err := s.opts.Cipher.Encrypt(note)
		if err != nil {
			return false, s.store("intake_encrypt", err)
		}
		encrypted = &sealed
	}

	now := s.now()
	profile := model.ClientProfile{
		ID:                  uuid.New(),
		UserID:              userID,
		Timezone:            req.Timezone,
		PreferredLocale:     req.PreferredLocale,
		Concerns:            datatypes.JSON(concerns),
		BudgetTier:          req.BudgetTier,
		PreferredDialect:    req.PreferredDialect,
		IntakeNoteEncrypted: encrypted,
		IntakeCrisisFlagged: crisis,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	err = s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"concerns", "preferred_dialect", "budget_tier", "timezone", "preferred_locale",
			"intake_note_encrypted", "intake_crisis_flagged", "updated_at",
		}),
	}).Create(&profile).Error
	if err != nil {
		if isForeignKey(err) {
			return false, ErrUnauthorized
		}
		return false, s.store("intake_save", err)
	}
	if crisis && s.safety != nil {
		// The upsert keeps the existing row's id, so read it back.
		var saved model.ClientProfile
		if err := s.db.WithContext(ctx).Select("id").Where("user_id = ?", userID).Take(&saved).Error; err == nil {
			s.safety.Raise(ctx, safety.SourceIntake, saved.ID, saved.ID)
		} else {
			s.log.Error("account", slog.String("code", "safety_lookup_failed"))
		}
	}
	return crisis, nil
}

// Intake returns the caller's client profile with the note decrypted. Only the
// owner can reach this: the row is found by the token's user id.
func (s *Service) Intake(ctx context.Context, userID uuid.UUID) (IntakeView, error) {
	var profile model.ClientProfile
	if err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return IntakeView{}, ErrNoProfile
		}
		return IntakeView{}, s.store("intake_lookup", err)
	}
	view := IntakeView{ClientView: clientView(profile)}
	if profile.IntakeNoteEncrypted != nil {
		plain, err := s.opts.Cipher.Decrypt(*profile.IntakeNoteEncrypted)
		if err != nil {
			// An unreadable note must not take the whole onboarding page down.
			s.log.Error("account", slog.String("code", "intake_decrypt_failed"))
		} else {
			view.Note = &plain
		}
	}
	return view, nil
}

// ChooseIntro records the answer to the free intro offer. Skipping is an answer
// too. The entitlement is spent only by booking the intro.
func (s *Service) ChooseIntro(ctx context.Context, userID uuid.UUID, req IntroRequest) error {
	if req.OptIn == nil {
		return ErrInvalid
	}
	now := s.now()
	res := s.db.WithContext(ctx).Model(&model.ClientProfile{}).Where("user_id = ?", userID).Updates(map[string]any{
		"intro_session_opt_in":    *req.OptIn,
		"intro_offer_answered_at": now,
		"updated_at":              now,
	})
	if res.Error != nil {
		return s.store("intro_offer", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNoProfile
	}
	return nil
}

// SaveTherapistProfile creates the profile, or updates it and sends the
// therapist back to the start of vetting: every step and the overall status
// return to pending. Approval is never self-service.
func (s *Service) SaveTherapistProfile(ctx context.Context, userID uuid.UUID, req TherapistProfileRequest) error {
	if !validate.Len(req.Headline, 1, 120) ||
		!validate.Len(req.Bio, 1, 2000) ||
		!optionalLen(req.NameFa, 120) || !optionalLen(req.HeadlineFa, 120) || !optionalLen(req.BioFa, 2000) ||
		!optionalLen(req.LicenseRegion, 64) ||
		len(req.Specialties) < 1 || !validate.EachOneOf(req.Specialties, onboarding.Specialties) ||
		len(req.Dialects) < 1 || !validate.EachOneOf(req.Dialects, onboarding.Dialects) ||
		len(req.Approaches) > onboarding.MaxApproaches || !validate.EachOneOf(req.Approaches, onboarding.Approaches) ||
		hasDuplicate(req.Approaches) ||
		!validate.Len(req.LicenseNumber, 1, 64) ||
		!validate.Timezone(req.Timezone) {
		return ErrInvalid
	}
	// RONAS sets the session price (audit F-40): every charge uses the active
	// single-session plan, so the form no longer asks. A price that is sent is
	// still checked, and stored only as the fallback the charges use when no
	// session plan is active.
	price := float64(s.centralSessionPrice(ctx))
	if req.SessionPriceCents != nil {
		price = *req.SessionPriceCents
		if price < minTherapistPrice || price > maxTherapistPrice || price != math.Trunc(price) {
			return ErrInvalid
		}
	}
	specialties, err := json.Marshal(req.Specialties)
	if err != nil {
		return s.store("therapist_json", err)
	}
	dialects, err := json.Marshal(req.Dialects)
	if err != nil {
		return s.store("therapist_json", err)
	}
	if req.Approaches == nil {
		req.Approaches = []string{}
	}
	approaches, err := json.Marshal(req.Approaches)
	if err != nil {
		return s.store("therapist_json", err)
	}
	country, ok := onboarding.NormalizeCountry(req.LicenseCountry)
	if !ok {
		return ErrInvalid
	}
	now := s.now()
	profile := model.TherapistProfile{
		ID:                      uuid.New(),
		UserID:                  userID,
		Headline:                &req.Headline,
		Bio:                     &req.Bio,
		NameFa:                  emptyToNil(req.NameFa),
		HeadlineFa:              emptyToNil(req.HeadlineFa),
		BioFa:                   emptyToNil(req.BioFa),
		Specialties:             datatypes.JSON(specialties),
		Dialects:                datatypes.JSON(dialects),
		Approaches:              datatypes.JSON(approaches),
		LicenseCountry:          &country,
		LicenseRegion:           req.LicenseRegion,
		LicenseNumber:           &req.LicenseNumber,
		SessionPriceCents:       int32(price),
		Currency:                therapistCurrency,
		Timezone:                req.Timezone,
		VettingStatus:           vetting.StatusPending,
		VettingCredentials:      vetting.StepPending,
		VettingCulturalReview:   vetting.StepPending,
		VettingTrialSessions:    vetting.StepPending,
		CancellationWindowHours: 24,
		CreatedAt:               now,
		UpdatedAt:               now,
	}
	// One statement for both cases. The insert path starts at pending anyway;
	// the update path sets the same pending values, so an edit re-enters review.
	// payouts_enabled, cancellation_window_hours, and created_at are left alone.
	err = s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"headline", "bio", "name_fa", "headline_fa", "bio_fa", "specialties", "dialects", "approaches",
			"license_country", "license_region", "license_number", "session_price_cents", "currency", "timezone",
			"vetting_status", "vetting_credentials", "vetting_cultural_review", "vetting_trial_sessions",
			"updated_at",
		}),
	}).Create(&profile).Error
	if err != nil {
		if isForeignKey(err) {
			return ErrUnauthorized
		}
		return s.store("therapist_save", err)
	}
	return nil
}

// centralSessionPrice is the active single-session plan's price, which every
// charge uses, or the list price when there is none.
func (s *Service) centralSessionPrice(ctx context.Context) int64 {
	var plan model.PricingPlan
	err := s.db.WithContext(ctx).Where("type = ? AND active = ?", "session", true).Order("created_at desc").Take(&plan).Error
	if err == nil && plan.PriceCents >= minTherapistPrice && plan.PriceCents <= maxTherapistPrice {
		return int64(plan.PriceCents)
	}
	return payments.ListSessionPriceCents
}

// TherapistProfile is the owner read.
func (s *Service) TherapistProfile(ctx context.Context, userID uuid.UUID) (TherapistView, error) {
	var profile model.TherapistProfile
	if err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return TherapistView{}, ErrNoProfile
		}
		return TherapistView{}, s.store("therapist_lookup", err)
	}
	return therapistView(profile), nil
}

func (s *Service) store(code string, err error) error {
	_ = err // the cause can name columns or values; only the stable code is logged
	s.log.Error("account", slog.String("code", code))
	return ErrStore
}

func validConcerns(concerns []string) bool {
	return len(concerns) >= 1 && len(concerns) <= maxConcerns && validate.EachOneOf(concerns, onboarding.Concerns)
}

func hasDuplicate(values []string) bool {
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if seen[v] {
			return true
		}
		seen[v] = true
	}
	return false
}

func optionalLen(s *string, max int) bool {
	return s == nil || validate.Len(*s, 0, max)
}

func emptyToNil(s *string) *string {
	if s == nil || *s == "" {
		return nil
	}
	return s
}

func isForeignKey(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == pgForeignKeyFailure
}
