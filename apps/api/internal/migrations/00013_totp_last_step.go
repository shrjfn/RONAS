package migrations

import (
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// addTOTPLastStep records the last accepted TOTP step, so a code cannot be
// replayed within its validity window.
func addTOTPLastStep(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&model.TwoFactor{}); err != nil {
		return wrap("two-factor last step", err)
	}
	return nil
}
