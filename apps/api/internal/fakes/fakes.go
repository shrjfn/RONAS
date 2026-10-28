// Package fakes holds in-memory stand-ins for the services booking calls out
// to: the payment gateways, the gift ledger, and the room provider. Each one
// records what it was asked, so a test can assert which fake was reached.
// They make no network call and import no provider SDK.
package fakes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/notify"
	"github.com/ronas/api/internal/video"
)

// Gateway is a fake billing.Gateway. A gateway whose id is dev or manual
// confirms with no charge; any other id returns a pending checkout URL.
type Gateway struct {
	id string

	mu          sync.Mutex
	Configured  bool
	CheckoutErr error
	RefundErr   error
	Checkouts   []billing.Checkout
	Refunds     []billing.RefundRequest
}

// NewGateway returns a configured fake under id.
func NewGateway(id string) *Gateway { return &Gateway{id: id, Configured: true} }

// ID is the id the fake was built with.
func (g *Gateway) ID() string { return g.id }

// Enabled reports Configured.
func (g *Gateway) Enabled(context.Context) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.Configured
}

// CreateCheckout records the request.
func (g *Gateway) CreateCheckout(_ context.Context, in billing.Checkout) (billing.CheckoutResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Checkouts = append(g.Checkouts, in)
	if g.CheckoutErr != nil {
		return billing.CheckoutResult{}, g.CheckoutErr
	}
	if billing.ChargesNothing(g.id) {
		return billing.CheckoutResult{Confirmed: true}, nil
	}
	n := len(g.Checkouts)
	return billing.CheckoutResult{
		CheckoutURL: fmt.Sprintf("https://pay.fake.test/%s/%s", g.id, in.BookingID),
		ProviderRef: fmt.Sprintf("fake_%s_%d", g.id, n),
	}, nil
}

// Refund records the request.
func (g *Gateway) Refund(_ context.Context, in billing.RefundRequest) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Refunds = append(g.Refunds, in)
	return g.RefundErr
}

// ParseWebhook is not used by the fakes.
func (g *Gateway) ParseWebhook(context.Context, http.Header, []byte) (billing.Event, error) {
	return billing.Event{}, billing.ErrNoWebhook
}

// Reset clears recorded calls and injected errors.
func (g *Gateway) Reset() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Configured = true
	g.CheckoutErr, g.RefundErr = nil, nil
	g.Checkouts, g.Refunds = nil, nil
}

// CheckoutCount is how many checkouts the fake saw.
func (g *Gateway) CheckoutCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.Checkouts)
}

// RefundCount is how many refunds the fake saw.
func (g *Gateway) RefundCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.Refunds)
}

// LastCheckout is the most recent checkout. ok is false when there is none.
func (g *Gateway) LastCheckout() (billing.Checkout, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.Checkouts) == 0 {
		return billing.Checkout{}, false
	}
	return g.Checkouts[len(g.Checkouts)-1], true
}

// Rooms is a fake video.RoomProvider that records every create and mint call.
// It is configured unless Off is set; an Off fake behaves like an empty
// DAILY_API_KEY and records nothing.
type Rooms struct {
	mu       sync.Mutex
	Off      bool
	Err      error
	TokenErr error
	Calls    []video.RoomRequest
	Tokens   []video.TokenRequest
}

// Configured is false when Off is set.
func (r *Rooms) Configured() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.Off
}

// CreateRoom records the request and returns a numbered room URL.
func (r *Rooms) CreateRoom(_ context.Context, req video.RoomRequest) (*video.Room, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Off {
		return nil, nil
	}
	r.Calls = append(r.Calls, req)
	if r.Err != nil {
		return nil, r.Err
	}
	name := fmt.Sprintf("room-%d", len(r.Calls))
	return &video.Room{URL: "https://video.fake.test/" + name, Name: name}, nil
}

// MintToken records the request and returns a token that names the room.
func (r *Rooms) MintToken(_ context.Context, req video.TokenRequest) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Off {
		return "", video.ErrNotConfigured
	}
	r.Tokens = append(r.Tokens, req)
	if r.TokenErr != nil {
		return "", r.TokenErr
	}
	return fmt.Sprintf("token-%s-%d", req.RoomName, len(r.Tokens)), nil
}

// Count is how many rooms were requested.
func (r *Rooms) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.Calls)
}

// TokenCount is how many tokens were requested.
func (r *Rooms) TokenCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.Tokens)
}

// LastToken is the most recent token request. ok is false when there is none.
func (r *Rooms) LastToken() (video.TokenRequest, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.Tokens) == 0 {
		return video.TokenRequest{}, false
	}
	return r.Tokens[len(r.Tokens)-1], true
}

// Reset clears recorded calls and injected errors, and turns the provider on.
func (r *Rooms) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Off, r.Err, r.TokenErr, r.Calls, r.Tokens = false, nil, nil, nil, nil
}

// Notifier is a fake notify.Notifier. It records every payload it is handed.
// Set Hold to a channel to make a send wait until the test closes it, which
// proves the caller does not wait on a slow provider.
type Notifier struct {
	mu      sync.Mutex
	Err     error
	Hold    chan struct{}
	Replies []notify.ClientReply
	Reports []notify.ReportFiled
	// Reminders are the session reminders handed to NotifySessionReminder.
	Reminders []notify.SessionReminder
}

func (n *Notifier) wait() {
	n.mu.Lock()
	hold := n.Hold
	n.mu.Unlock()
	if hold != nil {
		<-hold
	}
}

