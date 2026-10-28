package model

import (
	"time"

	"github.com/google/uuid"
)

// Subscription is one Care plan billing period. Money is integer minor units.
// Provider is stripe or paypal, and the matching external id is set.
type Subscription struct {
	ID                   uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	ClientID             uuid.UUID `gorm:"column:client_id;type:uuid;not null;index:subscriptions_client_idx"`
	StripeSubscriptionID *string   `gorm:"column:stripe_subscription_id;type:text;unique"`
	StripeCustomerID     *string   `gorm:"column:stripe_customer_id;type:text"`
	Provider             string    `gorm:"column:provider;type:text;not null;default:stripe"`
	PayPalSubscriptionID *string   `gorm:"column:paypal_subscription_id;type:text;unique"`
	Plan                 string    `gorm:"column:plan;type:text;not null;default:care_monthly"`
	Status               string    `gorm:"column:status;type:text;not null;default:incomplete"`
	SessionsPerPeriod    int32     `gorm:"column:sessions_per_period;type:integer;not null"`
	PriceCents           int32     `gorm:"column:price_cents;type:integer;not null"`
	Currency             string    `gorm:"column:currency;type:text;not null;default:USD"`
	CurrentPeriodStart   time.Time `gorm:"column:current_period_start;type:timestamptz;not null"`
	CurrentPeriodEnd     time.Time `gorm:"column:current_period_end;type:timestamptz;not null"`
	CreatedAt            time.Time `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt            time.Time `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (Subscription) TableName() string { return "subscriptions" }

// SessionPackage is a prepaid block of sessions. Money is integer minor units.
type SessionPackage struct {
	ID                      uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	ClientID                uuid.UUID `gorm:"column:client_id;type:uuid;not null;index:session_packages_client_idx,priority:1"`
	TherapistID             uuid.UUID `gorm:"column:therapist_id;type:uuid;not null"`
	SessionsTotal           int32     `gorm:"column:sessions_total;type:integer;not null"`
	SessionPriceCents       int32     `gorm:"column:session_price_cents;type:integer;not null"`
	PriceCents              int32     `gorm:"column:price_cents;type:integer;not null"`
	Currency                string    `gorm:"column:currency;type:text;not null;default:USD"`
	Status                  string    `gorm:"column:status;type:text;not null;default:pending;index:session_packages_client_idx,priority:2"`
	AutoRenew               bool      `gorm:"column:auto_renew;type:boolean;not null;default:false"`
	StripeCheckoutSessionID *string   `gorm:"column:stripe_checkout_session_id;type:text;index:session_packages_checkout_idx"`
	StripePaymentIntentID   *string   `gorm:"column:stripe_payment_intent_id;type:text"`
	PayPalOrderID           *string   `gorm:"column:paypal_order_id;type:text;index:session_packages_paypal_order_idx"`
	PayPalCaptureID         *string   `gorm:"column:paypal_capture_id;type:text"`
	ExpiresAt               time.Time `gorm:"column:expires_at;type:timestamptz;not null"`
	CreatedAt               time.Time `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt               time.Time `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (SessionPackage) TableName() string { return "session_packages" }

// GiftCode is a bearer credential. Code must not be logged.
type GiftCode struct {
	ID             uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	Code           string     `gorm:"column:code;type:text;not null;unique"`
	AmountCents    int32      `gorm:"column:amount_cents;type:integer;not null"`
	RemainingCents int32      `gorm:"column:remaining_cents;type:integer;not null"`
	Currency       string     `gorm:"column:currency;type:text;not null;default:USD"`
	RecipientEmail *string    `gorm:"column:recipient_email;type:text"`
	Note           *string    `gorm:"column:note;type:text"`
	IssuedByUserID *uuid.UUID `gorm:"column:issued_by_user_id;type:uuid"`
	Status         string     `gorm:"column:status;type:text;not null;default:active"`
	ExpiresAt      *time.Time `gorm:"column:expires_at;type:timestamptz"`
	CreatedAt      time.Time  `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt      time.Time  `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (GiftCode) TableName() string { return "gift_codes" }

// GiftRedemption is the ledger row that draws a gift code onto one booking.
type GiftRedemption struct {
	ID          uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	GiftCodeID  uuid.UUID `gorm:"column:gift_code_id;type:uuid;not null;index:gift_redemptions_code_idx"`
	ClientID    uuid.UUID `gorm:"column:client_id;type:uuid;not null"`
	BookingID   uuid.UUID `gorm:"column:booking_id;type:uuid;not null;unique"`
	AmountCents int32     `gorm:"column:amount_cents;type:integer;not null"`
	Status      string    `gorm:"column:status;type:text;not null;default:held"`
	CreatedAt   time.Time `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt   time.Time `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (GiftRedemption) TableName() string { return "gift_redemptions" }

// PaymentEvent records a processed provider event id so webhooks can be replayed.
type PaymentEvent struct {
	ID         uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	Provider   string    `gorm:"column:provider;type:text;not null;uniqueIndex:payment_events_provider_external_id_uq,priority:1"`
	ExternalID string    `gorm:"column:external_id;type:text;not null;uniqueIndex:payment_events_provider_external_id_uq,priority:2"`
	CreatedAt  time.Time `gorm:"column:created_at;type:timestamptz;not null"`
}

func (PaymentEvent) TableName() string { return "payment_events" }
