package care

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/audit"
	"github.com/ronas/api/internal/domain/messaging"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/notify"
	"github.com/ronas/api/internal/platform/validate"
	"github.com/ronas/api/internal/safety"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MessageView is one decrypted thread entry.
type MessageView struct {
	ID            string `json:"id"`
	SenderRole    string `json:"senderRole"`
	Body          string `json:"body"`
	CrisisFlagged bool   `json:"crisisFlagged"`
	CreatedAt     string `json:"createdAt"`
}

// ThreadSummary is one care-team inbox row. It has no message text.
type ThreadSummary struct {
	ID            string  `json:"id"`
	LastMessageAt *string `json:"lastMessageAt"`
	ClientName    string  `json:"clientName"`
}

// ThreadView is the care team's read of one thread.
type ThreadView struct {
	ID            string  `json:"id"`
	ClientID      string  `json:"clientId"`
	LastMessageAt *string `json:"lastMessageAt"`
	CreatedAt     string  `json:"createdAt"`
}

// AdminThread is what the care team gets when it opens a thread.
type AdminThread struct {
	Thread     ThreadView
	ClientName string
	Messages   []MessageView
}

// threadFor returns the client's one thread, creating it on first use. The
// unique client_id makes a concurrent first use safe.
func (s *Service) threadFor(tx *gorm.DB, clientID uuid.UUID) (model.MessageThread, error) {
	fresh := model.MessageThread{ID: uuid.New(), ClientID: clientID, CreatedAt: s.now()}
	if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "client_id"}}, DoNothing: true}).Create(&fresh).Error; err != nil {
		return fresh, err
	}
	var thread model.MessageThread
	err := tx.Where("client_id = ?", clientID).Take(&thread).Error
	return thread, err
}

func (s *Service) messageViews(threadID uuid.UUID, tx *gorm.DB) ([]MessageView, error) {
	var rows []model.Message
	if err := tx.Where("thread_id = ?", threadID).Order("created_at ASC, id ASC").Limit(messageLimit).Find(&rows).Error; err != nil {
		return nil, s.store("messages_list", err)
	}
	out := make([]MessageView, len(rows))
	for i, r := range rows {
		body, err := s.open(r.BodyEncrypted)
		if err != nil {
			return nil, err
		}
		out[i] = MessageView{ID: r.ID.String(), SenderRole: r.SenderRole, Body: body, CrisisFlagged: r.CrisisFlagged, CreatedAt: rfc3339(r.CreatedAt)}
	}
	return out, nil
}

// Thread is the signed-in client's own thread and messages, oldest first. The
// first read creates the thread. It is keyed by the caller's profile, so one
// client never reads another's.
func (s *Service) Thread(ctx context.Context, userID uuid.UUID) (uuid.UUID, []MessageView, error) {
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	thread, err := s.threadFor(s.db.WithContext(ctx), client.ID)
	if err != nil {
		return uuid.Nil, nil, s.store("thread_create", err)
	}
	msgs, err := s.messageViews(thread.ID, s.db.WithContext(ctx))
	return thread.ID, msgs, err
}

// SendClientMessage stores a client message encrypted. Crisis language is
// screened first and fails open; the flag is stored and returned, and it never
// blocks the write.
func (s *Service) SendClientMessage(ctx context.Context, userID uuid.UUID, body string) (bool, error) {
	body = validate.Trim(body)
	if !inRunes(body, 1, MaxMessageRunes) {
		return false, ErrInvalid
	}
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return false, err
	}
	crisis := messaging.DetectCrisisLanguage(ctx, body, s.opts.AnthropicKey, s.opts.ClassifierModel, s.opts.Classifier)
	sealed, err := s.seal(body)
	if err != nil {
		return false, err
	}
	now := s.now()
	messageID := uuid.New()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		thread, err := s.threadFor(tx, client.ID)
		if err != nil {
			return err
		}
		if err := tx.Create(&model.Message{
			ID: messageID, ThreadID: thread.ID, SenderRole: "client", SenderUserID: userID,
			BodyEncrypted: sealed, CrisisFlagged: crisis, CreatedAt: now,
		}).Error; err != nil {
			return err
		}
		return tx.Model(&model.MessageThread{}).Where("id = ?", thread.ID).Update("last_message_at", now).Error
	})
	if err != nil {
		return false, s.store("message_insert", err)
	}
	if crisis && s.opts.Safety != nil {
		s.opts.Safety.Raise(ctx, safety.SourceMessage, messageID, client.ID)
	}
	return crisis, nil
}

