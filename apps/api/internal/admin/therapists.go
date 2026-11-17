// Package admin is the vetting queue and the admin-only vetting write.
// Approval is deterministic code: the overall status is derived from the three
// steps and is never posted by the caller.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/acl"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/domain/roles"
	"github.com/ronas/api/internal/domain/vetting"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/password"
	"github.com/ronas/api/internal/platform/validate"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrInvalid is a bad body, a bad id, or a therapist that does not exist.
	ErrInvalid = errors.New("invalid")
	// ErrStepLocked means an earlier step has not passed.
	ErrStepLocked = errors.New("step_locked")
	// ErrStore is a database failure. It carries no cause.
	ErrStore = errors.New("admin store")
)

var outcomes = []string{vetting.StepPassed, vetting.StepFailed, vetting.StepPending}

// Service reads the queue and writes vetting steps.
type Service struct {
	db       *gorm.DB
	log      *slog.Logger
	now      func() time.Time
	acl      *acl.Service
	registry *billing.Registry
	ledger   billing.GiftLedger
}

// NewService binds the database.
func NewService(gdb *gorm.DB, log *slog.Logger) (*Service, error) {
	if gdb == nil {
		return nil, errors.New("admin database is required")
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Service{db: gdb, log: log, now: func() time.Time { return time.Now().UTC() }}, nil
}

// BindDependencies attaches ACL, gateway registry, and gift ledger.
func (s *Service) BindDependencies(aclSvc *acl.Service, reg *billing.Registry, ledger billing.GiftLedger) {
	s.acl = aclSvc
	s.registry = reg
	s.ledger = ledger
}

// ACL returns the ACL service handle.
func (s *Service) ACL() *acl.Service {
	return s.acl
}

// QueueItem is one therapist in the vetting queue.
type QueueItem struct {
	ID                    string  `json:"id" gorm:"column:id"`
	Name                  string  `json:"name" gorm:"column:name"`
	Email                 string  `json:"email" gorm:"column:email"`
	Headline              *string `json:"headline" gorm:"column:headline"`
	LicenseCountry        *string `json:"licenseCountry" gorm:"column:license_country"`
	LicenseRegion         *string `json:"licenseRegion" gorm:"column:license_region"`
	LicenseNumber         *string `json:"licenseNumber" gorm:"column:license_number"`
	VettingStatus         string  `json:"vettingStatus" gorm:"column:vetting_status"`
	VettingCredentials    string  `json:"vettingCredentials" gorm:"column:vetting_credentials"`
	VettingCulturalReview string  `json:"vettingCulturalReview" gorm:"column:vetting_cultural_review"`
	VettingTrialSessions  string  `json:"vettingTrialSessions" gorm:"column:vetting_trial_sessions"`
	PayoutsEnabled        bool    `json:"payoutsEnabled" gorm:"column:payouts_enabled"`
}

// Queue lists every therapist profile with the account name and email, oldest first.
func (s *Service) Queue(ctx context.Context) ([]QueueItem, error) {
	items := []QueueItem{}
	err := s.db.WithContext(ctx).Table("therapist_profiles AS tp").
		Select(`tp.id, u.name, u.email, tp.headline, tp.license_country, tp.license_region, tp.license_number,
tp.vetting_status, tp.vetting_credentials, tp.vetting_cultural_review, tp.vetting_trial_sessions, tp.payouts_enabled`).
		Joins(`JOIN "user" AS u ON u.id = tp.user_id`).
		Order("tp.created_at ASC, tp.id ASC").
		Scan(&items).Error
	if err != nil {
		return nil, s.store("queue", err)
	}
	return items, nil
}

// SetStep records one review outcome. Steps are reviewed in order: an earlier
// step that has not passed locks the later ones. A step that is not passed sends
// every later step back to pending. The overall status is derived afterwards.
// The row is locked for the read-modify-write so two reviewers cannot interleave.
func (s *Service) SetStep(ctx context.Context, therapistID, step, outcome string) error {
	if !validate.OneOf(step, vetting.Steps) || !validate.OneOf(outcome, outcomes) {
		return ErrInvalid
	}
	id, err := uuid.Parse(therapistID)
	if err != nil {
		return ErrInvalid
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var profile model.TherapistProfile
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&profile).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrInvalid
			}
			return s.store("vetting_lookup", err)
		}
		steps := vetting.StepStatuses{
			Credentials:    profile.VettingCredentials,
			CulturalReview: profile.VettingCulturalReview,
			TrialSessions:  profile.VettingTrialSessions,
		}
		if !vetting.IsStepActionable(steps, step) {
			return ErrStepLocked
		}
		steps = apply(steps, step, outcome)
		if err := tx.Model(&model.TherapistProfile{}).Where("id = ?", profile.ID).Updates(map[string]any{
			"vetting_credentials":     steps.Credentials,
			"vetting_cultural_review": steps.CulturalReview,
			"vetting_trial_sessions":  steps.TrialSessions,
			"vetting_status":          vetting.DeriveOverallStatus(steps),
			"updated_at":              s.now(),
		}).Error; err != nil {
			return s.store("vetting_update", err)
		}
		return nil
	})
}

