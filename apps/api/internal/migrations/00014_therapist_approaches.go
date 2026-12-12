package migrations

import (
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// addTherapistApproaches adds therapist_profiles.approaches, a jsonb list of
// onboarding.Approaches keys that defaults to empty (audit F-44).
func addTherapistApproaches(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&model.TherapistProfile{}); err != nil {
		return wrap("therapist approaches", err)
	}
	return nil
}