// NotifyClientReply records the payload.
func (n *Notifier) NotifyClientReply(_ context.Context, in notify.ClientReply) error {
	n.wait()
	n.mu.Lock()
	defer n.mu.Unlock()
	n.Replies = append(n.Replies, in)
	return n.Err
}

// NotifyReportFiled records the payload.
func (n *Notifier) NotifyReportFiled(_ context.Context, in notify.ReportFiled) error {
	n.wait()
	n.mu.Lock()
	defer n.mu.Unlock()
	n.Reports = append(n.Reports, in)
	return n.Err
}

// NotifySessionReminder records the payload.
func (n *Notifier) NotifySessionReminder(_ context.Context, in notify.SessionReminder) error {
	n.wait()
	n.mu.Lock()
	defer n.mu.Unlock()
	n.Reminders = append(n.Reminders, in)
	return n.Err
}

// SentReminders returns a copy of the recorded session reminders.
func (n *Notifier) SentReminders() []notify.SessionReminder {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]notify.SessionReminder(nil), n.Reminders...)
}

// Sent returns copies of what was recorded.
func (n *Notifier) Sent() ([]notify.ClientReply, []notify.ReportFiled) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]notify.ClientReply(nil), n.Replies...), append([]notify.ReportFiled(nil), n.Reports...)
}

// Reset clears everything the fake recorded and its injected state.
func (n *Notifier) Reset() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.Err, n.Hold, n.Replies, n.Reports, n.Reminders = nil, nil, nil, nil, nil
}

// GiftCode is one code in the fake ledger.
type GiftCode struct {
	ID             string
	Remaining      int64
	Currency       string
	RecipientEmail *string
	Void           bool
}

// Ledger is a fake billing.GiftLedger. Quotes use the real phase 4 gift math.
type Ledger struct {
	mu       sync.Mutex
	Codes    map[string]*GiftCode           // keyed by normalized code
	Held     map[uuid.UUID]billing.GiftHold // booking id to its hold, while held
	Holds    []billing.GiftHold
	Settled  []uuid.UUID
	Released []uuid.UUID
	// RefuseHold makes Hold report that the balance went elsewhere.
	RefuseHold bool
}

// NewLedger returns an empty fake ledger.
func NewLedger() *Ledger {
	return &Ledger{Codes: map[string]*GiftCode{}, Held: map[uuid.UUID]billing.GiftHold{}}
}

// Reset empties the ledger and every recorded call.
func (l *Ledger) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Codes = map[string]*GiftCode{}
	l.Held = map[uuid.UUID]billing.GiftHold{}
	l.Holds, l.Settled, l.Released = nil, nil, nil
	l.RefuseHold = false
}

// Add stores a code. raw is normalized the way the real ledger would.
func (l *Ledger) Add(raw string, remaining int64, currency string) *GiftCode {
	l.mu.Lock()
	defer l.mu.Unlock()
	code := &GiftCode{ID: uuid.NewString(), Remaining: remaining, Currency: currency}
	l.Codes[payments.NormalizeGiftCode(raw)] = code
	return code
}

// Quote prices a code against the session.
func (l *Ledger) Quote(_ context.Context, in billing.GiftQuoteRequest) (billing.GiftQuoteResult, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	input := payments.QuoteInput{Code: in.Code, PriceCents: in.PriceCents, Currency: in.Currency, Email: in.Email, Now: time.Now()}
	var row *payments.GiftRow
	if code, ok := l.Codes[payments.NormalizeGiftCode(in.Code)]; ok {
		status := "active"
		if code.Void {
			status = "void"
		}
		row = &payments.GiftRow{ID: code.ID, GiftCodeState: payments.GiftCodeState{
			Status: status, RemainingCents: code.Remaining, Currency: code.Currency, RecipientEmail: code.RecipientEmail,
		}}
	}
	res, err := payments.QuoteGift(input, row)
	if err != nil {
		return billing.GiftQuoteResult{}, err
	}
	if !res.OK {
		return billing.GiftQuoteResult{Reason: res.Reason}, nil
	}
	return billing.GiftQuoteResult{OK: true, Quote: billing.GiftQuote{
		GiftCodeID: res.Quote.GiftCodeID, CreditCents: res.Quote.CreditCents,
		ChargeCents: res.Quote.ChargeCents, Currency: res.Quote.Currency,
	}}, nil
}

// Hold reserves credit unless RefuseHold is set.
func (l *Ledger) Hold(_ context.Context, in billing.GiftHold) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Holds = append(l.Holds, in)
	if l.RefuseHold || !payments.HoldGiftCredit(in.AmountCents) {
		return false, nil
	}
	for _, code := range l.Codes {
		if code.ID == in.GiftCodeID {
			if code.Remaining < in.AmountCents {
				return false, nil
			}
			code.Remaining -= in.AmountCents
			l.Held[in.BookingID] = in
			return true, nil
		}
	}
	return false, errors.New("unknown gift code id")
}

// Settle records that a hold became spent credit.
func (l *Ledger) Settle(_ context.Context, bookingID uuid.UUID) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Settled = append(l.Settled, bookingID)
	return nil
}

// Release records the call and returns held credit to its code.
func (l *Ledger) Release(_ context.Context, bookingID uuid.UUID) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Released = append(l.Released, bookingID)
	if hold, ok := l.Held[bookingID]; ok {
		for _, code := range l.Codes {
			if code.ID == hold.GiftCodeID {
				code.Remaining += hold.AmountCents
			}
		}
		delete(l.Held, bookingID)
	}
	return nil
}

// ReleaseCount is how many times Release was called.
func (l *Ledger) ReleaseCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.Released)
}
