// Package billing is the seam between booking and money. It defines the
// Gateway interface from roadmap section 8.1, the gift ledger interface, and the
// registry that resolves a gateway id to an implementation.
//
// It imports no Stripe or PayPal SDK. Those implementations arrive in phase 7
// and register themselves here; the booking service never names them.
package billing

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Gateway ids. The dev id is internal: a client body may name stripe, paypal,
// or manual only.
const (
	GatewayStripe = "stripe"
	GatewayPayPal = "paypal"
	GatewayManual = "manual"
	GatewayDev    = "dev"
)

var (
	// ErrGatewayUnavailable means the requested gateway, or the default when
	// none was requested, is disabled or not registered.
	ErrGatewayUnavailable = errors.New("gateway_unavailable")
	// ErrNoWebhook is returned by gateways that never receive a webhook.
	ErrNoWebhook = errors.New("gateway has no webhook")
)

// Kinds of thing a checkout pays for.
const (
	KindSession = "session"
	KindPackage = "package"
	KindGroup   = "group"
)

// Checkout is what a gateway needs to start a charge. Amounts are integer
// minor units. The browser never supplies any of it: the booking service
// computes the amount from the stored therapist rate and the client's tier.
type Checkout struct {
	Kind      string
	BookingID string
	PackageID string
	// GroupMembershipID is the pending seat a KindGroup checkout pays for.
	GroupMembershipID string
	// ClientID is the client profile id. CustomerID is the gateway customer
	// already saved for it, when there is one. A package bills a customer, not a
	// bare email, so the saved card can serve the monthly plan later.
	ClientID    string
	CustomerID  string
	ClientEmail string
	// Description is a generic product line. It carries no client or health data.
	Description string
	AmountCents int64
	Currency    string
	// PriceID is an optional pre-synced gateway price ID (e.g. Stripe Price ID).
	PriceID string
	// PlatformFeeCents and TherapistPayoutCents are the split of the per-session price.
	PlatformFeeCents     int64
	TherapistPayoutCents int64
	// PayoutAccountID is the therapist's connected payout account when a
	// destination charge is allowed. Empty means a plain platform charge.
	PayoutAccountID string
	AutoRenew       bool
	Locale          string
	SuccessURL      string
	CancelURL       string
	// ExpiresAt is when an unpaid hold ends. The booking service sets it to 30 minutes out.
	ExpiresAt time.Time
}

// CheckoutResult is the outcome of CreateCheckout.
// Confirmed means no charge is needed: the booking is confirmed now and left
// unpaid. Otherwise CheckoutURL is where the client pays and the booking stays pending.
type CheckoutResult struct {
	CheckoutURL string
	// ProviderRef is the provider's checkout or order id, stored on the booking.
	ProviderRef string
	// CustomerID is a customer the gateway created. The caller stores it on the client.
	CustomerID string
	Confirmed  bool
}

// RefundRequest asks a gateway to give money back for one booking.
// Amounts are not sent: a refund is of the whole charge, as in the current app.
type RefundRequest struct {
	BookingID string
	// PaymentRef is the charge to refund. Empty when nothing was charged.
	PaymentRef string
	// TransferRef is a payout transfer to reverse. Empty when none was made.
	TransferRef string
	Currency    string
}

// Webhook failures a gateway reports. The HTTP layer maps them to a status;
// none carries the body, the signature, or a secret.
var (
	// ErrNotConfigured means the gateway or its webhook secret is not set up.
	ErrNotConfigured = errors.New("not configured")
	// ErrMissingSignature means the provider signature header is absent.
	ErrMissingSignature = errors.New("missing signature")
	// ErrInvalidSignature means verification of the raw body failed.
	ErrInvalidSignature = errors.New("invalid signature")
	// ErrBadPayload means the signature was valid but the event carried a value
	// the app refuses, such as an amount that is not a whole number of cents.
	ErrBadPayload = errors.New("bad payload")
)

// EventKind is what a verified webhook means, independent of the provider.
type EventKind string

