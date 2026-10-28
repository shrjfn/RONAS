// Package payments is the money use cases: webhook fulfilment for Stripe and
// PayPal, plans and credits, payouts, gift codes, manual quotes, and the admin
// gateway settings. Gateways are reached only through internal/billing.
//
// Nothing here logs a gift code, a settings value, a provider body, or anything
// derived from a client's record. Failures log a stable code and nothing else.
package payments

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/bookings"
	"github.com/ronas/api/internal/calendar"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/video"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Errors the handler maps to the contract's codes.
var (
	ErrUnauthorized      = errors.New("unauthorized")
	ErrInvalid           = errors.New("invalid")
	ErrNoProfile         = errors.New("no_profile")
	ErrNoTherapist       = errors.New("no_therapist")
	ErrNoCredits         = errors.New("no_credits")
	ErrSlotTaken         = errors.New("slot_taken")
	ErrAlreadySubscribed = errors.New("already_subscribed")
	ErrNotConfigured     = errors.New("not_configured")
	ErrPaymentFailed     = errors.New("payment_failed")
	ErrNoCustomer        = errors.New("no_customer")
	ErrAlreadyCovered    = errors.New("already_covered")
	ErrNotFound          = errors.New("not_found")
	ErrStore             = errors.New("store")
)

// PreviewError is a gift preview refusal. Reason is the ledger's reason.
type PreviewError struct{ Reason string }

func (e *PreviewError) Error() string { return "gift_preview_" + e.Reason }

// Series reserves a weekly series. The booking service implements it.
type Series interface {
	FulfillRecurring(ctx context.Context, req bookings.FulfillRequest) (bookings.Fulfilment, error)
}

// Options wires the service.
type Options struct {
	DB       *gorm.DB
	Registry *billing.Registry
	Ledger   *billing.DBLedger
	// Settings resolves the manual-payment channels. Required.
	Settings *billing.Store
	Rooms    video.RoomProvider
	// Calendar pushes a booking to connected calendars once a payment confirms
	// it. Best-effort. Nil means none are pushed.
	Calendar calendar.Pusher
	Log      *slog.Logger
	// BaseURL is the public web origin for return links.
	BaseURL string
	// Now is the clock. Nil means the wall clock.
	Now func() time.Time
}

// Service holds the payment use cases.
type Service struct {
	db       *gorm.DB
	registry *billing.Registry
	ledger   *billing.DBLedger
	settings *billing.Store
	rooms    video.RoomProvider
	calendar calendar.Pusher
	log      *slog.Logger
	baseURL  string
	now      func() time.Time
	series   Series
}

// New builds the service. Call BindSeries before webhooks arrive.
func New(opts Options) (*Service, error) {
	if opts.DB == nil || opts.Registry == nil || opts.Ledger == nil || opts.Settings == nil {
		return nil, errors.New("payments needs a database, a registry, a ledger, and settings")
	}
	s := &Service{db: opts.DB, registry: opts.Registry, ledger: opts.Ledger, settings: opts.Settings, rooms: opts.Rooms, log: opts.Log, now: opts.Now}
	if s.rooms == nil {
		s.rooms = video.None{}
	}
	s.calendar = opts.Calendar
	if s.calendar == nil {
		s.calendar = calendar.None{}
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

// BindSeries sets the booking service that reserves weekly series. The two
// services reference each other, so it is bound after both exist.
func (s *Service) BindSeries(series Series) { s.series = series }

// store records a stable code and returns ErrStore. The cause is never logged:
// a database error can echo values.
func (s *Service) store(code string, err error) error {
	_ = err
	s.log.Error("payments", slog.String("code", code))
	return ErrStore
}

var forUpdate = clause.Locking{Strength: "UPDATE"}

func (s *Service) clientByUser(ctx context.Context, userID uuid.UUID) (model.ClientProfile, error) {
	var c model.ClientProfile
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return c, ErrNoProfile
	}
	if err != nil {
		return c, s.store("client_lookup", err)
	}
	return c, nil
}

func (s *Service) emailOf(ctx context.Context, userID uuid.UUID) (string, error) {
	var u model.User
	if err := s.db.WithContext(ctx).Select("email").Where("id = ?", userID).Take(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrUnauthorized
		}
		return "", s.store("email_lookup", err)
	}
	return u.Email, nil
}

func locale(l string) string {
	if l == "en" {
		return "en"
	}
	return "fa"
}

func (s *Service) url(loc, path string) string { return s.baseURL + "/" + locale(loc) + path }

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func clamp32(v int64) int32 {
	if v < 0 {
		return 0
	}
	if v > 1<<31-1 {
		return 1<<31 - 1
	}
	return int32(v)
}