// apply sets one step and, when the outcome is not passed, resets later steps.
func apply(steps vetting.StepStatuses, step, outcome string) vetting.StepStatuses {
	switch step {
	case "credentials":
		steps.Credentials = outcome
		if outcome != vetting.StepPassed {
			steps.CulturalReview = vetting.StepPending
			steps.TrialSessions = vetting.StepPending
		}
	case "culturalReview":
		steps.CulturalReview = outcome
		if outcome != vetting.StepPassed {
			steps.TrialSessions = vetting.StepPending
		}
	case "trialSessions":
		steps.TrialSessions = outcome
	}
	return steps
}

func (s *Service) store(code string, err error) error {
	_ = err // the cause can echo license data; only the stable code is logged
	s.log.Error("admin", slog.String("code", code))
	return ErrStore
}

// TherapistListItem is one therapist row with account details and stats.
type TherapistListItem struct {
	ID                      uuid.UUID      `json:"id"`
	UserID                  uuid.UUID      `json:"userId"`
	Name                    string         `json:"name"`
	NameFa                  *string        `json:"nameFa"`
	Email                   string         `json:"email"`
	Headline                *string        `json:"headline"`
	HeadlineFa              *string        `json:"headlineFa"`
	Specialties             datatypes.JSON `json:"specialties"`
	Dialects                datatypes.JSON `json:"dialects"`
	LicenseCountry          *string        `json:"licenseCountry"`
	LicenseRegion           *string        `json:"licenseRegion"`
	LicenseNumber           *string        `json:"licenseNumber"`
	SessionPriceCents       int32          `json:"sessionPriceCents"`
	Currency                string         `json:"currency"`
	Timezone                string         `json:"timezone"`
	StripeAccountID         *string        `json:"stripeAccountId"`
	PayoutsEnabled          bool           `json:"payoutsEnabled"`
	VettingStatus           string         `json:"vettingStatus"`
	VettingCredentials      string         `json:"vettingCredentials"`
	VettingCulturalReview   string         `json:"vettingCulturalReview"`
	VettingTrialSessions    string         `json:"vettingTrialSessions"`
	CancellationWindowHours int32          `json:"cancellationWindowHours"`
	CreatedAt               time.Time      `json:"createdAt"`
	BookingsCount           int64          `json:"bookingsCount"`
}

// TherapistFilter controls search and pagination.
type TherapistFilter struct {
	Query         string
	VettingStatus string
	Page          int
	Limit         int
}

