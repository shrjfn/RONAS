package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// VoucherContract defines the configuration, discount model, scope, and duration
// terms of vouchers. Compatible with Stripe Coupons and Subscriptions.
type VoucherContract struct {
	ID                      uuid.UUID      `gorm:"column:id;type:uuid;primaryKey"`
	Title                   string         `gorm:"column:title;type:text;not null"`
	Description             *string        `gorm:"column:description;type:text"`
	DiscountType            string         `gorm:"column:discount_type;type:text;not null;default:percentage"` // percentage, fixed_amount, full_coverage
	DiscountValue           int32          `gorm:"column:discount_value;type:integer;not null"`                // basis points (e.g. 2000 = 20%) or minor cents
	Currency                string         `gorm:"column:currency;type:text;not null;default:USD"`
	TargetScope             string         `gorm:"column:target_scope;type:text;not null;default:all"` // all, single_session, session_package, subscription
	ApplicablePlanIDs       datatypes.JSON `gorm:"column:applicable_plan_ids;type:jsonb;not null;default:'[]'::jsonb"`
	StripeDurationRule      string         `gorm:"column:stripe_duration_rule;type:text;not null;default:once"` // once, repeating, forever
	DurationInMonths        *int32         `gorm:"column:duration_in_months;type:integer"`
	MaxRedemptionsTotal     *int32         `gorm:"column:max_redemptions_total;type:integer"`
	MaxRedemptionsPerClient int32          `gorm:"column:max_redemptions_per_client;type:integer;not null;default:1"`
	StripeCouponID          *string        `gorm:"column:stripe_coupon_id;type:text"`
	StartsAt                time.Time      `gorm:"column:starts_at;type:timestamptz;not null"`
	ExpiresAt               *time.Time     `gorm:"column:expires_at;type:timestamptz"`
	Status                  string         `gorm:"column:status;type:text;not null;default:active"` // active, paused, archived
	CreatedAt               time.Time      `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt               time.Time      `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (VoucherContract) TableName() string { return "voucher_contracts" }

// Voucher is a unique redeemable code tied to a VoucherContract.
type Voucher struct {
	ID                    uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	ContractID            uuid.UUID `gorm:"column:contract_id;type:uuid;not null;index:vouchers_contract_idx"`
	Code                  string    `gorm:"column:code;type:text;not null;uniqueIndex:vouchers_code_uq"`
	RecipientEmail        *string   `gorm:"column:recipient_email;type:text"`
	StripePromotionCodeID *string   `gorm:"column:stripe_promotion_code_id;type:text"`
	RedemptionCount       int32     `gorm:"column:redemption_count;type:integer;not null;default:0"`
	Status                string    `gorm:"column:status;type:text;not null;default:active"` // active, exhausted, voided
	CreatedAt             time.Time `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt             time.Time `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (Voucher) TableName() string { return "vouchers" }

// VoucherRedemption is the ledger entry recording each voucher use.
type VoucherRedemption struct {
	ID                   uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	VoucherID            uuid.UUID  `gorm:"column:voucher_id;type:uuid;not null;index:voucher_redemptions_voucher_idx"`
	ClientID             uuid.UUID  `gorm:"column:client_id;type:uuid;not null;index:voucher_redemptions_client_idx"`
	BookingID            *uuid.UUID `gorm:"column:booking_id;type:uuid;index:voucher_redemptions_booking_idx"`
	SubscriptionID       *uuid.UUID `gorm:"column:subscription_id;type:uuid"`
	PackageID            *uuid.UUID `gorm:"column:package_id;type:uuid"`
	DiscountAppliedCents int32      `gorm:"column:discount_applied_cents;type:integer;not null"`
	RedeemedAt           time.Time  `gorm:"column:redeemed_at;type:timestamptz;not null"`
}

func (VoucherRedemption) TableName() string { return "voucher_redemptions" }
