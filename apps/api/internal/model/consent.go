package model

import (
	"time"

	"github.com/google/uuid"
)

// ConsentEvent is one grant or withdrawal (audit F-07). The table is
// append-only: the latest event per user and kind is the current state, and
// the history is the record a supervisory authority may ask for. Version is
// the legal-text version the person saw.
type ConsentEvent struct {
	ID        uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	UserID    uuid.UUID `gorm:"column:user_id;type:uuid;not null;index:consent_events_user_kind_idx,priority:1"`
	Kind      string    `gorm:"column:kind;type:text;not null;index:consent_events_user_kind_idx,priority:2"`
	Action    string    `gorm:"column:action;type:text;not null"`
	Version   string    `gorm:"column:version;type:text;not null"`
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz;not null;index:consent_events_user_kind_idx,priority:3"`
}

func (ConsentEvent) TableName() string { return "consent_events" }
