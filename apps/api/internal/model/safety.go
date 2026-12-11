package model

import (
	"time"

	"github.com/google/uuid"
)

// SafetyFollowUp is the task a crisis flag opens (audit F-02, J-04). It holds a
// reference to the flagged record and the client, never the flagged text.
// Outcome is a fixed code; there is no free-text note.
type SafetyFollowUp struct {
	ID             uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	Source         string     `gorm:"column:source;type:text;not null"`
	SourceID       uuid.UUID  `gorm:"column:source_id;type:uuid;not null"`
	ClientID       uuid.UUID  `gorm:"column:client_id;type:uuid;not null;index:safety_follow_ups_client_idx"`
	Status         string     `gorm:"column:status;type:text;not null;default:open;index:safety_follow_ups_status_due_idx,priority:1"`
	DueAt          time.Time  `gorm:"column:due_at;type:timestamptz;not null;index:safety_follow_ups_status_due_idx,priority:2"`
	OwnerUserID    *uuid.UUID `gorm:"column:owner_user_id;type:uuid"`
	Outcome        *string    `gorm:"column:outcome;type:text"`
	ClosedByUserID *uuid.UUID `gorm:"column:closed_by_user_id;type:uuid"`
	ClosedAt       *time.Time `gorm:"column:closed_at;type:timestamptz"`
	CreatedAt      time.Time  `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt      time.Time  `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (SafetyFollowUp) TableName() string { return "safety_follow_ups" }
