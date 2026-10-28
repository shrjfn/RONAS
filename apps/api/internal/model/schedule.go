package model

import (
	"time"

	"github.com/google/uuid"
)

// Availability is a weekly window in the therapist's timezone.
// Weekday is 0 = Sunday through 6 = Saturday. Minutes are from local midnight.
type Availability struct {
	ID          uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	TherapistID uuid.UUID `gorm:"column:therapist_id;type:uuid;not null;index:availability_therapist_idx"`
	Weekday     int32     `gorm:"column:weekday;type:integer;not null"`
	StartMinute int32     `gorm:"column:start_minute;type:integer;not null"`
	EndMinute   int32     `gorm:"column:end_minute;type:integer;not null"`
}

func (Availability) TableName() string { return "availability" }

// TimeOff is a whole-day block. StartDate and EndDate are therapist-local
// calendar dates, not UTC days.
type TimeOff struct {
	ID          uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	TherapistID uuid.UUID `gorm:"column:therapist_id;type:uuid;not null;index:time_off_therapist_idx"`
	StartDate   time.Time `gorm:"column:start_date;type:date;not null"`
	EndDate     time.Time `gorm:"column:end_date;type:date;not null"`
	Note        *string   `gorm:"column:note;type:text"`
	CreatedAt   time.Time `gorm:"column:created_at;type:timestamptz;not null"`
}

func (TimeOff) TableName() string { return "time_off" }

// BusyBlock is a partial day. Date is a therapist-local calendar date, not a UTC day.
type BusyBlock struct {
	ID          uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	TherapistID uuid.UUID `gorm:"column:therapist_id;type:uuid;not null;index:busy_blocks_therapist_idx,priority:1"`
	Date        time.Time `gorm:"column:date;type:date;not null;index:busy_blocks_therapist_idx,priority:2"`
	StartMinute int32     `gorm:"column:start_minute;type:integer;not null"`
	EndMinute   int32     `gorm:"column:end_minute;type:integer;not null"`
	Reason      string    `gorm:"column:reason;type:text;not null;default:other"`
	Note        *string   `gorm:"column:note;type:text"`
	CreatedAt   time.Time `gorm:"column:created_at;type:timestamptz;not null"`
}

func (BusyBlock) TableName() string { return "busy_blocks" }
