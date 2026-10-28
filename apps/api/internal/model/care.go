package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// MoodEntry is a check-in. NoteEncrypted is application v1 ciphertext.
type MoodEntry struct {
	ID            uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	ClientID      uuid.UUID `gorm:"column:client_id;type:uuid;not null;index:mood_entries_client_idx,priority:1"`
	Score         int32     `gorm:"column:score;type:integer;not null"`
	NoteEncrypted *string   `gorm:"column:note_encrypted;type:text"`
	CreatedAt     time.Time `gorm:"column:created_at;type:timestamptz;not null;index:mood_entries_client_idx,priority:2"`
}

func (MoodEntry) TableName() string { return "mood_entries" }

// Goal is a client goal. TitleEncrypted is application v1 ciphertext.
type Goal struct {
	ID             uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	ClientID       uuid.UUID  `gorm:"column:client_id;type:uuid;not null;index:goals_client_idx"`
	TitleEncrypted string     `gorm:"column:title_encrypted;type:text;not null"`
	Status         string     `gorm:"column:status;type:text;not null;default:active"`
	CompletedAt    *time.Time `gorm:"column:completed_at;type:timestamptz"`
	CreatedAt      time.Time  `gorm:"column:created_at;type:timestamptz;not null"`
}

func (Goal) TableName() string { return "goals" }

// AuditLog records who read a client record. It stores no clinical content.
type AuditLog struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	ActorUserID     uuid.UUID  `gorm:"column:actor_user_id;type:uuid;not null"`
	Action          string     `gorm:"column:action;type:text;not null"`
	SubjectClientID *uuid.UUID `gorm:"column:subject_client_id;type:uuid;index:audit_logs_subject_idx,priority:1"`
	// Detail is key names for settings.update. It never holds a value.
	Detail    *string   `gorm:"column:detail;type:text"`
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz;not null;index:audit_logs_subject_idx,priority:2"`
}

func (AuditLog) TableName() string { return "audit_logs" }

// MessageThread is the one care-team thread for a client.
type MessageThread struct {
	ID            uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	ClientID      uuid.UUID  `gorm:"column:client_id;type:uuid;not null;unique"`
	LastMessageAt *time.Time `gorm:"column:last_message_at;type:timestamptz"`
	CreatedAt     time.Time  `gorm:"column:created_at;type:timestamptz;not null"`
}

func (MessageThread) TableName() string { return "message_threads" }

// Message is one thread entry. BodyEncrypted is application v1 ciphertext.
type Message struct {
	ID            uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	ThreadID      uuid.UUID  `gorm:"column:thread_id;type:uuid;not null;index:messages_thread_idx,priority:1"`
	SenderRole    string     `gorm:"column:sender_role;type:text;not null"`
	SenderUserID  uuid.UUID  `gorm:"column:sender_user_id;type:uuid;not null"`
	BodyEncrypted string     `gorm:"column:body_encrypted;type:text;not null"`
	CrisisFlagged bool       `gorm:"column:crisis_flagged;type:boolean;not null;default:false"`
	ReadAt        *time.Time `gorm:"column:read_at;type:timestamptz"`
	CreatedAt     time.Time  `gorm:"column:created_at;type:timestamptz;not null;index:messages_thread_idx,priority:2"`
}

func (Message) TableName() string { return "messages" }

// ClientReport is a support report. Subject and body are application v1 ciphertext.
type ClientReport struct {
	ID               uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	ClientID         uuid.UUID  `gorm:"column:client_id;type:uuid;not null;index:client_reports_client_idx,priority:1"`
	Category         string     `gorm:"column:category;type:text;not null"`
	BookingID        *uuid.UUID `gorm:"column:booking_id;type:uuid"`
	SubjectEncrypted string     `gorm:"column:subject_encrypted;type:text;not null"`
	BodyEncrypted    string     `gorm:"column:body_encrypted;type:text;not null"`
	CrisisFlagged    bool       `gorm:"column:crisis_flagged;type:boolean;not null;default:false"`
	Status           string     `gorm:"column:status;type:text;not null;default:open"`
	CreatedAt        time.Time  `gorm:"column:created_at;type:timestamptz;not null;index:client_reports_client_idx,priority:2"`
	UpdatedAt        time.Time  `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (ClientReport) TableName() string { return "client_reports" }

// TherapyGroup is a facilitated group. Curriculum is jsonb, not a secret.
type TherapyGroup struct {
	ID            uuid.UUID      `gorm:"column:id;type:uuid;primaryKey"`
	FacilitatorID uuid.UUID      `gorm:"column:facilitator_id;type:uuid;not null;index:therapy_groups_facilitator_idx"`
	Track         string         `gorm:"column:track;type:text;not null"`
	Title         string         `gorm:"column:title;type:text;not null"`
	TitleFa       *string        `gorm:"column:title_fa;type:text"`
	Description   *string        `gorm:"column:description;type:text"`
	DescriptionFa *string        `gorm:"column:description_fa;type:text"`
	Capacity      int32          `gorm:"column:capacity;type:integer;not null;default:8"`
	PriceCents    int32          `gorm:"column:price_cents;type:integer;not null;default:0"`
	Currency      string         `gorm:"column:currency;type:text;not null;default:USD"`
	Curriculum    datatypes.JSON `gorm:"column:curriculum;type:jsonb;not null;default:'[]'::jsonb"`
	IsOpen        bool           `gorm:"column:is_open;type:boolean;not null"`
	CreatedAt     time.Time      `gorm:"column:created_at;type:timestamptz;not null"`
}

func (TherapyGroup) TableName() string { return "therapy_groups" }

// GroupMembership is one client seat in a group.
type GroupMembership struct {
	ID                      uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	GroupID                 uuid.UUID `gorm:"column:group_id;type:uuid;not null;uniqueIndex:group_memberships_uq,priority:1;index:group_memberships_group_status_idx,priority:1"`
	ClientID                uuid.UUID `gorm:"column:client_id;type:uuid;not null;uniqueIndex:group_memberships_uq,priority:2;index:group_memberships_client_idx"`
	Status                  string    `gorm:"column:status;type:text;not null;default:active;index:group_memberships_group_status_idx,priority:2"`
	StripeCheckoutSessionID *string   `gorm:"column:stripe_checkout_session_id;type:text"`
	PayPalOrderID           *string   `gorm:"column:paypal_order_id;type:text"`
	// PaymentProvider is stripe, paypal, manual, or none. See migration 00004.
	PaymentProvider string    `gorm:"column:payment_provider;type:text;not null;default:none"`
	JoinedAt        time.Time `gorm:"column:joined_at;type:timestamptz;not null"`
}

func (GroupMembership) TableName() string { return "group_memberships" }

// GroupSession is one scheduled group meeting.
type GroupSession struct {
	ID           uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	GroupID      uuid.UUID `gorm:"column:group_id;type:uuid;not null;index:group_sessions_group_idx,priority:1"`
	StartsAt     time.Time `gorm:"column:starts_at;type:timestamptz;not null;index:group_sessions_group_idx,priority:2"`
	DurationMin  int32     `gorm:"column:duration_min;type:integer;not null;default:60"`
	VideoRoomURL *string   `gorm:"column:video_room_url;type:text"`
	Status       string    `gorm:"column:status;type:text;not null;default:scheduled"`
	CreatedAt    time.Time `gorm:"column:created_at;type:timestamptz;not null"`
}

func (GroupSession) TableName() string { return "group_sessions" }
