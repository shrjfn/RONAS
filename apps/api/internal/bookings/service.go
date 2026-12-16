// Package bookings is scheduling and booking: weekly availability, time off,
// busy blocks, open slots, recurring previews, booking, intro booking,
// reschedule, cancel, and the booking and earnings reads.
//
// The slot and cancellation math lives in internal/domain/booking and the fee
// and price math in internal/domain/payments. This package loads rows, calls
// those functions, and writes. Money is moved only through billing.Gateway,
// billing.GiftLedger, and video.RoomProvider; it names no payment provider.
package bookings

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/calendar"
	"github.com/ronas/api/internal/domain/vetting"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/video"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrUnauthorized means the caller is not allowed to act on this row.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrInvalid is a body or id that fails validation.
	ErrInvalid = errors.New("invalid")
	// ErrNoProfile means the profile row the call needs does not exist.
	ErrNoProfile = errors.New("no_profile")
	// ErrNotFound is a row the caller may not see, or that does not exist.
	ErrNotFound = errors.New("not_found")
	// ErrSlotTaken means the chosen instant is not an open slot.
	ErrSlotTaken = errors.New("slot_taken")
	// ErrIntroUsed means the client already holds a live intro session.
	ErrIntroUsed = errors.New("intro_used")
	// ErrTooLate means the booking can no longer be moved or cancelled.
	ErrTooLate = errors.New("too_late")
	// ErrTooMany means a cap on time off or busy blocks is reached.
	ErrTooMany = errors.New("too_many")
	// ErrOverlap means a busy block overlaps another on the same date.
	ErrOverlap = errors.New("overlap")
	// ErrPast means a busy block date is before today in the therapist's zone.
	ErrPast = errors.New("past")
	// ErrTooFar means a busy block date is more than 365 days ahead.
	ErrTooFar = errors.New("too_far")
	// ErrPaymentFailed means the checkout could not be started.
	ErrPaymentFailed = errors.New("payment_failed")
	// ErrRefundFailed means a refund or transfer reversal was refused.
	ErrRefundFailed = errors.New("refund_failed")
	// ErrStore is a database or settings failure. It carries no cause.
	ErrStore = errors.New("bookings store")
	// ErrUnpaidLimit means the client already holds MaxUnpaidTransfers
	// sessions waiting for a bank transfer.
	ErrUnpaidLimit = errors.New("unpaid_limit")
	// ErrTransferTooSoon means a bank transfer cannot arrive before the
	// session's pay-by time: it starts sooner than TransferLeadTime.
	ErrTransferTooSoon = errors.New("transfer_too_soon")
)

// GiftRejectedError is a gift code the ledger refused. Reason is one of
// unavailable, not_found, void, expired, spent, currency, recipient, too_small.
type GiftRejectedError struct{ Reason string }

func (e *GiftRejectedError) Error() string { return "gift_rejected" }

const (
	// CheckoutHoldTTL is how long an unpaid checkout holds its slot.
	CheckoutHoldTTL = 30 * time.Minute

	// activeStatuses hold a slot and count on a list.
	statusPending   = "pending"
	statusConfirmed = "confirmed"
)

// Options wires the collaborators. Registry, Ledger, and Rooms are required;
// tests pass fakes and main passes the dev gateway, no ledger, and no rooms
// until phases 7 and 8 bind the real ones.
type Options struct {
	Registry *billing.Registry
	Ledger   billing.GiftLedger
	Rooms    video.RoomProvider
	// Payouts pays a therapist for a session a prepaid or gifted credit
	// covered. Nil means nothing is paid out here.
	Payouts billing.PayoutService
	// Calendar pushes confirmed bookings to connected calendars. It is
	// best-effort and never fails a booking. Nil means none are pushed.
	Calendar calendar.Pusher
	// BaseURL is the public web origin for checkout return links.
	BaseURL string
	Log     *slog.Logger
	// Now is the clock. Nil means the wall clock.
	Now func() time.Time
}

// Service holds the use cases. It never logs notes, names, or codes.
type Service struct {
	db       *gorm.DB
	registry *billing.Registry
	ledger   billing.GiftLedger
	rooms    video.RoomProvider
	payouts  billing.PayoutService
	calendar calendar.Pusher
	baseURL  string
	log      *slog.Logger
	now      func() time.Time
}

