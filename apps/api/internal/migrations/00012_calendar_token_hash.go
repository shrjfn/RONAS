package migrations

import (
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// hashCalendarTokens stores the ICS feed token as a SHA-256 hash (audit J-09).
// Existing tokens are hashed in place and cleared, so every calendar already
// subscribed keeps working. Running it again changes nothing.
func hashCalendarTokens(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&model.User{}); err != nil {
		return wrap("calendar token hash column", err)
	}
	if err := tx.Exec(`UPDATE "user"
		SET calendar_token_hash = encode(sha256(convert_to(calendar_token, 'UTF8')), 'hex'), calendar_token = NULL
		WHERE calendar_token IS NOT NULL`).Error; err != nil {
		return wrap("hash calendar tokens", err)
	}
	return nil
}
