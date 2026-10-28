package model

import (
	"time"

	"github.com/google/uuid"
)

// Booking is one client session. Money columns are integer minor units.
// PaymentProvider is stripe, paypal, manual, or none.
type Booking struct {
	ID                      uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	ClientID                uuid.UUID  `gorm:"column:client_id;type:uuid;not null;index:bookings_client_idx"`
	TherapistID             uuid.UUID  `gorm:"column:therapist_id;type:uuid;not null;index:bookings_therapist_idx;index:bookings_payout_owed_idx,where:payout_state = 'owed'"`
	StartsAt                time.Time  `gorm:"column:starts_at;type:timestamptz;not null;index:bookings_starts_at_idx"`
	DurationMin             int32      `gorm:"column:duration_min;type:integer;not null;default:50"`
	Format                  string     `gorm:"column:format;type:text;not null;default:video"`
	Status                  string     `gorm:"column:status;type:text;not null;default:pending"`
	PriceCents              int32      `gorm:"column:price_cents;type:integer;not null"`
	Currency                string     `gorm:"column:currency;type:text;not null;default:USD"`
	IsIntroSession          bool       `gorm:"column:is_intro_session;type:boolean;not null;default:false"`
	VideoRoomURL            *string    `gorm:"column:video_room_url;type:text"`
	PaymentStatus           string     `gorm:"column:payment_status;type:text;not null;default:unpaid"`
	PaymentProvider         string     `gorm:"column:payment_provider;type:text;not null;default:none"`
	SubscriptionID          *uuid.UUID `gorm:"column:subscription_id;type:uuid"`
	PackageID               *uuid.UUID `gorm:"column:package_id;type:uuid"`
	StripeCheckoutSessionID *string    `gorm:"column:stripe_checkout_session_id;type:text"`
	StripePaymentIntentID   *string    `gorm:"column:stripe_payment_intent_id;type:text"`
	StripeTransferID        *string    `gorm:"column:stripe_transfer_id;type:text"`
	PayPalOrderID           *string    `gorm:"column:paypal_order_id;type:text"`
	PayPalCaptureID         *string    `gorm:"column:paypal_capture_id;type:text"`
	// PayoutState is owed for money that arrived in PayPal. See migration 00003.
	PayoutState          string     `gorm:"column:payout_state;type:text;not null;default:none"`
	GiftCreditCents      int32      `gorm:"column:gift_credit_cents;type:integer;not null;default:0"`
	PlatformFeeCents     int32      `gorm:"column:platform_fee_cents;type:integer;not null;default:0"`
	TherapistPayoutCents int32      `gorm:"column:therapist_payout_cents;type:integer;not null;default:0"`
	LateCancelled        bool       `gorm:"column:late_cancelled;type:boolean;not null;default:false"`
	Reminder24hSentAt    *time.Time `gorm:"column:reminder_24h_sent_at;type:timestamptz"`
	Reminder1hSentAt     *time.Time `gorm:"column:reminder_1h_sent_at;type:timestamptz"`
	CreatedAt            time.Time  `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt            time.Time  `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (Booking) TableName() string { return "bookings" }

// SyncedCalendarEvent links a booking to an external calendar event.
type SyncedCalendarEvent struct {
	ID              uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	BookingID       uuid.UUID `gorm:"column:booking_id;type:uuid;not null;index:synced_calendar_events_booking_idx"`
	ConnectionID    uuid.UUID `gorm:"column:connection_id;type:uuid;not null"`
	ExternalEventID string    `gorm:"column:external_event_id;type:text;not null"`
	CreatedAt       time.Time `gorm:"column:created_at;type:timestamptz;not null"`
}

func (SyncedCalendarEvent) TableName() string { return "synced_calendar_events" }