const (
	// EventIgnored is a verified event the app does not act on.
	EventIgnored EventKind = "ignored"
	// EventPaid is money received for a booking, package, or group seat. A
	// subscription checkout also carries the plan in Subscription.
	EventPaid EventKind = "paid"
	// EventExpired is an unpaid checkout that ended: release the hold.
	EventExpired EventKind = "expired"
	// EventSubscription syncs a plan row from the provider.
	EventSubscription EventKind = "subscription"
	// EventAccount is Connect onboarding progress.
	EventAccount EventKind = "account"
	// EventApproved is a PayPal order the buyer approved. The API captures it.
	EventApproved EventKind = "approved"
	// EventReversed is money the provider moved back outside the app's own
	// refund flow: a dashboard refund or a chargeback. PaymentRef names the
	// payment intent or capture; Reversal says which.
	EventReversed EventKind = "reversed"
)

// Reversal is what an EventReversed reports.
type Reversal string

const (
	// ReversalRefund is a refund; AmountCents is the total refunded so far
	// when the provider reports it (Stripe), else this refund (PayPal).
	ReversalRefund Reversal = "refund"
	// ReversalDispute is a chargeback the buyer opened.
	ReversalDispute Reversal = "dispute"
	// ReversalDisputeWon is a chargeback closed in the seller's favour.
	ReversalDisputeWon Reversal = "dispute_won"
	// ReversalDisputeLost is a chargeback closed in the buyer's favour.
	ReversalDisputeLost Reversal = "dispute_lost"
)

// Recurring is the weekly series a client picked before paying for the plan.
type Recurring struct {
	TherapistID string
	StartsAtMs  int64
	Format      string
}

// SubscriptionState is a plan as the provider reports it. Status is already
// mapped to active, past_due, canceled, or incomplete.
type SubscriptionState struct {
	Provider        string
	ExternalID      string
	CustomerID      string
	ClientProfileID string
	Status          string
	PriceCents      int64
	Currency        string
	PeriodStart     time.Time
	PeriodEnd       time.Time
	// Recurring is set only when the event is the checkout that started the
	// plan. The series is reserved once the plan is active.
	Recurring *Recurring
}

// Event is a verified, parsed provider webhook. ID is the provider's event id
// and the idempotency key in payment_events together with Provider.
type Event struct {
	Provider string
	ID       string
	Type     string
	Kind     EventKind

	// Paid and expired events name the rows they belong to.
	BookingID         string
	PackageID         string
	GroupMembershipID string
	// ProviderRef is the checkout session or order id. PaymentRef is the
	// payment intent or capture id.
	ProviderRef string
	PaymentRef  string
	AmountCents int64
	Currency    string

	Subscription *SubscriptionState

	// Account events.
	AccountID      string
	PayoutsEnabled bool

	// Reversed events. RefundedInFull is set when the provider says so.
	Reversal       Reversal
	RefundedInFull bool
}

// SubscriptionCheckout starts the Care plan. PriceCents is the integer
// sliding-scale price both providers bill.
type SubscriptionCheckout struct {
	ClientID    string
	ClientEmail string
	// CustomerID is the gateway customer already saved for the client.
	CustomerID string
	PriceCents int64
	Currency   string
	// PriceID is an optional pre-synced gateway price ID (e.g. Stripe Price ID).
	PriceID string
	// Description is a generic product line with no client data.
	Description string
	Recurring   *Recurring
	Locale      string
	SuccessURL  string
	CancelURL   string
}

// SubscriptionGateway is a gateway that can bill the Care plan.
type SubscriptionGateway interface {
	Gateway
	CreateSubscriptionCheckout(ctx context.Context, in SubscriptionCheckout) (CheckoutResult, error)
}

// PortalRequest asks for the page where a client manages a plan.
type PortalRequest struct {
	CustomerID     string
	SubscriptionID string
	ReturnURL      string
}

// PortalGateway returns a management URL for an existing plan.
type PortalGateway interface {
	PortalURL(ctx context.Context, in PortalRequest) (string, error)
}

// ConnectRequest starts or resumes payout onboarding for one therapist.
type ConnectRequest struct {
	AccountID   string
	Email       string
	TherapistID string
	RefreshURL  string
	ReturnURL   string
}

// TransferRequest moves a therapist's share to their connected account.
type TransferRequest struct {
	BookingID   string
	AccountID   string
	AmountCents int64
	Currency    string
}