// ListTherapists queries therapists with search, vetting filters, and booking counts.
func (s *Service) ListTherapists(ctx context.Context, f TherapistFilter) ([]TherapistListItem, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Limit < 1 || f.Limit > 100 {
		f.Limit = 25
	}
	offset := (f.Page - 1) * f.Limit

	q := s.db.WithContext(ctx).Table("therapist_profiles AS tp").
		Joins(`JOIN "user" AS u ON u.id = tp.user_id`)

	if f.VettingStatus != "" {
		q = q.Where("tp.vetting_status = ?", f.VettingStatus)
	}
	if f.Query != "" {
		pattern := "%" + strings.TrimSpace(f.Query) + "%"
		q = q.Where("u.name ILIKE ? OR u.email ILIKE ? OR tp.name_fa ILIKE ? OR tp.headline ILIKE ?", pattern, pattern, pattern, pattern)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, s.store("list_therapists_count", err)
	}

	type rawRow struct {
		ID                      uuid.UUID
		UserID                  uuid.UUID
		Name                    string
		NameFa                  *string
		Email                   string
		Headline                *string
		HeadlineFa              *string
		Specialties             datatypes.JSON
		Dialects                datatypes.JSON
		LicenseCountry          *string
		LicenseRegion           *string
		LicenseNumber           *string
		SessionPriceCents       int32
		Currency                string
		Timezone                string
		StripeAccountID         *string
		PayoutsEnabled          bool
		VettingStatus           string
		VettingCredentials      string
		VettingCulturalReview   string
		VettingTrialSessions    string
		CancellationWindowHours int32
		CreatedAt               time.Time
		BookingsCount           int64
	}
	var rows []rawRow

	err := q.Select(`
		tp.id, tp.user_id, u.name, tp.name_fa, u.email, tp.headline, tp.headline_fa,
		tp.specialties, tp.dialects, tp.license_country, tp.license_region, tp.license_number,
		tp.session_price_cents, tp.currency, tp.timezone, tp.stripe_account_id, tp.payouts_enabled,
		tp.vetting_status, tp.vetting_credentials, tp.vetting_cultural_review, tp.vetting_trial_sessions,
		tp.cancellation_window_hours, tp.created_at,
		COALESCE((SELECT COUNT(*) FROM bookings b WHERE b.therapist_id = tp.id), 0) AS bookings_count
	`).
		Order("tp.created_at DESC, tp.id DESC").
		Limit(f.Limit).
		Offset(offset).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, s.store("list_therapists_scan", err)
	}

	items := make([]TherapistListItem, len(rows))
	for i, r := range rows {
		items[i] = TherapistListItem{
			ID:                      r.ID,
			UserID:                  r.UserID,
			Name:                    r.Name,
			NameFa:                  r.NameFa,
			Email:                   r.Email,
			Headline:                r.Headline,
			HeadlineFa:              r.HeadlineFa,
			Specialties:             r.Specialties,
			Dialects:                r.Dialects,
			LicenseCountry:          r.LicenseCountry,
			LicenseRegion:           r.LicenseRegion,
			LicenseNumber:           r.LicenseNumber,
			SessionPriceCents:       r.SessionPriceCents,
			Currency:                r.Currency,
			Timezone:                r.Timezone,
			StripeAccountID:         r.StripeAccountID,
			PayoutsEnabled:          r.PayoutsEnabled,
			VettingStatus:           r.VettingStatus,
			VettingCredentials:      r.VettingCredentials,
			VettingCulturalReview:   r.VettingCulturalReview,
			VettingTrialSessions:    r.VettingTrialSessions,
			CancellationWindowHours: r.CancellationWindowHours,
			CreatedAt:               r.CreatedAt,
			BookingsCount:           r.BookingsCount,
		}
	}
	return items, total, nil
}

