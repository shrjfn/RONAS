package billing

import (
	"context"

	"github.com/google/uuid"
)

// GiftQuoteRequest prices a code against a session. The booking service builds
// it from stored rows. The browser sends the code and nothing else.
type GiftQuoteRequest struct {
	Code       string
	PriceCents int64
	Currency   string
	Email      string
}

// GiftQuote is the part of a price a gift would cover.
type GiftQuote struct {
	GiftCodeID  string
	CreditCents int64
	ChargeCents int64
	Currency    string
}

// GiftQuoteResult is a quote or the reason it was refused. Reasons are
// not_found, void, expired, spent, currency, recipient, too_small.
type GiftQuoteResult struct {
	OK     bool
	Reason string
	Quote  GiftQuote
}

// GiftHold reserves credit against one booking.
type GiftHold struct {
	GiftCodeID  string
	ClientID    uuid.UUID
	BookingID   uuid.UUID
	AmountCents int64
}

// GiftLedger is the gift-code balance. The real implementation is phase 7 and
// runs against Postgres. Booking needs only these four calls.
type GiftLedger interface {
	// Quote prices a code. It does not change a balance.
	Quote(ctx context.Context, in GiftQuoteRequest) (GiftQuoteResult, error)
	// Hold reserves the credit. false means the balance went elsewhere and the
	// client pays the full price instead.
	Hold(ctx context.Context, in GiftHold) (bool, error)
	// Settle turns a hold into spent credit.
	Settle(ctx context.Context, bookingID uuid.UUID) error
	// Release gives held or spent credit back. It is idempotent and does nothing
	// for a booking with no hold.
	Release(ctx context.Context, bookingID uuid.UUID) error
}

// NoGiftLedger is bound until phase 7. Every code is unknown, and releasing is a no-op.
type NoGiftLedger struct{}

// Quote refuses every code as not_found.
func (NoGiftLedger) Quote(context.Context, GiftQuoteRequest) (GiftQuoteResult, error) {
	return GiftQuoteResult{Reason: "not_found"}, nil
}

// Hold never reserves.
func (NoGiftLedger) Hold(context.Context, GiftHold) (bool, error) { return false, nil }

// Settle does nothing.
func (NoGiftLedger) Settle(context.Context, uuid.UUID) error { return nil }

// Release does nothing.
func (NoGiftLedger) Release(context.Context, uuid.UUID) error { return nil }