// ConnectGateway is the Stripe Connect surface. PayPal charges never use it.
type ConnectGateway interface {
	// OnboardingURL creates the account when AccountID is empty and returns
	// the account id and the hosted onboarding link.
	OnboardingURL(ctx context.Context, in ConnectRequest) (accountID, url string, err error)
	// Transfer sends one share and returns the transfer id.
	Transfer(ctx context.Context, in TransferRequest) (string, error)
	// DestinationCharge reports whether a payment already paid its destination.
	DestinationCharge(ctx context.Context, paymentRef string) (bool, error)
}

// ActivateRequest starts the monthly plan off-session on a saved card.
type ActivateRequest struct {
	ClientID   string
	CustomerID string
	PriceCents int64
	Currency   string
	// PriceID is an optional pre-synced gateway price ID (e.g. Stripe Price ID).
	PriceID string
}

// PlanSyncItem is what a gateway needs to sync a plan or package item.
type PlanSyncItem struct {
	Key               string
	Type              string
	Name              string
	Description       string
	AmountCents       int64
	Currency          string
	Recurring         bool
	Interval          string
	ExistingProductID string
	ExistingPriceID   string
	Metadata          map[string]string
}

// PlanSyncResult is the resulting provider product and price IDs.
type PlanSyncResult struct {
	ProductID string
	PriceID   string
}

// PlanSyncer is a gateway that can create/sync products and prices.
type PlanSyncer interface {
	SyncPlan(ctx context.Context, item PlanSyncItem) (PlanSyncResult, error)
}

// OffSessionGateway can start a plan without the client present.
type OffSessionGateway interface {
	// ActivateOffSession returns ErrNoPaymentMethod when no card is saved.
	ActivateOffSession(ctx context.Context, in ActivateRequest) error
}

// ErrNoPaymentMethod means the customer has no card to charge off-session.
var ErrNoPaymentMethod = errors.New("no payment method")

// Capturer captures an approved PayPal order.
type Capturer interface {
	CaptureOrder(ctx context.Context, orderID string) error
}

// PayoutService pays a therapist for a session a prepaid credit covered.
// Booking calls it after confirming such a booking. A nil service does nothing.
type PayoutService interface {
	PayCovered(ctx context.Context, bookingID string)
}

// Gateway is one way to take or return money.
type Gateway interface {
	// ID is stripe, paypal, manual, or dev.
	ID() string
	// Enabled reports whether the gateway is configured and able to act.
	Enabled(ctx context.Context) bool
	CreateCheckout(ctx context.Context, in Checkout) (CheckoutResult, error)
	Refund(ctx context.Context, in RefundRequest) error
	ParseWebhook(ctx context.Context, headers http.Header, rawBody []byte) (Event, error)
}

// ChargesNothing is true for gateways that confirm a booking without taking
// payment. The gift ledger is not touched on that path.
func ChargesNothing(id string) bool {
	return id == GatewayDev || id == GatewayManual
}

// StoredProvider is the value kept in bookings.payment_provider for a gateway.
// The dev gateway charged nothing, so it is stored as none.
func StoredProvider(id string) string {
	switch id {
	case GatewayStripe, GatewayPayPal, GatewayManual:
		return id
	default:
		return "none"
	}
}

// ProviderColumns names the booking and package columns that keep a gateway's
// checkout reference. An empty name means the gateway has no such column.
func ProviderColumns(id string) (bookingColumn, packageColumn string) {
	switch id {
	case GatewayStripe:
		return "stripe_checkout_session_id", "stripe_checkout_session_id"
	case GatewayPayPal:
		return "paypal_order_id", "paypal_order_id"
	default:
		return "", ""
	}
}

// RefundGateway picks the gateway that must handle a refund. It is the one
// that took the money. A prepaid or gift-covered booking has provider none but
// may still hold a payout transfer, and that transfer lives on the card gateway.
func RefundGateway(provider string, hasTransfer bool) string {
	switch provider {
	case GatewayStripe, GatewayPayPal, GatewayManual, GatewayDev:
		return provider
	}
	if hasTransfer {
		return GatewayStripe
	}
	return ""
}

// PaymentRef picks the charge reference for a stored provider.
func PaymentRef(provider string, paymentIntentID, captureID *string) string {
	var ref *string
	switch provider {
	case GatewayStripe:
		ref = paymentIntentID
	case GatewayPayPal:
		ref = captureID
	}
	if ref == nil {
		return ""
	}
	return *ref
}
