package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// SystemSetting is one admin setting.
// ValueJSON is for non-secrets. ValueEncrypted is the only place a gateway secret belongs.
type SystemSetting struct {
	Key            string         `gorm:"column:key;type:text;primaryKey"`
	ValueJSON      datatypes.JSON `gorm:"column:value_json;type:jsonb"`
	ValueEncrypted *string        `gorm:"column:value_encrypted;type:text"`
	UpdatedAt      time.Time      `gorm:"column:updated_at;type:timestamptz;not null"`
	UpdatedBy      *uuid.UUID     `gorm:"column:updated_by;type:uuid"`
}

func (SystemSetting) TableName() string { return "system_settings" }