// GetTherapistDetail returns complete details of a therapist by ID.
func (s *Service) GetTherapistDetail(ctx context.Context, id uuid.UUID) (*TherapistListItem, error) {
	var r struct {
		ID                      uuid.UUID
		UserID                  uuid.UUID
		Name                    string
		NameFa                  *string
		Email                   string
		Headline                *string
		HeadlineFa              *string
		Specialties             datatypes.JSON
		Dialects                datatypes.JSON
		LicenseCountry          *string
		LicenseRegion           *string
		LicenseNumber           *string
		SessionPriceCents       int32
		Currency                string
		Timezone                string
		StripeAccountID         *string
		PayoutsEnabled          bool
		VettingStatus           string
		VettingCredentials      string
		VettingCulturalReview   string
		VettingTrialSessions    string
		CancellationWindowHours int32
		CreatedAt               time.Time
		BookingsCount           int64
	}
	err := s.db.WithContext(ctx).Table("therapist_profiles AS tp").
		Joins(`JOIN "user" AS u ON u.id = tp.user_id`).
		Where("tp.id = ?", id).
		Select(`
			tp.id, tp.user_id, u.name, tp.name_fa, u.email, tp.headline, tp.headline_fa,
			tp.specialties, tp.dialects, tp.license_country, tp.license_region, tp.license_number,
			tp.session_price_cents, tp.currency, tp.timezone, tp.stripe_account_id, tp.payouts_enabled,
			tp.vetting_status, tp.vetting_credentials, tp.vetting_cultural_review, tp.vetting_trial_sessions,
			tp.cancellation_window_hours, tp.created_at,
			COALESCE((SELECT COUNT(*) FROM bookings b WHERE b.therapist_id = tp.id), 0) AS bookings_count
		`).Scan(&r).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, s.store("get_therapist", err)
	}
	if r.ID == uuid.Nil {
		return nil, ErrNotFound
	}

	return &TherapistListItem{
		ID:                      r.ID,
		UserID:                  r.UserID,
		Name:                    r.Name,
		NameFa:                  r.NameFa,
		Email:                   r.Email,
		Headline:                r.Headline,
		HeadlineFa:              r.HeadlineFa,
		Specialties:             r.Specialties,
		Dialects:                r.Dialects,
		LicenseCountry:          r.LicenseCountry,
		LicenseRegion:           r.LicenseRegion,
		LicenseNumber:           r.LicenseNumber,
		SessionPriceCents:       r.SessionPriceCents,
		Currency:                r.Currency,
		Timezone:                r.Timezone,
		StripeAccountID:         r.StripeAccountID,
		PayoutsEnabled:          r.PayoutsEnabled,
		VettingStatus:           r.VettingStatus,
		VettingCredentials:      r.VettingCredentials,
		VettingCulturalReview:   r.VettingCulturalReview,
		VettingTrialSessions:    r.VettingTrialSessions,
		CancellationWindowHours: r.CancellationWindowHours,
		CreatedAt:               r.CreatedAt,
		BookingsCount:           r.BookingsCount,
	}, nil
}

// CreateTherapistInput is the input to onboard a therapist.
type CreateTherapistInput struct {
	Name                    string   `json:"name"`
	NameFa                  *string  `json:"nameFa"`
	Email                   string   `json:"email"`
	Password                string   `json:"password"`
	Headline                *string  `json:"headline"`
	HeadlineFa              *string  `json:"headlineFa"`
	Bio                     *string  `json:"bio"`
	BioFa                   *string  `json:"bioFa"`
	Specialties             []string `json:"specialties"`
	Dialects                []string `json:"dialects"`
	LicenseCountry          *string  `json:"licenseCountry"`
	LicenseRegion           *string  `json:"licenseRegion"`
	LicenseNumber           *string  `json:"licenseNumber"`
	SessionPriceCents       int32    `json:"sessionPriceCents"`
	Currency                *string  `json:"currency"`
	Timezone                string   `json:"timezone"`
	CancellationWindowHours *int32   `json:"cancellationWindowHours"`
	PayoutsEnabled          *bool    `json:"payoutsEnabled"`
	VettingStatus           *string  `json:"vettingStatus"`
	VettingCredentials      *string  `json:"vettingCredentials"`
	VettingCulturalReview   *string  `json:"vettingCulturalReview"`
	VettingTrialSessions    *string  `json:"vettingTrialSessions"`
}

