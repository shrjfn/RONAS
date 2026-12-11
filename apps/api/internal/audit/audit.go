// Package audit records who did what to which record: a read of a client's
// records by someone else, a read of a therapist's vetting document, and every
// admin change (audit G-17). A row is a reference: who, what, which record,
// when. It never holds content or a submitted value.
package audit

import (
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// Actions written by the care read paths, and by staff.
const (
	ProgressView = "progress.view"
	MessagesRead = "messages.read"
	// DocumentRead is a reviewer opening a therapist's vetting document.
	DocumentRead = "admin.document_read"
	// Mutation is any successful admin change; Detail holds the route pattern.
	Mutation = "admin.mutation"
)

// Record inserts one audit row. Pass the transaction the read runs in so the
// row and the read commit together.
func Record(tx *gorm.DB, actor uuid.UUID, action string, subjectClient uuid.UUID, now time.Time) error {
	subject := subjectClient
	return tx.Create(&model.AuditLog{
		ID: uuid.New(), ActorUserID: actor, Action: action, SubjectClientID: &subject, CreatedAt: now,
	}).Error
}

// Admin inserts a staff action on a record that is not a client profile.
func Admin(tx *gorm.DB, actor uuid.UUID, action string, subject uuid.UUID, now time.Time) error {
	id := subject
	return tx.Create(&model.AdminAction{
		ID: uuid.New(), ActorUserID: actor, Action: action, SubjectID: &id, CreatedAt: now,
	}).Error
}
