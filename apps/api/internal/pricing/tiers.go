// Package pricing reads the admin pricing settings that every charge shares.
// It exists apart from internal/payments so that bookings, matches, groups,
// and payments can all read it without an import cycle.
package pricing

import (
	"context"
	"encoding/json"

	domain "github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// ConfigKey is the system_settings row that holds the admin pricing settings.
const ConfigKey = "pricing.config"

// stored is the part of the settings row that changes a charge.
type stored struct {
	TierDiscounts map[string]int64 `json:"tierDiscounts"`
	TierMaxPrices map[string]int64 `json:"tierMaxPrices"`
}

// Tiers is the default tiers with the admin's valid overrides applied. A
// missing or unreadable row leaves the defaults, which is what the public
// pricing shows in that case too.
func Tiers(ctx context.Context, db *gorm.DB) domain.Tiers {
	tiers := domain.DefaultTiers()
	var row model.SystemSetting
	if err := db.WithContext(ctx).Where("key = ?", ConfigKey).Take(&row).Error; err != nil || len(row.ValueJSON) == 0 {
		return tiers
	}
	var s stored
	if json.Unmarshal(row.ValueJSON, &s) != nil {
		return tiers
	}
	return tiers.With(s.TierDiscounts, s.TierMaxPrices)
}
