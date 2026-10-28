// Package audit records that someone other than the client read the client's
// records. A row is a reference: who, what, which client, when. It never holds content.
package audit

import (
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// Actions written by the care read paths.
const (
	ProgressView = "progress.view"
	MessagesRead = "messages.read"
)

// Record inserts one audit row. Pass the transaction the read runs in so the
// row and the read commit together.
func Record(tx *gorm.DB, actor uuid.UUID, action string, subjectClient uuid.UUID, now time.Time) error {
	subject := subjectClient
	return tx.Create(&model.AuditLog{
		ID: uuid.New(), ActorUserID: actor, Action: action, SubjectClientID: &subject, CreatedAt: now,
	}).Error
}
