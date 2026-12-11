// Package safety is the follow-up a crisis flag opens (audit F-02, J-04).
// The crisis screen still fails open and never blocks a write; Raise runs after
// the flagged record is stored, and its own failures are logged, never
// returned. Staff get a content-free alert and work the task in the admin
// safety queue, where closing it needs a fixed outcome code.
package safety

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/notify"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ResponseWindow is how long staff have to act on a flag. It is a placeholder
// until the clinical lead sets the published response time.
const ResponseWindow = 4 * time.Hour

// Sources and outcomes, matching the CHECK constraints of migration 00009.
const (
	SourceIntake  = "intake"
	SourceMessage = "message"
	SourceReport  = "report"
)

// Outcomes lists the codes a follow-up may close with.
var Outcomes = []string{"contacted_safe", "referred_emergency", "no_risk_found", "unreachable", "duplicate"}

var (
	ErrNotFound = errors.New("not_found")
	ErrInvalid  = errors.New("invalid")
	ErrClosed   = errors.New("closed")
	ErrStore    = errors.New("store")
)

// Raiser is what the flagging services hold. Nil means no follow-ups.
type Raiser interface {
	Raise(ctx context.Context, source string, sourceID, clientID uuid.UUID)
}

// Alerter sends the staff alert. notify.Sender implements it.
type Alerter interface {
	NotifySafetyFlag(ctx context.Context, n notify.SafetyFlag) error
}

// Service opens, lists, claims, and closes follow-ups.
type Service struct {
	db      *gorm.DB
	alerter Alerter
	baseURL string
	log     *slog.Logger
	now     func() time.Time
	pending sync.WaitGroup
}

// New binds the database. alerter may be nil (no alert is sent). baseURL is
// the public web origin for the queue link.
func New(db *gorm.DB, alerter Alerter, baseURL string, log *slog.Logger, now func() time.Time) *Service {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if now == nil {
		now = time.Now
	}
	return &Service{db: db, alerter: alerter, baseURL: strings.TrimRight(baseURL, "/"), log: log, now: now}
}

// Wait blocks until every alert started so far has finished. Tests use it.
func (s *Service) Wait() { s.pending.Wait() }

// Reference is the short, content-free label staff see in the alert.
func Reference(id uuid.UUID) string {
	return "SF-" + strings.ToUpper(strings.ReplaceAll(id.String(), "-", "")[:8])
}

// Raise opens a follow-up for a flagged record and alerts staff. A second
// flag on the same record while its follow-up is open adds nothing.
func (s *Service) Raise(ctx context.Context, source string, sourceID, clientID uuid.UUID) {
	if s == nil {
		return
	}
	now := s.now().UTC()
	row := model.SafetyFollowUp{
		ID: uuid.New(), Source: source, SourceID: sourceID, ClientID: clientID,
		Status: "open", DueAt: now.Add(ResponseWindow), CreatedAt: now, UpdatedAt: now,
	}
	res := s.db.WithContext(context.WithoutCancel(ctx)).Clauses(clause.OnConflict{
		Columns:     []clause.Column{{Name: "source"}, {Name: "source_id"}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "status = 'open'"}}},
		DoNothing:   true,
	}).Create(&row)
	if res.Error != nil {
		s.log.Error("safety", slog.String("code", "follow_up_insert_failed"))
		return
	}
	if res.RowsAffected == 0 || s.alerter == nil {
		return
	}
	flag := notify.SafetyFlag{Reference: Reference(row.ID), Source: source, DueAt: row.DueAt, QueueURL: s.baseURL + "/en/admin/safety"}
	s.pending.Add(1)
	go func() {
		defer s.pending.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.alerter.NotifySafetyFlag(ctx, flag); err != nil {
			s.log.Warn("safety", slog.String("code", "alert_failed"))
		}
	}()
}