// NewService binds the database and collaborators.
func NewService(gdb *gorm.DB, opts Options) (*Service, error) {
	if gdb == nil {
		return nil, errors.New("bookings database is required")
	}
	if opts.Registry == nil {
		return nil, errors.New("bookings gateway registry is required")
	}
	if opts.Ledger == nil {
		opts.Ledger = billing.NoGiftLedger{}
	}
	if opts.Rooms == nil {
		opts.Rooms = video.None{}
	}
	if opts.Payouts == nil {
		opts.Payouts = noPayouts{}
	}
	if opts.Calendar == nil {
		opts.Calendar = calendar.None{}
	}
	log := opts.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	now := opts.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	base := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if base == "" {
		base = "http://localhost:3000"
	}
	return &Service{
		db: gdb, registry: opts.Registry, ledger: opts.Ledger, rooms: opts.Rooms, payouts: opts.Payouts, calendar: opts.Calendar,
		baseURL: base, log: log, now: now,
	}, nil
}

// forNoKeyUpdate locks a row against other writers without blocking foreign-key checks.
var forNoKeyUpdate = clause.Locking{Strength: "NO KEY UPDATE"}

func (s *Service) store(code string, err error) error {
	_ = err // the cause can echo values; only the stable code is logged
	s.log.Error("bookings", slog.String("code", code))
	return ErrStore
}

// lock takes a transaction-scoped advisory lock. Callers always take the
// client lock before the therapist lock, so two requests never wait on each other.
func lock(tx *gorm.DB, kind string, id uuid.UUID) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", kind+":"+id.String()).Error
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

// approvedTherapist finds a therapist the vetting process has approved.
func (s *Service) approvedTherapist(ctx context.Context, id uuid.UUID) (model.TherapistProfile, error) {
	var profile model.TherapistProfile
	err := s.db.WithContext(ctx).
		Where("id = ? AND vetting_status = ?", id, vetting.StatusApproved).Take(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return profile, ErrNotFound
	}
	if err != nil {
		return profile, s.store("approved_lookup", err)
	}
	return profile, nil
}

// provisionRoom asks the room provider for a room and stores its URL. A
// provider failure never fails a booking; the session page retries token
// minting and shows a localized fallback. Nothing about the booking is logged.
func (s *Service) provisionRoom(ctx context.Context, bookingID uuid.UUID, startsAt time.Time, durationMin int, format string) {
	url := s.createRoom(ctx, startsAt, durationMin, format)
	if url == nil {
		return
	}
	if err := s.db.WithContext(ctx).Model(&model.Booking{}).Where("id = ?", bookingID).
		Updates(map[string]any{"video_room_url": *url, "updated_at": s.now()}).Error; err != nil {
		_ = s.store("room_store", err)
	}
}

// createRoom returns the room URL, or nil when video is unavailable.
func (s *Service) createRoom(ctx context.Context, startsAt time.Time, durationMin int, format string) *string {
	room, err := s.rooms.CreateRoom(ctx, video.RoomRequest{StartsAt: startsAt, DurationMin: durationMin, Format: format})
	if err != nil || room == nil || room.URL == "" {
		return nil
	}
	url := room.URL
	return &url
}

func rfc3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func cents32(v int64) (int32, error) {
	if v < 0 || v > 1<<31-1 {
		return 0, fmt.Errorf("amount out of range")
	}
	return int32(v), nil
}

type noPayouts struct{}

func (noPayouts) PayCovered(context.Context, string) {}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// saveCustomer remembers a gateway customer on the client, once.
func (s *Service) saveCustomer(ctx context.Context, client model.ClientProfile, id string) {
	if id == "" || client.StripeCustomerID != nil {
		return
	}
	if err := s.db.WithContext(ctx).Model(&model.ClientProfile{}).
		Where("id = ? AND stripe_customer_id IS NULL", client.ID).
		Updates(map[string]any{"stripe_customer_id": id, "updated_at": s.now()}).Error; err != nil {
		_ = s.store("customer_store", err)
	}
}
