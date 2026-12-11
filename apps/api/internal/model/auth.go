package model

import (
	"time"

	"github.com/google/uuid"
)

// User is the account row. The table name is the reserved word "user".
type User struct {
	ID            uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	Name          string    `gorm:"column:name;type:text;not null"`
	Email         string    `gorm:"column:email;type:text;not null;unique"`
	EmailVerified bool      `gorm:"column:email_verified;type:boolean;not null;default:false"`
	Image         *string   `gorm:"column:image;type:text"`
	// Role is client, therapist, admin, or super_admin. At most one row is super_admin.
	Role  string  `gorm:"column:role;type:text;not null;default:client;uniqueIndex:user_single_super_admin,where:role = 'super_admin'"`
	Phone *string `gorm:"column:phone;type:text"`
	// CalendarToken is retired: migration 00012 moved every token to its hash
	// and nothing writes it. The column stays until a migration removes it.
	CalendarToken *string `gorm:"column:calendar_token;type:text;unique"`
	// CalendarTokenHash is the SHA-256 (hex) of the private ICS feed token. The
	// token itself is shown once, when it is made (audit J-09).
	CalendarTokenHash *string   `gorm:"column:calendar_token_hash;type:text;uniqueIndex:user_calendar_token_hash_uq"`
	TwoFactorEnabled  bool      `gorm:"column:two_factor_enabled;type:boolean;not null;default:false"`
	CreatedAt         time.Time `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt         time.Time `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (User) TableName() string { return "user" }

// Account holds a credential password hash or an OAuth token row.
// Token columns are not application ciphertext.
type Account struct {
	ID                    uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	AccountID             string     `gorm:"column:account_id;type:text;not null"`
	ProviderID            string     `gorm:"column:provider_id;type:text;not null"`
	UserID                uuid.UUID  `gorm:"column:user_id;type:uuid;not null"`
	AccessToken           *string    `gorm:"column:access_token;type:text"`
	RefreshToken          *string    `gorm:"column:refresh_token;type:text"`
	IDToken               *string    `gorm:"column:id_token;type:text"`
	AccessTokenExpiresAt  *time.Time `gorm:"column:access_token_expires_at;type:timestamptz"`
	RefreshTokenExpiresAt *time.Time `gorm:"column:refresh_token_expires_at;type:timestamptz"`
	Scope                 *string    `gorm:"column:scope;type:text"`
	Password              *string    `gorm:"column:password;type:text"`
	CreatedAt             time.Time  `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt             time.Time  `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (Account) TableName() string { return "account" }

// TwoFactor stores the TOTP secret and backup codes. Those values are auth
// secrets, not application v1 ciphertext.
type TwoFactor struct {
	ID                      uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	Secret                  string    `gorm:"column:secret;type:text;not null"`
	BackupCodes             string    `gorm:"column:backup_codes;type:text;not null"`
	Verified                bool      `gorm:"column:verified;type:boolean;not null;default:false"`
	FailedVerificationCount int32     `gorm:"column:failed_verification_count;type:integer;not null;default:0"`
	// LastUsedStep is the 30-second TOTP step of the last accepted code. A code
	// from that step or an earlier one is refused, so a code works once.
	LastUsedStep int64     `gorm:"column:last_used_step;type:bigint;not null;default:0"`
	UserID       uuid.UUID `gorm:"column:user_id;type:uuid;not null"`
}

func (TwoFactor) TableName() string { return "two_factor" }

// Verification stores a hashed email or password-reset secret.
type Verification struct {
	ID         uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	Identifier string     `gorm:"column:identifier;type:text;not null"`
	Value      string     `gorm:"column:value;type:text;not null"`
	ExpiresAt  time.Time  `gorm:"column:expires_at;type:timestamptz;not null"`
	CreatedAt  *time.Time `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt  *time.Time `gorm:"column:updated_at;type:timestamptz"`
}

func (Verification) TableName() string { return "verification" }

// RefreshToken is one refresh-token jti. JTIHash is a hash, never the raw token.
type RefreshToken struct {
	ID        uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	UserID    uuid.UUID  `gorm:"column:user_id;type:uuid;not null"`
	JTIHash   string     `gorm:"column:jti_hash;type:text;not null;unique"`
	FamilyID  uuid.UUID  `gorm:"column:family_id;type:uuid;not null"`
	ExpiresAt time.Time  `gorm:"column:expires_at;type:timestamptz;not null"`
	RevokedAt *time.Time `gorm:"column:revoked_at;type:timestamptz"`
	CreatedAt time.Time  `gorm:"column:created_at;type:timestamptz;not null"`
}

func (RefreshToken) TableName() string { return "refresh_tokens" }