// CreateTherapist creates an account and therapist profile.
func (s *Service) CreateTherapist(ctx context.Context, in CreateTherapistInput) (model.TherapistProfile, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	name := strings.TrimSpace(in.Name)
	if email == "" || name == "" || in.Password == "" {
		return model.TherapistProfile{}, ErrInvalid
	}

	var count int64
	_ = s.db.WithContext(ctx).Model(&model.User{}).Where("email = ?", email).Count(&count).Error
	if count > 0 {
		return model.TherapistProfile{}, ErrEmailTaken
	}

	hash, err := password.Hash(in.Password)
	if err != nil {
		return model.TherapistProfile{}, s.store("hash_pwd", err)
	}

	now := s.now()
	u := model.User{
		ID:            uuid.New(),
		Name:          name,
		Email:         email,
		EmailVerified: true,
		Role:          roles.Therapist,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	tz := in.Timezone
	if tz == "" {
		tz = "UTC"
	}
	price := in.SessionPriceCents
	if price <= 0 {
		var singlePlan model.PricingPlan
		if err := s.db.WithContext(ctx).Where("type = ? AND active = ?", "session", true).Order("created_at desc").Take(&singlePlan).Error; err == nil && singlePlan.PriceCents > 0 {
			price = singlePlan.PriceCents
		} else {
			price = int32(payments.ListSessionPriceCents)
		}
	}
	currency := "USD"
	if in.Currency != nil && *in.Currency != "" {
		currency = strings.ToUpper(strings.TrimSpace(*in.Currency))
	}
	cancelHours := int32(24)
	if in.CancellationWindowHours != nil && *in.CancellationWindowHours >= 0 {
		cancelHours = *in.CancellationWindowHours
	}
	payouts := false
	if in.PayoutsEnabled != nil {
		payouts = *in.PayoutsEnabled
	}
	vStatus := "pending"
	if in.VettingStatus != nil && *in.VettingStatus != "" {
		vStatus = *in.VettingStatus
	}
	vCred := "pending"
	if in.VettingCredentials != nil && *in.VettingCredentials != "" {
		vCred = *in.VettingCredentials
	} else if vStatus == "approved" {
		vCred = "passed"
	}
	vCult := "pending"
	if in.VettingCulturalReview != nil && *in.VettingCulturalReview != "" {
		vCult = *in.VettingCulturalReview
	} else if vStatus == "approved" {
		vCult = "passed"
	}
	vTrial := "pending"
	if in.VettingTrialSessions != nil && *in.VettingTrialSessions != "" {
		vTrial = *in.VettingTrialSessions
	} else if vStatus == "approved" {
		vTrial = "passed"
	}

	specJSON := datatypes.JSON([]byte("[]"))
	if len(in.Specialties) > 0 {
		if b, err := json.Marshal(in.Specialties); err == nil {
			specJSON = datatypes.JSON(b)
		}
	}
	diaJSON := datatypes.JSON([]byte("[]"))
	if len(in.Dialects) > 0 {
		if b, err := json.Marshal(in.Dialects); err == nil {
			diaJSON = datatypes.JSON(b)
		}
	}

	tp := model.TherapistProfile{
		ID:                      uuid.New(),
		UserID:                  u.ID,
		NameFa:                  in.NameFa,
		Headline:                in.Headline,
		HeadlineFa:              in.HeadlineFa,
		Bio:                     in.Bio,
		BioFa:                   in.BioFa,
		LicenseCountry:          in.LicenseCountry,
		LicenseRegion:           in.LicenseRegion,
		LicenseNumber:           in.LicenseNumber,
		SessionPriceCents:       price,
		Currency:                currency,
		Timezone:                tz,
		PayoutsEnabled:          payouts,
		VettingStatus:           vStatus,
		VettingCredentials:      vCred,
		VettingCulturalReview:   vCult,
		VettingTrialSessions:    vTrial,
		CancellationWindowHours: cancelHours,
		CreatedAt:               now,
		UpdatedAt:               now,
		Specialties:             specJSON,
		Dialects:                diaJSON,
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		acc := model.Account{
			ID:         uuid.New(),
			AccountID:  email,
			ProviderID: "credential",
			UserID:     u.ID,
			Password:   &hash,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := tx.Create(&acc).Error; err != nil {
			return err
		}
		if err := tx.Create(&tp).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return model.TherapistProfile{}, s.store("create_therapist_tx", err)
	}

	return tp, nil
}

// UpdateTherapistInput is the input to edit therapist profile fields.
type UpdateTherapistInput struct {
	Headline                *string  `json:"headline"`
	HeadlineFa              *string  `json:"headlineFa"`
	Bio                     *string  `json:"bio"`
	BioFa                   *string  `json:"bioFa"`
	NameFa                  *string  `json:"nameFa"`
	Specialties             []string `json:"specialties"`
	Dialects                []string `json:"dialects"`
	SessionPriceCents       *int32   `json:"sessionPriceCents"`
	Currency                *string  `json:"currency"`
	Timezone                *string  `json:"timezone"`
	CancellationWindowHours *int32   `json:"cancellationWindowHours"`
	LicenseCountry          *string  `json:"licenseCountry"`
	LicenseRegion           *string  `json:"licenseRegion"`
	LicenseNumber           *string  `json:"licenseNumber"`
	PayoutsEnabled          *bool    `json:"payoutsEnabled"`
	VettingStatus           *string  `json:"vettingStatus"`
	VettingCredentials      *string  `json:"vettingCredentials"`
	VettingCulturalReview   *string  `json:"vettingCulturalReview"`
	VettingTrialSessions    *string  `json:"vettingTrialSessions"`
}

// UpdateTherapist modifies therapist profile attributes.
func (s *Service) UpdateTherapist(ctx context.Context, id uuid.UUID, in UpdateTherapistInput) error {
	updates := map[string]any{"updated_at": s.now()}
	if in.Headline != nil {
		updates["headline"] = in.Headline
	}
	if in.HeadlineFa != nil {
		updates["headline_fa"] = in.HeadlineFa
	}
	if in.Bio != nil {
		updates["bio"] = in.Bio
	}
	if in.BioFa != nil {
		updates["bio_fa"] = in.BioFa
	}
	if in.NameFa != nil {
		updates["name_fa"] = in.NameFa
	}
	if in.Specialties != nil {
		if b, err := json.Marshal(in.Specialties); err == nil {
			updates["specialties"] = datatypes.JSON(b)
		}
	}
	if in.Dialects != nil {
		if b, err := json.Marshal(in.Dialects); err == nil {
			updates["dialects"] = datatypes.JSON(b)
		}
	}
	if in.SessionPriceCents != nil && *in.SessionPriceCents > 0 {
		updates["session_price_cents"] = *in.SessionPriceCents
	}
	if in.Currency != nil {
		updates["currency"] = strings.ToUpper(strings.TrimSpace(*in.Currency))
	}
	if in.Timezone != nil && *in.Timezone != "" {
		updates["timezone"] = *in.Timezone
	}
	if in.CancellationWindowHours != nil && *in.CancellationWindowHours >= 0 {
		updates["cancellation_window_hours"] = *in.CancellationWindowHours
	}
	if in.LicenseCountry != nil {
		updates["license_country"] = in.LicenseCountry
	}
	if in.LicenseRegion != nil {
		updates["license_region"] = in.LicenseRegion
	}
	if in.LicenseNumber != nil {
		updates["license_number"] = in.LicenseNumber
	}
	if in.PayoutsEnabled != nil {
		updates["payouts_enabled"] = *in.PayoutsEnabled
	}
	if in.VettingStatus != nil {
		updates["vetting_status"] = *in.VettingStatus
	}
	if in.VettingCredentials != nil {
		updates["vetting_credentials"] = *in.VettingCredentials
	}
	if in.VettingCulturalReview != nil {
		updates["vetting_cultural_review"] = *in.VettingCulturalReview
	}
	if in.VettingTrialSessions != nil {
		updates["vetting_trial_sessions"] = *in.VettingTrialSessions
	}

	res := s.db.WithContext(ctx).Model(&model.TherapistProfile{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return s.store("update_therapist", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateTherapistStatus advances lifecycle stage and records a follow-up log.
func (s *Service) UpdateTherapistStatus(ctx context.Context, therapistID uuid.UUID, stage, toStatus string, note *string, adminID uuid.UUID) error {
	var tp model.TherapistProfile
	if err := s.db.WithContext(ctx).Where("id = ?", therapistID).Take(&tp).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}

	fromStatus := tp.VettingStatus
	now := s.now()

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if toStatus != "" && toStatus != fromStatus {
			if err := tx.Model(&tp).Updates(map[string]any{
				"vetting_status": toStatus,
				"updated_at":     now,
			}).Error; err != nil {
				return err
			}
		}

		logRow := model.TherapistStatusLog{
			ID:              uuid.New(),
			TherapistID:     therapistID,
			FromStatus:      fromStatus,
			ToStatus:        toStatus,
			Stage:           stage,
			Note:            note,
			CreatedByUserID: adminID,
			CreatedAt:       now,
		}
		return tx.Create(&logRow).Error
	})
}

// GetStatusHistory returns the timeline audit trail of therapist status changes.
func (s *Service) GetStatusHistory(ctx context.Context, therapistID uuid.UUID) ([]model.TherapistStatusLog, error) {
	var logs []model.TherapistStatusLog
	err := s.db.WithContext(ctx).Where("therapist_id = ?", therapistID).
		Order("created_at DESC").Find(&logs).Error
	return logs, err
}
