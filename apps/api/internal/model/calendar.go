package model

import (
	"time"

	"github.com/google/uuid"
)

// CalendarConnection stores OAuth tokens as application v1 ciphertext.
type CalendarConnection struct {
	ID                    uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	UserID                uuid.UUID `gorm:"column:user_id;type:uuid;not null;uniqueIndex:calendar_connections_user_provider_uq,priority:1"`
	Provider              string    `gorm:"column:provider;type:text;not null;uniqueIndex:calendar_connections_user_provider_uq,priority:2"`
	AccessTokenEncrypted  string    `gorm:"column:access_token_encrypted;type:text;not null"`
	RefreshTokenEncrypted *string   `gorm:"column:refresh_token_encrypted;type:text"`
	ExpiresAt             time.Time `gorm:"column:expires_at;type:timestamptz;not null"`
	CreatedAt             time.Time `gorm:"column:created_at;type:timestamptz;not null"`
}

func (CalendarConnection) TableName() string { return "calendar_connections" }
