// Package consent records and checks what a person agreed to (audit F-07).
//
// Every account agrees to the terms (with the privacy notice) and confirms it
// is 18 or older at sign-up. A client also gives explicit consent to the
// processing of health information (GDPR Art. 9(2)(a)) before any health
// content is stored: the intake note, messages, mood, goals, and reports. That
// consent can be withdrawn as easily as it was given; health-data writes then
// stop with consent_required until it is given again.
package consent

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
	"gorm.io/gorm"
)

// Version is the legal-text version recorded with every event. Change it when
// the privacy notice, terms, or consent wording changes.
const Version = "2026-12-draft-1"

// Kinds.
const (
	Terms      = "terms"
	Age18      = "age_18"
	HealthData = "health_data"
)

// SignUpRequired are the kinds every sign-up must carry.
var SignUpRequired = []string{Terms, Age18}

var (
	// ErrRequired is a missing required consent.
	ErrRequired = errors.New("consent_required")
	ErrInvalid  = errors.New("invalid")
	ErrStore    = errors.New("store")
)

// Store reads and writes consent events.
type Store struct {
	db  *gorm.DB
	log *slog.Logger
	now func() time.Time
}

// New binds the database. now nil means time.Now.
func New(db *gorm.DB, log *slog.Logger, now func() time.Time) *Store {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if now == nil {
		now = time.Now
	}
	return &Store{db: db, log: log, now: now}
}

func known(kind string) bool { return kind == Terms || kind == Age18 || kind == HealthData }

// Record appends one event per kind inside tx (or the store's database when tx
// is nil).
func (s *Store) Record(tx *gorm.DB, userID uuid.UUID, kinds []string, action string) error {
	if tx == nil {
		tx = s.db
	}
	now := s.now().UTC()
	for _, k := range kinds {
		if !known(k) {
			return ErrInvalid
		}
		if err := tx.Create(&model.ConsentEvent{
			ID: uuid.New(), UserID: userID, Kind: k, Action: action, Version: Version, CreatedAt: now,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

// Covers reports whether kinds contains every kind in required.
func Covers(kinds, required []string) bool {
	for _, r := range required {
		found := false
		for _, k := range kinds {
			found = found || k == r
		}
		if !found {
			return false
		}
	}
	return true
}

// State is the current state of one kind.
type State struct {
	Kind    string `json:"kind"`
	Granted bool   `json:"granted"`
	Version string `json:"version"`
	At      string `json:"at"`
}

// Current returns the latest event per kind for userID.
func (s *Store) Current(ctx context.Context, userID uuid.UUID) ([]State, error) {
	var rows []model.ConsentEvent
	err := s.db.WithContext(ctx).Raw(`
		SELECT DISTINCT ON (kind) * FROM consent_events
		WHERE user_id = ? ORDER BY kind, created_at DESC, id DESC`, userID).Scan(&rows).Error
	if err != nil {
		s.log.Error("consent", slog.String("code", "consent_read_failed"))
		return nil, ErrStore
	}
	out := make([]State, len(rows))
	for i, r := range rows {
		out[i] = State{Kind: r.Kind, Granted: r.Action == "granted", Version: r.Version, At: r.CreatedAt.UTC().Format(time.RFC3339)}
	}
	return out, nil
}

// History returns every event for userID, oldest first.
func (s *Store) History(ctx context.Context, userID uuid.UUID) ([]model.ConsentEvent, error) {
	var rows []model.ConsentEvent
	if err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at, id").Find(&rows).Error; err != nil {
		return nil, ErrStore
	}
	return rows, nil
}

// Has reports whether kind is currently granted.
func (s *Store) Has(ctx context.Context, userID uuid.UUID, kind string) (bool, error) {
	var action string
	err := s.db.WithContext(ctx).Model(&model.ConsentEvent{}).Select("action").
		Where("user_id = ? AND kind = ?", userID, kind).Order("created_at DESC, id DESC").Limit(1).Scan(&action).Error
	if err != nil {
		s.log.Error("consent", slog.String("code", "consent_read_failed"))
		return false, ErrStore
	}
	return action == "granted", nil
}

// RequireHealthData is gin middleware for client routes that store health
// content. It runs after the role gate.
func (s *Store) RequireHealthData() gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := authz.Current(c)
		if !ok {
			httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
			c.Abort()
			return
		}
		has, err := s.Has(c.Request.Context(), p.UserID, HealthData)
		if err != nil {
			httpserver.Internal(c, "consent_failed")
			c.Abort()
			return
		}
		if !has {
			httpserver.WriteError(c, http.StatusForbidden, "consent_required")
			c.Abort()
			return
		}
		c.Next()
	}
}
