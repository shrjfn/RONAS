// Package stripegw is the Stripe implementation of the billing gateway and its
// capability interfaces: subscriptions, the billing portal, Connect payouts and
// off-session plan activation. It is the only package that imports stripe-go.
//
// Nothing here logs. Errors are generic on purpose: a Stripe error body can echo
// request fields, and every request here is tied to an identified client.
package stripegw

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ronas/api/internal/billing"
	stripe "github.com/stripe/stripe-go/v86"
)

// Errors a caller can branch on. None carries provider text.
var (
	// ErrRequest is a failed Stripe call.
	ErrRequest = errors.New("stripe request failed")
	// ErrUnconfigured means no secret key is set.
	ErrUnconfigured = errors.New("stripe not configured")
)

// DefaultCareProduct is the product the recurring plan bills against when
// STRIPE_CARE_PRODUCT_ID is unset.
const DefaultCareProduct = "ronas_care_monthly"

// Gateway talks to Stripe with the credentials resolved at call time.
type Gateway struct {
	creds   billing.CredentialSource
	apiURL  string
	httpc   *http.Client
	now     func() time.Time
	mu      sync.Mutex
	clients map[string]*stripe.Client
}

// Option configures a Gateway.
type Option func(*Gateway)

// WithAPIURL points the SDK at another base URL. Tests use it; production does not.
func WithAPIURL(url string) Option {
	return func(g *Gateway) { g.apiURL = strings.TrimRight(url, "/") }
}

// WithHTTPClient replaces the HTTP client.
func WithHTTPClient(c *http.Client) Option { return func(g *Gateway) { g.httpc = c } }

// WithClock replaces the clock.
func WithClock(now func() time.Time) Option { return func(g *Gateway) { g.now = now } }

// New builds a Stripe gateway.
func New(creds billing.CredentialSource, opts ...Option) *Gateway {
	g := &Gateway{creds: creds, httpc: &http.Client{Timeout: 30 * time.Second}, now: func() time.Time { return time.Now().UTC() }, clients: map[string]*stripe.Client{}}
	for _, o := range opts {
		o(g)
	}
	return g
}

var (
	_ billing.Gateway             = (*Gateway)(nil)
	_ billing.SubscriptionGateway = (*Gateway)(nil)
	_ billing.PortalGateway       = (*Gateway)(nil)
	_ billing.ConnectGateway      = (*Gateway)(nil)
	_ billing.OffSessionGateway   = (*Gateway)(nil)
	_ billing.PlanSyncer          = (*Gateway)(nil)
)

// ID is stripe.
func (g *Gateway) ID() string { return billing.GatewayStripe }

// Enabled is true when a secret key resolves.
func (g *Gateway) Enabled(ctx context.Context) bool {
	c, err := g.creds.Stripe(ctx)
	return err == nil && c.SecretKey != ""
}