// Threads is the care-team inbox, newest activity first. A thread with no
// message yet sorts last.
func (s *Service) Threads(ctx context.Context) ([]ThreadSummary, error) {
	var rows []struct {
		ID            uuid.UUID
		LastMessageAt *time.Time
		Name          string
	}
	err := s.db.WithContext(ctx).Table("message_threads AS t").
		Select("t.id AS id, t.last_message_at AS last_message_at, u.name AS name").
		Joins("JOIN client_profiles c ON c.id = t.client_id").
		Joins(`JOIN "user" u ON u.id = c.user_id`).
		Order("t.last_message_at DESC NULLS LAST, t.created_at DESC").
		Scan(&rows).Error
	if err != nil {
		return nil, s.store("threads_list", err)
	}
	out := make([]ThreadSummary, len(rows))
	for i, r := range rows {
		out[i] = ThreadSummary{ID: r.ID.String(), ClientName: r.Name, LastMessageAt: timePtr(r.LastMessageAt)}
	}
	return out, nil
}

func timePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := rfc3339(*t)
	return &v
}

// ReadThread is the care team's read of a client thread. The audit row, the
// read marks, and the read share one transaction: a thread is never returned
// without its audit row, and a failed read leaves no row behind.
func (s *Service) ReadThread(ctx context.Context, actor uuid.UUID, threadID string) (AdminThread, error) {
	id, err := uuid.Parse(threadID)
	if err != nil {
		return AdminThread{}, ErrNotFound
	}
	var out AdminThread
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var thread model.MessageThread
		if err := tx.Where("id = ?", id).Take(&thread).Error; err != nil {
			return err
		}
		var name string
		if err := tx.Raw(`SELECT u.name FROM client_profiles c JOIN "user" u ON u.id = c.user_id WHERE c.id = ?`, thread.ClientID).
			Scan(&name).Error; err != nil {
			return err
		}
		now := s.now()
		if err := audit.Record(tx, actor, audit.MessagesRead, thread.ClientID, now); err != nil {
			return err
		}
		if err := tx.Model(&model.Message{}).
			Where("thread_id = ? AND sender_role = ? AND read_at IS NULL", thread.ID, "client").
			Update("read_at", now).Error; err != nil {
			return err
		}
		msgs, err := s.messageViews(thread.ID, tx)
		if err != nil {
			return err
		}
		out = AdminThread{
			Thread: ThreadView{
				ID: thread.ID.String(), ClientID: thread.ClientID.String(),
				LastMessageAt: timePtr(thread.LastMessageAt), CreatedAt: rfc3339(thread.CreatedAt),
			},
			ClientName: name, Messages: msgs,
		}
		return nil
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return AdminThread{}, ErrNotFound
	case errors.Is(err, ErrStore):
		return AdminThread{}, ErrStore
	case err != nil:
		return AdminThread{}, s.store("thread_read", err)
	}
	return out, nil
}

// Reply stores a care-team reply encrypted and tells the client one is waiting.
// The notice is sent in the background with a link only: the request does not
// wait on a provider, and no part of the reply is in the payload.
func (s *Service) Reply(ctx context.Context, actor uuid.UUID, threadID, body string) error {
	body = validate.Trim(body)
	id, idErr := uuid.Parse(threadID)
	if idErr != nil || !inRunes(body, 1, MaxMessageRunes) {
		return ErrInvalid
	}
	var thread model.MessageThread
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&thread).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalid
		}
		return s.store("thread_lookup", err)
	}
	sealed, err := s.seal(body)
	if err != nil {
		return err
	}
	now := s.now()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&model.Message{
			ID: uuid.New(), ThreadID: thread.ID, SenderRole: "care_team", SenderUserID: actor,
			BodyEncrypted: sealed, CreatedAt: now,
		}).Error; err != nil {
			return err
		}
		return tx.Model(&model.MessageThread{}).Where("id = ?", thread.ID).Update("last_message_at", now).Error
	})
	if err != nil {
		return s.store("reply_insert", err)
	}
	s.send(ctx, func(ctx context.Context) error { return s.notifyReply(ctx, thread.ClientID) })
	return nil
}

// notifyReply looks up where to reach the client and hands the notifier a
// payload of addresses and a link. The reply text is not read here.
func (s *Service) notifyReply(ctx context.Context, clientID uuid.UUID) error {
	var row struct {
		Email  string
		Phone  *string
		Locale string
	}
	err := s.db.WithContext(ctx).Raw(`SELECT u.email AS email, u.phone AS phone, c.preferred_locale AS locale
		FROM client_profiles c JOIN "user" u ON u.id = c.user_id WHERE c.id = ?`, clientID).Scan(&row).Error
	if err != nil || row.Email == "" {
		return err
	}
	locale := "fa"
	if row.Locale == "en" {
		locale = "en"
	}
	n := notify.ClientReply{
		Email: row.Email, Locale: locale,
		MessagesURL: fmt.Sprintf("%s/%s/messages", s.baseURL, url.PathEscape(locale)),
	}
	if row.Phone != nil {
		n.Phone = *row.Phone
	}
	return s.notifier.NotifyClientReply(ctx, n)
}
