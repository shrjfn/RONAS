package migrations

import (
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// addPricingPlans creates the pricing_plans table, applies its type check,
// and seeds the default plans and packages.
func addPricingPlans(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&model.PricingPlan{}); err != nil {
		return wrap("pricing plans table", err)
	}
	if err := addConstraint(tx, "pricing_plans", "pricing_plans_type_check", "CHECK (type IN ('plan', 'package', 'session'))"); err != nil {
		return wrap("pricing plans type check", err)
	}
	return seedDefaultPricingPlans(tx)
}

func seedDefaultPricingPlans(tx *gorm.DB) error {
	now := time.Now().UTC()
	month := "month"
	plans := []model.PricingPlan{
		{
			ID:            uuid.MustParse("00000000-0000-0000-0000-000000000001"),
			Key:           "care_monthly",
			Type:          "plan",
			Name:          "RONAS Care Monthly",
			NameFa:        "طرح ماهانه مراقبت روناس",
			Description:   "4 sessions per month with your dedicated therapist",
			DescriptionFa: "۴ جلسه در ماه با درمانگر اختصاصی شما",
			PriceCents:    12900,
			Currency:      "USD",
			Interval:      &month,
			SessionsCount: 4,
			DiscountBps:   0,
			ValidityDays:  30,
			Active:        true,
			CreatedAt:     now,
			UpdatedAt:     now,
		},
		{
			ID:            uuid.MustParse("00000000-0000-0000-0000-000000000002"),
			Key:           "package_4",
			Type:          "package",
			Name:          "4-Session Package",
			NameFa:        "بستهٔ ۴ جلسه‌ای",
			Description:   "Prepaid package of 4 sessions with a 10% discount",
			DescriptionFa: "بسته پیش‌پرداخت ۴ جلسه با ۱۰٪ تخفیف",
			PriceCents:    18000,
			Currency:      "USD",
			Interval:      nil,
			SessionsCount: 4,
			DiscountBps:   1000,
			ValidityDays:  120,
			Active:        true,
			CreatedAt:     now,
			UpdatedAt:     now,
		},
		{
			ID:            uuid.MustParse("00000000-0000-0000-0000-000000000003"),
			Key:           "single_session",
			Type:          "session",
			Name:          "Single Session",
			NameFa:        "جلسهٔ تک",
			Description:   "One 50-minute 1:1 therapy session",
			DescriptionFa: "یک جلسهٔ ۵۰ دقیقه‌ای گفت‌وگو با درمانگر",
			PriceCents:    5000,
			Currency:      "USD",
			Interval:      nil,
			SessionsCount: 1,
			DiscountBps:   0,
			ValidityDays:  0,
			Active:        true,
			CreatedAt:     now,
			UpdatedAt:     now,
		},
	}
	for _, p := range plans {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			DoNothing: true,
		}).Create(&p).Error; err != nil {
			return wrap("seed pricing plan "+p.Key, err)
		}
	}
	return nil
}