// client returns an SDK client for the current key. Clients are cached per key,
// so a key the admin rotates takes effect on the next call.
func (g *Gateway) client(ctx context.Context) (*stripe.Client, billing.StripeCredentials, error) {
	c, err := g.creds.Stripe(ctx)
	if err != nil {
		return nil, c, ErrRequest
	}
	if c.SecretKey == "" {
		return nil, c, ErrUnconfigured
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if cl, ok := g.clients[c.SecretKey]; ok {
		return cl, c, nil
	}
	cfg := &stripe.BackendConfig{HTTPClient: g.httpc, LeveledLogger: &stripe.LeveledLogger{Level: stripe.LevelNull}, MaxNetworkRetries: stripe.Int64(1)}
	if g.apiURL != "" {
		cfg.URL = stripe.String(g.apiURL)
	}
	cl := stripe.NewClient(c.SecretKey, stripe.WithBackends(stripe.NewBackendsWithConfig(cfg)))
	g.clients[c.SecretKey] = cl
	return cl, c, nil
}

func lower(s string) string { return strings.ToLower(s) }

// customer returns the saved customer id, or creates one for the client.
func customer(ctx context.Context, cl *stripe.Client, existing, email, clientID string) (string, error) {
	if existing != "" {
		return existing, nil
	}
	params := &stripe.CustomerCreateParams{Email: stripe.String(email), Metadata: map[string]string{"clientProfileId": clientID}}
	if clientID != "" {
		params.SetIdempotencyKey("customer:" + clientID)
	}
	c, err := cl.V1Customers.Create(ctx, params)
	if err != nil {
		return "", ErrRequest
	}
	return c.ID, nil
}

// minExpiry is Stripe's floor on a Checkout Session lifetime, plus a margin.
const minExpiry = 31 * time.Minute

// CreateCheckout starts a one-time payment for a session, a package, or a group seat.
func (g *Gateway) CreateCheckout(ctx context.Context, in billing.Checkout) (billing.CheckoutResult, error) {
	cl, _, err := g.client(ctx)
	if err != nil {
		return billing.CheckoutResult{}, billing.ErrGatewayUnavailable
	}
	meta := map[string]string{}
	if in.BookingID != "" {
		meta["bookingId"] = in.BookingID
	}
	if in.PackageID != "" {
		meta["packageId"] = in.PackageID
	}
	if in.GroupMembershipID != "" {
		meta["groupMembershipId"] = in.GroupMembershipID
	}
	intent := &stripe.CheckoutSessionCreatePaymentIntentDataParams{Metadata: meta}
	lineItem := &stripe.CheckoutSessionCreateLineItemParams{
		Quantity: stripe.Int64(1),
	}
	if in.PriceID != "" && in.PayoutAccountID == "" {
		lineItem.Price = stripe.String(in.PriceID)
	} else {
		lineItem.PriceData = &stripe.CheckoutSessionCreateLineItemPriceDataParams{
			Currency:    stripe.String(lower(in.Currency)),
			UnitAmount:  stripe.Int64(in.AmountCents),
			ProductData: &stripe.CheckoutSessionCreateLineItemPriceDataProductDataParams{Name: stripe.String(in.Description)},
		}
	}
	params := &stripe.CheckoutSessionCreateParams{
		Mode:              stripe.String(string(stripe.CheckoutSessionModePayment)),
		LineItems:         []*stripe.CheckoutSessionCreateLineItemParams{lineItem},
		Metadata:          meta,
		PaymentIntentData: intent,
		SuccessURL:        stripe.String(in.SuccessURL),
		CancelURL:         stripe.String(in.CancelURL),
	}
	if !in.ExpiresAt.IsZero() {
		at := in.ExpiresAt
		if floor := g.now().Add(minExpiry); at.Before(floor) {
			at = floor
		}
		params.ExpiresAt = stripe.Int64(at.Unix())
	}
	var customerID string
	if in.Kind == billing.KindPackage {
		// A package bills a customer so the saved card can serve the plan later.
		customerID, err = customer(ctx, cl, in.CustomerID, in.ClientEmail, in.ClientID)
		if err != nil {
			return billing.CheckoutResult{}, err
		}
		params.Customer = stripe.String(customerID)
		if in.AutoRenew {
			intent.SetupFutureUsage = stripe.String("off_session")
		}
	} else {
		params.CustomerEmail = stripe.String(in.ClientEmail)
		// A destination charge sends the therapist's share straight to their
		// account. The caller leaves PayoutAccountID empty when that is not allowed.
		if in.PayoutAccountID != "" {
			intent.TransferData = &stripe.CheckoutSessionCreatePaymentIntentDataTransferDataParams{Destination: stripe.String(in.PayoutAccountID)}
			intent.ApplicationFeeAmount = stripe.Int64(in.PlatformFeeCents)
		}
	}
	if in.BookingID != "" {
		params.SetIdempotencyKey("checkout:" + in.BookingID)
	} else if in.GroupMembershipID != "" {
		params.SetIdempotencyKey("checkout:" + in.GroupMembershipID + ":" + g.now().Format("200601021504"))
	}
	s, err := cl.V1CheckoutSessions.Create(ctx, params)
	if err != nil || s.URL == "" {
		return billing.CheckoutResult{}, ErrRequest
	}
	return billing.CheckoutResult{CheckoutURL: s.URL, ProviderRef: s.ID, CustomerID: customerID}, nil
}

// CreateSubscriptionCheckout starts the Care plan checkout. The plan row is
// written by the webhook, never here.
func (g *Gateway) CreateSubscriptionCheckout(ctx context.Context, in billing.SubscriptionCheckout) (billing.CheckoutResult, error) {
	cl, _, err := g.client(ctx)
	if err != nil {
		return billing.CheckoutResult{}, billing.ErrGatewayUnavailable
	}
	customerID, err := customer(ctx, cl, in.CustomerID, in.ClientEmail, in.ClientID)
	if err != nil {
		return billing.CheckoutResult{}, err
	}
	meta := map[string]string{"clientProfileId": in.ClientID, "plan": "care_monthly"}
	if r := in.Recurring; r != nil {
		meta["recurringTherapistId"] = r.TherapistID
		meta["recurringStartsAtMs"] = itoa(r.StartsAtMs)
		meta["recurringFormat"] = r.Format
	}
	lineItem := &stripe.CheckoutSessionCreateLineItemParams{
		Quantity: stripe.Int64(1),
	}
	if in.PriceID != "" {
		lineItem.Price = stripe.String(in.PriceID)
	} else {
		lineItem.PriceData = &stripe.CheckoutSessionCreateLineItemPriceDataParams{
			Currency:    stripe.String(lower(in.Currency)),
			UnitAmount:  stripe.Int64(in.PriceCents),
			Recurring:   &stripe.CheckoutSessionCreateLineItemPriceDataRecurringParams{Interval: stripe.String("month")},
			ProductData: &stripe.CheckoutSessionCreateLineItemPriceDataProductDataParams{Name: stripe.String(in.Description)},
		}
	}
	s, err := cl.V1CheckoutSessions.Create(ctx, &stripe.CheckoutSessionCreateParams{
		Mode:             stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		Customer:         stripe.String(customerID),
		LineItems:        []*stripe.CheckoutSessionCreateLineItemParams{lineItem},
		Metadata:         meta,
		SubscriptionData: &stripe.CheckoutSessionCreateSubscriptionDataParams{Metadata: meta},
		SuccessURL:       stripe.String(in.SuccessURL),
		CancelURL:        stripe.String(in.CancelURL),
	})
	if err != nil || s.URL == "" {
		return billing.CheckoutResult{}, ErrRequest
	}
	return billing.CheckoutResult{CheckoutURL: s.URL, ProviderRef: s.ID, CustomerID: customerID}, nil
}

// PortalURL returns the Stripe billing portal for a customer.
func (g *Gateway) PortalURL(ctx context.Context, in billing.PortalRequest) (string, error) {
	cl, _, err := g.client(ctx)
	if err != nil {
		return "", billing.ErrGatewayUnavailable
	}
	p, err := cl.V1BillingPortalSessions.Create(ctx, &stripe.BillingPortalSessionCreateParams{
		Customer: stripe.String(in.CustomerID), ReturnURL: stripe.String(in.ReturnURL),
	})
	if err != nil {
		return "", ErrRequest
	}
	return p.URL, nil
}

// OnboardingURL creates the Express account on first use and returns a hosted
// onboarding link. Payout readiness flips only from the account.updated webhook.
func (g *Gateway) OnboardingURL(ctx context.Context, in billing.ConnectRequest) (string, string, error) {
	cl, _, err := g.client(ctx)
	if err != nil {
		return "", "", billing.ErrGatewayUnavailable
	}
	accountID := in.AccountID
	if accountID == "" {
		params := &stripe.AccountCreateParams{
			Type: stripe.String("express"), Email: stripe.String(in.Email),
			Metadata: map[string]string{"therapistProfileId": in.TherapistID},
		}
		params.SetIdempotencyKey("account:" + in.TherapistID)
		a, err := cl.V1Accounts.Create(ctx, params)
		if err != nil {
			return "", "", ErrRequest
		}
		accountID = a.ID
	}
	link, err := cl.V1AccountLinks.Create(ctx, &stripe.AccountLinkCreateParams{
		Account: stripe.String(accountID), Type: stripe.String("account_onboarding"),
		RefreshURL: stripe.String(in.RefreshURL), ReturnURL: stripe.String(in.ReturnURL),
	})
	if err != nil {
		return accountID, "", ErrRequest
	}
	return accountID, link.URL, nil
}

// Transfer sends a therapist's share. The idempotency key makes a retry of the
// same booking return the same transfer instead of paying twice.
func (g *Gateway) Transfer(ctx context.Context, in billing.TransferRequest) (string, error) {
	cl, _, err := g.client(ctx)
	if err != nil {
		return "", billing.ErrGatewayUnavailable
	}
	params := &stripe.TransferCreateParams{
		Amount: stripe.Int64(in.AmountCents), Currency: stripe.String(lower(in.Currency)),
		Destination: stripe.String(in.AccountID), Metadata: map[string]string{"bookingId": in.BookingID},
	}
	params.SetIdempotencyKey("transfer:" + in.BookingID)
	t, err := cl.V1Transfers.Create(ctx, params)
	if err != nil {
		return "", ErrRequest
	}
	return t.ID, nil
}

// DestinationCharge reports whether a payment intent already paid a connected account.
func (g *Gateway) DestinationCharge(ctx context.Context, paymentRef string) (bool, error) {
	cl, _, err := g.client(ctx)
	if err != nil {
		return false, billing.ErrGatewayUnavailable
	}
	pi, err := cl.V1PaymentIntents.Retrieve(ctx, paymentRef, nil)
	if err != nil {
		return false, ErrRequest
	}
	return pi.TransferData != nil && pi.TransferData.Destination != nil, nil
}

// Refund returns a charge in full, and reverses a payout transfer the platform made itself.
func (g *Gateway) Refund(ctx context.Context, in billing.RefundRequest) error {
	cl, _, err := g.client(ctx)
	if err != nil {
		return billing.ErrGatewayUnavailable
	}
	if in.PaymentRef != "" {
		// A destination charge must also pull the funds back from the
		// connected account and return the application fee.
		destination, err := g.DestinationCharge(ctx, in.PaymentRef)
		if err != nil {
			return err
		}
		params := &stripe.RefundCreateParams{PaymentIntent: stripe.String(in.PaymentRef)}
		if destination {
			params.ReverseTransfer = stripe.Bool(true)
			params.RefundApplicationFee = stripe.Bool(true)
		}
		params.SetIdempotencyKey("refund:" + in.BookingID)
		if _, err := cl.V1Refunds.Create(ctx, params); err != nil {
			return ErrRequest
		}
	}
	if in.TransferRef != "" {
		params := &stripe.TransferReversalCreateParams{ID: stripe.String(in.TransferRef)}
		params.SetIdempotencyKey("reverse:" + in.BookingID)
		if _, err := cl.V1TransferReversals.Create(ctx, params); err != nil {
			return ErrRequest
		}
	}
	return nil
}

// ActivateOffSession starts the monthly plan on the client's saved card. It
// fails loudly (error_if_incomplete) rather than leaving a half-active plan.
func (g *Gateway) ActivateOffSession(ctx context.Context, in billing.ActivateRequest) error {
	cl, creds, err := g.client(ctx)
	if err != nil {
		return billing.ErrGatewayUnavailable
	}
	method, err := g.offSessionMethod(ctx, cl, in.CustomerID)
	if err != nil {
		return err
	}
	subItem := &stripe.SubscriptionCreateItemParams{
		Quantity: stripe.Int64(1),
	}
	if in.PriceID != "" {
		subItem.Price = stripe.String(in.PriceID)
	} else {
		product := creds.CareProductID
		if product == "" {
			product = DefaultCareProduct
		}
		if _, err := cl.V1Products.Retrieve(ctx, product, nil); err != nil {
			if _, cerr := cl.V1Products.Create(ctx, &stripe.ProductCreateParams{
				ID: stripe.String(product), Name: stripe.String("RONAS Care monthly plan"),
			}); cerr != nil {
				return ErrRequest
			}
		}
		subItem.PriceData = &stripe.SubscriptionCreateItemPriceDataParams{
			Currency: stripe.String(lower(in.Currency)), Product: stripe.String(product), UnitAmount: stripe.Int64(in.PriceCents),
			Recurring: &stripe.SubscriptionCreateItemPriceDataRecurringParams{Interval: stripe.String("month")},
		}
	}
	params := &stripe.SubscriptionCreateParams{
		Customer:             stripe.String(in.CustomerID),
		Items:                []*stripe.SubscriptionCreateItemParams{subItem},
		DefaultPaymentMethod: stripe.String(method),
		OffSession:           stripe.Bool(true),
		PaymentBehavior:      stripe.String("error_if_incomplete"),
		Metadata:             map[string]string{"clientProfileId": in.ClientID, "plan": "care_monthly", "source": "package_auto_renew"},
	}
	params.SetIdempotencyKey("auto-subscription:" + in.ClientID)
	if _, err := cl.V1Subscriptions.Create(ctx, params); err != nil {
		return ErrRequest
	}
	return nil
}

// offSessionMethod finds a card that may be charged without the client present.
func (g *Gateway) offSessionMethod(ctx context.Context, cl *stripe.Client, customerID string) (string, error) {
	c, err := cl.V1Customers.Retrieve(ctx, customerID, nil)
	if err != nil {
		return "", billing.ErrNoPaymentMethod
	}
	if c.InvoiceSettings != nil && c.InvoiceSettings.DefaultPaymentMethod != nil && c.InvoiceSettings.DefaultPaymentMethod.ID != "" {
		return c.InvoiceSettings.DefaultPaymentMethod.ID, nil
	}
	for pm, err := range cl.V1PaymentMethods.List(ctx, &stripe.PaymentMethodListParams{
		Customer: stripe.String(customerID), Type: stripe.String("card"), ListParams: stripe.ListParams{Limit: stripe.Int64(1)},
	}).All(ctx) {
		if err != nil {
			return "", billing.ErrNoPaymentMethod
		}
		return pm.ID, nil
	}
	return "", billing.ErrNoPaymentMethod
}

// SyncPlan creates or updates the Stripe Product and Price for a plan or package.
func (g *Gateway) SyncPlan(ctx context.Context, item billing.PlanSyncItem) (billing.PlanSyncResult, error) {
	cl, _, err := g.client(ctx)
	if err != nil {
		if errors.Is(err, ErrUnconfigured) {
			return billing.PlanSyncResult{}, billing.ErrNotConfigured
		}
		return billing.PlanSyncResult{}, billing.ErrGatewayUnavailable
	}

	meta := map[string]string{
		"key":  item.Key,
		"type": item.Type,
	}
	for k, v := range item.Metadata {
		meta[k] = v
	}

	productID := item.ExistingProductID
	if productID != "" {
		prod, err := cl.V1Products.Retrieve(ctx, productID, nil)
		if err == nil && prod != nil {
			updateParams := &stripe.ProductUpdateParams{
				Name:        stripe.String(item.Name),
				Description: stripe.String(item.Description),
				Active:      stripe.Bool(true),
				Metadata:    meta,
			}
			_, _ = cl.V1Products.Update(ctx, productID, updateParams)
		} else {
			productID = ""
		}
	}

	if productID == "" {
		prodParams := &stripe.ProductCreateParams{
			Name:        stripe.String(item.Name),
			Description: stripe.String(item.Description),
			Active:      stripe.Bool(true),
			Metadata:    meta,
		}
		newProd, err := cl.V1Products.Create(ctx, prodParams)
		if err != nil {
			return billing.PlanSyncResult{}, ErrRequest
		}
		productID = newProd.ID
	}

	priceID := item.ExistingPriceID
	needNewPrice := priceID == ""

	if priceID != "" {
		price, err := cl.V1Prices.Retrieve(ctx, priceID, nil)
		if err != nil || price == nil || !price.Active {
			needNewPrice = true
		} else {
			matchesAmount := price.UnitAmount == item.AmountCents
			matchesCurrency := strings.EqualFold(string(price.Currency), item.Currency)
			matchesRecurring := true
			if item.Recurring {
				matchesRecurring = price.Recurring != nil && string(price.Recurring.Interval) == item.Interval
			} else {
				matchesRecurring = price.Recurring == nil
			}

			if !matchesAmount || !matchesCurrency || !matchesRecurring {
				_, _ = cl.V1Prices.Update(ctx, priceID, &stripe.PriceUpdateParams{
					Active: stripe.Bool(false),
				})
				needNewPrice = true
			}
		}
	}

	if needNewPrice {
		priceParams := &stripe.PriceCreateParams{
			Product:    stripe.String(productID),
			UnitAmount: stripe.Int64(item.AmountCents),
			Currency:   stripe.String(lower(item.Currency)),
			Metadata:   meta,
		}
		if item.Recurring {
			interval := item.Interval
			if interval == "" {
				interval = "month"
			}
			priceParams.Recurring = &stripe.PriceCreateRecurringParams{
				Interval: stripe.String(interval),
			}
		}
		newPrice, err := cl.V1Prices.Create(ctx, priceParams)
		if err != nil {
			return billing.PlanSyncResult{}, ErrRequest
		}
		priceID = newPrice.ID
	}

	return billing.PlanSyncResult{
		ProductID: productID,
		PriceID:   priceID,
	}, nil
}