// View is one follow-up in the admin queue. It names the client so staff can
// reach them; it never carries the flagged text.
type View struct {
	ID          string  `json:"id"`
	Reference   string  `json:"reference"`
	Source      string  `json:"source"`
	Status      string  `json:"status"`
	ClientName  string  `json:"clientName"`
	ClientEmail string  `json:"clientEmail"`
	OwnerName   *string `json:"ownerName"`
	Outcome     *string `json:"outcome"`
	DueAt       string  `json:"dueAt"`
	Overdue     bool    `json:"overdue"`
	CreatedAt   string  `json:"createdAt"`
	ClosedAt    *string `json:"closedAt"`
}

// List returns open follow-ups (oldest due first) or the 100 most recently
// closed.
func (s *Service) List(ctx context.Context, status string) ([]View, error) {
	if status != "open" && status != "closed" {
		return nil, ErrInvalid
	}
	var rows []struct {
		model.SafetyFollowUp
		ClientName  string
		ClientEmail string
		OwnerName   *string
	}
	q := s.db.WithContext(ctx).Table("safety_follow_ups AS f").
		Select("f.*, cu.name AS client_name, cu.email AS client_email, ou.name AS owner_name").
		Joins("JOIN client_profiles cp ON cp.id = f.client_id").
		Joins(`JOIN "user" cu ON cu.id = cp.user_id`).
		Joins(`LEFT JOIN "user" ou ON ou.id = f.owner_user_id`).
		Where("f.status = ?", status)
	if status == "open" {
		q = q.Order("f.due_at, f.id")
	} else {
		q = q.Order("f.closed_at DESC, f.id").Limit(100)
	}
	if err := q.Scan(&rows).Error; err != nil {
		s.log.Error("safety", slog.String("code", "list_failed"))
		return nil, ErrStore
	}
	now := s.now()
	out := make([]View, len(rows))
	for i, r := range rows {
		v := View{
			ID: r.ID.String(), Reference: Reference(r.ID), Source: r.Source, Status: r.Status,
			ClientName: r.ClientName, ClientEmail: r.ClientEmail, OwnerName: r.OwnerName, Outcome: r.Outcome,
			DueAt: r.DueAt.UTC().Format(time.RFC3339), Overdue: r.Status == "open" && r.DueAt.Before(now),
			CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
		}
		if r.ClosedAt != nil {
			c := r.ClosedAt.UTC().Format(time.RFC3339)
			v.ClosedAt = &c
		}
		out[i] = v
	}
	return out, nil
}

// OpenCount is the number of open follow-ups, for the admin overview.
func (s *Service) OpenCount(ctx context.Context) (int64, error) {
	var n int64
	if err := s.db.WithContext(ctx).Model(&model.SafetyFollowUp{}).Where("status = 'open'").Count(&n).Error; err != nil {
		return 0, ErrStore
	}
	return n, nil
}

// Claim makes userID the owner of an open follow-up.
func (s *Service) Claim(ctx context.Context, id, userID uuid.UUID) error {
	return s.update(ctx, id, map[string]any{"owner_user_id": userID, "updated_at": s.now().UTC()})
}

// Close records the outcome. Only a code from Outcomes is accepted.
func (s *Service) Close(ctx context.Context, id, userID uuid.UUID, outcome string) error {
	valid := false
	for _, o := range Outcomes {
		valid = valid || o == outcome
	}
	if !valid {
		return ErrInvalid
	}
	now := s.now().UTC()
	return s.update(ctx, id, map[string]any{
		"status": "closed", "outcome": outcome, "closed_by_user_id": userID, "closed_at": now, "updated_at": now,
	})
}

func (s *Service) update(ctx context.Context, id uuid.UUID, fields map[string]any) error {
	res := s.db.WithContext(ctx).Model(&model.SafetyFollowUp{}).Where("id = ? AND status = 'open'", id).Updates(fields)
	if res.Error != nil {
		s.log.Error("safety", slog.String("code", "update_failed"))
		return ErrStore
	}
	if res.RowsAffected == 1 {
		return nil
	}
	var n int64
	if err := s.db.WithContext(ctx).Model(&model.SafetyFollowUp{}).Where("id = ?", id).Count(&n).Error; err != nil {
		return ErrStore
	}
	if n == 0 {
		return ErrNotFound
	}
	return ErrClosed
}
