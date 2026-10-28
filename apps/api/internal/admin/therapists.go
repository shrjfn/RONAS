// Package admin is the vetting queue and the admin-only vetting write.
// Approval is deterministic code: the overall status is derived from the three
// steps and is never posted by the caller.
package admin

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/domain/vetting"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/validate"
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
	db  *gorm.DB
	log *slog.Logger
	now func() time.Time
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
