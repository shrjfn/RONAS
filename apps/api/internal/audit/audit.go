// Package audit records who did what to which record: a read of a client's
// records by someone else, a read of a therapist's vetting document, and every
// admin change (audit G-17). A row is a reference: who, what, which record,
// when. It never holds content or a submitted value.
package audit

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
	// Override is the super admin skipping a workflow rule. Detail holds what
	// changed (field names and enum codes) and the reason the super admin gave.
	Override = "admin.override"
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

// AdminDetail inserts a staff action with a detail line. Detail never holds
// personal or clinical content: field names, enum codes, and, for an
// override, the staff member's stated reason.
func AdminDetail(tx *gorm.DB, actor uuid.UUID, action string, subject uuid.UUID, detail string, now time.Time) error {
	id := subject
	return tx.Create(&model.AdminAction{
		ID: uuid.New(), ActorUserID: actor, Action: action, SubjectID: &id, Detail: &detail, CreatedAt: now,
	}).Error
}

// Override reasons are a short staff note: long enough to mean something, short
// enough that nobody pastes a client's story into the audit log.
const (
	OverrideReasonMin = 10
	OverrideReasonMax = 300
)

// OverrideReason trims a reason, folds line breaks and other control
// characters into single spaces, and reports whether its length is allowed.
func OverrideReason(raw string) (string, bool) {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, raw)
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	n := utf8.RuneCountInString(cleaned)
	return cleaned, n >= OverrideReasonMin && n <= OverrideReasonMax
}
