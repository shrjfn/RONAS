package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// TherapistProfile is the public therapist record. Specialties and dialects
// are jsonb arrays. License numbers must not be logged.
type TherapistProfile struct {
	ID          uuid.UUID      `gorm:"column:id;type:uuid;primaryKey"`
	UserID      uuid.UUID      `gorm:"column:user_id;type:uuid;not null;unique"`
	Headline    *string        `gorm:"column:headline;type:text"`
	Bio         *string        `gorm:"column:bio;type:text"`
	NameFa      *string        `gorm:"column:name_fa;type:text"`
	HeadlineFa  *string        `gorm:"column:headline_fa;type:text"`
	BioFa       *string        `gorm:"column:bio_fa;type:text"`
	Specialties datatypes.JSON `gorm:"column:specialties;type:jsonb;not null;default:'[]'::jsonb"`
	Dialects    datatypes.JSON `gorm:"column:dialects;type:jsonb;not null;default:'[]'::jsonb"`
	// Approaches are keys from onboarding.Approaches (migration 00014).
	Approaches            datatypes.JSON `gorm:"column:approaches;type:jsonb;not null;default:'[]'::jsonb"`
	LicenseCountry        *string        `gorm:"column:license_country;type:text"`
	LicenseRegion         *string        `gorm:"column:license_region;type:text"`
	LicenseNumber         *string        `gorm:"column:license_number;type:text"`
	SessionPriceCents     int32          `gorm:"column:session_price_cents;type:integer;not null;default:5000"`
	Currency              string         `gorm:"column:currency;type:text;not null;default:USD"`
	Timezone              string         `gorm:"column:timezone;type:text;not null;default:UTC"`
	StripeAccountID       *string        `gorm:"column:stripe_account_id;type:text"`
	PayoutsEnabled        bool           `gorm:"column:payouts_enabled;type:boolean;not null;default:false"`
	VettingStatus         string         `gorm:"column:vetting_status;type:text;not null;default:pending"`
	VettingCredentials    string         `gorm:"column:vetting_credentials;type:text;not null;default:pending"`
	VettingCulturalReview string         `gorm:"column:vetting_cultural_review;type:text;not null;default:pending"`
	VettingTrialSessions  string         `gorm:"column:vetting_trial_sessions;type:text;not null;default:pending"`
	// VettingCredentialsBy is the reviewer who last passed credentials. The
	// approving decision must come from someone else (audit G-10).
	VettingCredentialsBy    *uuid.UUID `gorm:"column:vetting_credentials_by;type:uuid" json:"-"`
	CancellationWindowHours int32      `gorm:"column:cancellation_window_hours;type:integer;not null;default:24"`
	CreatedAt               time.Time  `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt               time.Time  `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (TherapistProfile) TableName() string { return "therapist_profiles" }

// ClientProfile is the client record. Concerns are a jsonb array.
// IntakeNoteEncrypted is application v1 ciphertext.
type ClientProfile struct {
	ID                          uuid.UUID      `gorm:"column:id;type:uuid;primaryKey"`
	UserID                      uuid.UUID      `gorm:"column:user_id;type:uuid;not null;unique"`
	Timezone                    string         `gorm:"column:timezone;type:text;not null;default:UTC"`
	PreferredLocale             string         `gorm:"column:preferred_locale;type:text;not null;default:fa"`
	Concerns                    datatypes.JSON `gorm:"column:concerns;type:jsonb;not null;default:'[]'::jsonb"`
	BudgetTier                  string         `gorm:"column:budget_tier;type:text;not null;default:standard"`
	PreferredDialect            string         `gorm:"column:preferred_dialect;type:text;not null;default:farsi"`
	StripeCustomerID            *string        `gorm:"column:stripe_customer_id;type:text"`
	SelectedTherapistID         *uuid.UUID     `gorm:"column:selected_therapist_id;type:uuid"`
	IntakeNoteEncrypted         *string        `gorm:"column:intake_note_encrypted;type:text"`
	IntakeCrisisFlagged         bool           `gorm:"column:intake_crisis_flagged;type:boolean;not null;default:false"`
	IntroOfferAnsweredAt        *time.Time     `gorm:"column:intro_offer_answered_at;type:timestamptz"`
	IntroSessionOptIn           bool           `gorm:"column:intro_session_opt_in;type:boolean;not null;default:false"`
	ShareProgressWithTherapist  bool           `gorm:"column:share_progress_with_therapist;type:boolean;not null;default:false"`
	AutoRenewOptIn              bool           `gorm:"column:auto_renew_opt_in;type:boolean;not null;default:false"`
	AutoSubscriptionActivatedAt *time.Time     `gorm:"column:auto_subscription_activated_at;type:timestamptz"`
	CreatedAt                   time.Time      `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt                   time.Time      `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (ClientProfile) TableName() string { return "client_profiles" }
