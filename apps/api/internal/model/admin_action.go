package model

import (
	"time"

	"github.com/google/uuid"
)

// AdminAction is one staff action outside a client's records (audit G-17):
// an admin change (Detail is the method and route pattern) or a reviewer
// opening a vetting document. It is a reference; it never holds a submitted
// value. Reads of client records stay in audit_logs.
type AdminAction struct {
	ID          uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	ActorUserID uuid.UUID  `gorm:"column:actor_user_id;type:uuid;not null;index:admin_actions_actor_idx,priority:1"`
	Action      string     `gorm:"column:action;type:text;not null"`
	Detail      *string    `gorm:"column:detail;type:text"`
	SubjectID   *uuid.UUID `gorm:"column:subject_id;type:uuid;index:admin_actions_subject_idx"`
	CreatedAt   time.Time  `gorm:"column:created_at;type:timestamptz;not null;index:admin_actions_created_idx;index:admin_actions_actor_idx,priority:2"`
}

func (AdminAction) TableName() string { return "admin_actions" }
