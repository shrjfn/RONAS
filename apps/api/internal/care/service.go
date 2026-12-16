// Package care is care delivery: session tokens, the client's care-team thread,
// progress (mood and goals), shared progress for a therapist, and reports.
//
// Everything a client writes here is encrypted at rest with the platform
// cipher. The two reads by someone other than the client write an audit row in
// the same transaction as the read. Nothing a client wrote is logged, and no
// notice leaves this package with any of it in the payload.
package care

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/domain/messaging"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/notify"
	"github.com/ronas/api/internal/platform/crypto"
	"github.com/ronas/api/internal/safety"
	"github.com/ronas/api/internal/video"
	"gorm.io/gorm"
)

var (
	// ErrUnauthorized means the caller may not act. Progress writes also use it
	// for a client with no profile, like the source's requireClient.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrInvalid is a body or id that fails validation.
	ErrInvalid = errors.New("invalid")
	// ErrNoProfile means the profile row the call needs does not exist.
	ErrNoProfile = errors.New("no_profile")
	// ErrNotFound is a row the caller may not see, or that does not exist.
	ErrNotFound = errors.New("not_found")
	// ErrOutsideWindow means the room is not open: before 15 minutes ahead of
	// the start, or after 15 minutes past the end.
	ErrOutsideWindow = errors.New("outside_window")
	// ErrPaymentRequired means the session is confirmed but its money has not
	// arrived (a bank transfer) or went back (a refund or chargeback).
	ErrPaymentRequired = errors.New("payment_required")
	// ErrTooMany means the daily report cap is reached.
	ErrTooMany = errors.New("too_many")
	// ErrStore is a database or cipher failure. It carries no cause.
	ErrStore = errors.New("care store")
)

// Limits shared by the care writes. Lengths are counted in runes.
const (
	MaxMessageRunes = 4000
	MaxNoteRunes    = 1000
	MaxGoalRunes    = 200
	MinSubjectRunes = 3
	MaxSubjectRunes = 120
	MinReportRunes  = 10

	// MaxReportsPerDay is the cap over the trailing 24 hours.
	MaxReportsPerDay = 5

	messageLimit = 200
	moodLimit    = 100
	moodDays     = 30

	notifyTimeout = 15 * time.Second
)

// ReportCategories are the values a report may name.
var ReportCategories = []string{"technical", "billing", "session", "therapist", "privacy", "other"}

// Options wires the collaborators. Cipher is required.
type Options struct {
	Cipher *crypto.Cipher
	// Rooms mints session tokens. Nil means video is not configured.
	Rooms video.RoomProvider
	// Notifier sends content-free notices. Nil means none are sent.
	Notifier notify.Notifier
	// BaseURL is the public web origin for links in notices.
	BaseURL string
	// AnthropicKey, ClassifierModel, and Classifier screen client free text for
	// crisis language. With a key and a nil Classifier the screen fails open.
	AnthropicKey    string
	ClassifierModel string
	Classifier      messaging.Classifier
	Log             *slog.Logger
	// Now is the clock. Nil means the wall clock.
	Now func() time.Time
	// Safety opens the follow-up a crisis flag needs. Nil opens none.
	Safety safety.Raiser
}

// Service holds the use cases.
type Service struct {
	db       *gorm.DB
	cipher   *crypto.Cipher
	rooms    video.RoomProvider
	notifier notify.Notifier
	baseURL  string
	opts     Options
	log      *slog.Logger
	now      func() time.Time
	pending  sync.WaitGroup
}

// NewService binds the database and collaborators.
func NewService(gdb *gorm.DB, opts Options) (*Service, error) {
	if gdb == nil {
		return nil, errors.New("care database is required")
	}
	if opts.Cipher == nil {
		return nil, errors.New("care cipher is required")
	}
	s := &Service{db: gdb, cipher: opts.Cipher, rooms: opts.Rooms, notifier: opts.Notifier, opts: opts, log: opts.Log, now: opts.Now}
	if s.rooms == nil {
		s.rooms = video.None{}
	}
	if s.notifier == nil {
		s.notifier = notify.Noop{}
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if s.now == nil {
		s.now = func() time.Time { return time.Now().UTC() }
	}
	s.baseURL = strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if s.baseURL == "" {
		s.baseURL = "http://localhost:3000"
	}
	return s, nil
}

// Flush waits for notices already handed to the notifier. Shutdown and tests
// call it; a request never does.
func (s *Service) Flush() { s.pending.Wait() }

// store logs a stable code only. A cause can echo values, so it is dropped.
func (s *Service) store(code string, err error) error {
	_ = err
	s.log.Error("care", slog.String("code", code))
	return ErrStore
}

// send runs a notice off the request path. The request never waits on the
// provider, and a failure or a panic in it changes nothing the client sees.
func (s *Service) send(parent context.Context, fn func(ctx context.Context) error) {
	s.pending.Add(1)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), notifyTimeout)
	go func() {
		defer s.pending.Done()
		defer cancel()
		defer func() {
			if recover() != nil {
				s.log.Warn("care", slog.String("code", "notify_panic"))
			}
		}()
		if err := fn(ctx); err != nil {
			s.log.Warn("care", slog.String("code", "notify_failed"))
		}
	}()
}

func (s *Service) clientByUser(ctx context.Context, userID uuid.UUID) (model.ClientProfile, error) {
	var profile model.ClientProfile
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return profile, ErrNoProfile
	}
	if err != nil {
		return profile, s.store("client_lookup", err)
	}
	return profile, nil
}

func (s *Service) therapistByUser(ctx context.Context, userID uuid.UUID) (model.TherapistProfile, error) {
	var profile model.TherapistProfile
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return profile, ErrNoProfile
	}
	if err != nil {
		return profile, s.store("therapist_lookup", err)
	}
	return profile, nil
}

// inRunes reports whether s has between min and max runes.
func inRunes(s string, min, max int) bool {
	n := utf8.RuneCountInString(s)
	return n >= min && n <= max
}

func rfc3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func (s *Service) seal(plain string) (string, error) {
	out, err := s.cipher.Encrypt(plain)
	if err != nil {
		return "", s.store("encrypt", err)
	}
	return out, nil
}

func (s *Service) open(stored string) (string, error) {
	out, err := s.cipher.Decrypt(stored)
	if err != nil {
		return "", s.store("decrypt", err)
	}
	return out, nil
}

// lock takes a transaction-scoped advisory lock keyed by kind and id.
func lock(tx *gorm.DB, kind string, id uuid.UUID) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", kind+":"+id.String()).Error
}
