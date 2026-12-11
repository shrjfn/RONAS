package model

import (
	"time"

	"github.com/google/uuid"
)

// TherapistStatusLog records the audit history and timeline of therapist status transitions and notes.
type TherapistStatusLog struct {
	ID          uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	TherapistID uuid.UUID `gorm:"column:therapist_id;type:uuid;not null;index:therapist_status_logs_therapist_idx"`
	FromStatus  string    `gorm:"column:from_status;type:text;not null"`
	ToStatus    string    `gorm:"column:to_status;type:text;not null"`
	Stage       string    `gorm:"column:stage;type:text;not null"`
	Note        *string   `gorm:"column:note;type:text"`
	// Outcome is the step decision (passed, failed, pending) when Stage names a
	// vetting step; empty for a note or a reset.
	Outcome         *string   `gorm:"column:outcome;type:text"`
	CreatedByUserID uuid.UUID `gorm:"column:created_by_user_id;type:uuid;not null"`
	CreatedAt       time.Time `gorm:"column:created_at;type:timestamptz;not null"`
}

func (TherapistStatusLog) TableName() string { return "therapist_status_logs" }
