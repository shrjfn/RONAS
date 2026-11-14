package model

import (
	"time"

	"github.com/google/uuid"
)

// PricingPlan is a subscription plan, prepaid package, or standard rate in the catalog.
// It centralizes pricing and syncs with Stripe products and prices.
type PricingPlan struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	Key             string     `gorm:"column:key;type:text;not null;uniqueIndex:pricing_plans_key_uq"`
	Type            string     `gorm:"column:type;type:text;not null"` // 'plan', 'package', 'session'
	Name            string     `gorm:"column:name;type:text;not null"`
	NameFa          string     `gorm:"column:name_fa;type:text;not null;default:''"`
	Description     string     `gorm:"column:description;type:text;not null;default:''"`
	DescriptionFa   string     `gorm:"column:description_fa;type:text;not null;default:''"`
	PriceCents      int32      `gorm:"column:price_cents;type:integer;not null"`
	Currency        string     `gorm:"column:currency;type:text;not null;default:USD"`
	Interval        *string    `gorm:"column:interval;type:text"` // 'month' for recurring, null for one-time
	SessionsCount   int32      `gorm:"column:sessions_count;type:integer;not null;default:1"`
	DiscountBps     int32      `gorm:"column:discount_bps;type:integer;not null;default:0"`
	ValidityDays    int32      `gorm:"column:validity_days;type:integer;not null;default:0"`
	Active          bool       `gorm:"column:active;type:boolean;not null;default:true"`
	StripeProductID *string    `gorm:"column:stripe_product_id;type:text"`
	StripePriceID   *string    `gorm:"column:stripe_price_id;type:text"`
	StripeSyncedAt  *time.Time `gorm:"column:stripe_synced_at;type:timestamptz"`
	CreatedAt       time.Time  `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt       time.Time  `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (PricingPlan) TableName() string { return "pricing_plans" }
