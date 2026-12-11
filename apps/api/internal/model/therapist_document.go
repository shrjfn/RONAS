package model

import (
	"time"

	"github.com/google/uuid"
)

// TherapistDocument is one file a therapist gave for vetting: a licence, an
// identity document, a qualification, or proof of insurance (audit G-10). The
// bytes are application v1 ciphertext; nothing else about the file is secret.
type TherapistDocument struct {
	ID               uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	TherapistID      uuid.UUID  `gorm:"column:therapist_id;type:uuid;not null;index:therapist_documents_therapist_idx,priority:1"`
	Kind             string     `gorm:"column:kind;type:text;not null"`
	FileName         string     `gorm:"column:file_name;type:text;not null"`
	ContentType      string     `gorm:"column:content_type;type:text;not null"`
	SizeBytes        int32      `gorm:"column:size_bytes;type:integer;not null"`
	SHA256           string     `gorm:"column:sha256;type:text;not null"`
	DataEncrypted    string     `gorm:"column:data_encrypted;type:text;not null"`
	UploadedByUserID *uuid.UUID `gorm:"column:uploaded_by_user_id;type:uuid"`
	CreatedAt        time.Time  `gorm:"column:created_at;type:timestamptz;not null;index:therapist_documents_therapist_idx,priority:2"`
}

func (TherapistDocument) TableName() string { return "therapist_documents" }
