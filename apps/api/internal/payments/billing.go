package payments

import (
	"context"
	"errors"
	"fmt"
	"github.com/ronas/api/internal/pricing"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/bookings"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/validate"
	"gorm.io/gorm"
)

// GatewayList is what a client may pick and the default. No secret is in it.
type GatewayList struct {
	Enabled []string                `json:"enabled"`
	Default string                  `json:"default"`
	Manual  *billing.ManualChannels `json:"manual,omitempty"`
}

// Gateways lists the enabled gateway ids and the default. When manual is
// enabled it also carries the transfer channels, with the placeholder fallbacks.
func (s *Service) Gateways(ctx context.Context) (GatewayList, error) {
	l, err := s.registry.List(ctx)
	if err != nil {
		return GatewayList{}, s.store("gateways_list", err)
	}
	out := GatewayList{Enabled: l.Enabled, Default: l.Default}
	for _, id := range l.Enabled {
		if id != billing.GatewayManual {
			continue
		}
		ch, err := s.settings.ManualChannels(ctx)
		if err != nil {
			return GatewayList{}, s.store("manual_channels", err)
		}
		out.Manual = &ch
	}
	return out, nil
}

// SubscriptionView is the plan row a client sees. It carries no provider id.
type SubscriptionView struct {
	ID                 string    `json:"id"`
	Plan               string    `json:"plan"`
	Status             string    `json:"status"`
	SessionsPerPeriod  int32     `json:"sessionsPerPeriod"`
	PriceCents         int32     `json:"priceCents"`
	Currency           string    `json:"currency"`
	CurrentPeriodStart time.Time `json:"currentPeriodStart"`
	CurrentPeriodEnd   time.Time `json:"currentPeriodEnd"`
}

// ModelState is what the booking flow needs to offer the purchase models.
type ModelState struct {
	SubscriptionRemaining  int    `json:"subscriptionRemaining"`
	PackageRemaining       int    `json:"packageRemaining"`
	CreditSource           any    `json:"creditSource"`
	SinglePriceCents       int64  `json:"singlePriceCents"`
	PackageUnitPriceCents  int64  `json:"packageUnitPriceCents"`
	PackageTotalCents      int64  `json:"packageTotalCents"`
	SessionsPerPackage     int    `json:"sessionsPerPackage"`
	PackageValidityDays    int    `json:"packageValidityDays"`
	SubscriptionPriceCents int64  `json:"subscriptionPriceCents"`
	SessionsPerPeriod      int    `json:"sessionsPerPeriod"`
	Currency               string `json:"currency"`
	DeliveredSessions      int    `json:"deliveredSessions"`
	PlanReady              bool   `json:"planReady"`
	AutoRenewOptIn         bool   `json:"autoRenewOptIn"`
	HasSubscription        bool   `json:"hasSubscription"`
}

// UsedRemaining is the balance of the active plan.
type UsedRemaining struct {
	Used      int `json:"used"`
	Remaining int `json:"remaining"`
}

// AutoRenewState is the client's stored consent.
type AutoRenewState struct {
	OptedIn     bool       `json:"optedIn"`
	ActivatedAt *time.Time `json:"activatedAt"`
}

// State is GET /billing.
type State struct {
	Subscription *SubscriptionView `json:"subscription"`
	Credits      *UsedRemaining    `json:"credits"`
	Packages     PackageCredits    `json:"packages"`
	AutoRenew    AutoRenewState    `json:"autoRenew"`
	Model        *ModelState       `json:"model"`
	Gateways     GatewayList       `json:"gateways"`
}

// State reads the caller's credits, plan, and purchase model.
func (s *Service) State(ctx context.Context, userID uuid.UUID) (State, error) {
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return State{}, err
	}
	now := s.now()
	var out State
	credits, err := s.subscriptionCredits(ctx, client.ID)
	if err != nil {
		return State{}, err
	}
	if credits != nil {
		out.Credits = &UsedRemaining{Used: credits.Used, Remaining: credits.Remaining}
	}
	sub, err := s.clientSubscription(ctx, client.ID)
	if err != nil {
		return State{}, err
	}
	if sub != nil {
		out.Subscription = &SubscriptionView{
			ID: sub.ID.String(), Plan: sub.Plan, Status: sub.Status, SessionsPerPeriod: sub.SessionsPerPeriod,
			PriceCents: sub.PriceCents, Currency: sub.Currency, CurrentPeriodStart: sub.CurrentPeriodStart, CurrentPeriodEnd: sub.CurrentPeriodEnd,
		}
	}
	if out.Packages, err = s.packageCredits(ctx, client.ID, now); err != nil {
		return State{}, err
	}
	out.AutoRenew = AutoRenewState{OptedIn: client.AutoRenewOptIn, ActivatedAt: client.AutoSubscriptionActivatedAt}
	if out.Gateways, err = s.Gateways(ctx); err != nil {
		return State{}, err
	}
	if client.SelectedTherapistID == nil {
		return out, nil
	}
	var t model.TherapistProfile
	err = s.db.WithContext(ctx).Where("id = ? AND vetting_status = ?", *client.SelectedTherapistID, "approved").Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return out, nil
	}
	if err != nil {
		return State{}, s.store("state_therapist", err)
	}
	delivered, err := s.deliveredSessions(ctx, client.ID, now)
	if err != nil {
		return State{}, err
	}
	carePlan := s.ActiveCarePlan(ctx)
	activePkg := s.ActivePackage(ctx)
	singlePlan := s.ActiveSingleSession(ctx)
	rate := int64(singlePlan.PriceCents)
	if rate <= 0 {
		rate = int64(t.SessionPriceCents)
	}
	if rate <= 0 {
		rate = payments.ListSessionPriceCents
	}
	tiers := pricing.Tiers(ctx, s.db)
	single, e1 := tiers.Apply(rate, client.BudgetTier)
	unit, e2 := tiers.PackageSessionPrice(rate, client.BudgetTier, int64(activePkg.DiscountBps))
	total := unit * int64(activePkg.SessionsCount)
	plan, e4 := tiers.Apply(int64(carePlan.PriceCents), client.BudgetTier)
	if err := errors.Join(e1, e2, e4); err != nil {
		return State{}, s.store("state_prices", err)
	}
	m := &ModelState{
		PackageRemaining: out.Packages.Remaining, SinglePriceCents: single, PackageUnitPriceCents: unit, PackageTotalCents: total,
		SessionsPerPackage: int(activePkg.SessionsCount), PackageValidityDays: int(activePkg.ValidityDays),
		SubscriptionPriceCents: plan, SessionsPerPeriod: int(carePlan.SessionsCount), Currency: t.Currency,
		DeliveredSessions: delivered, PlanReady: payments.HasCompletedFullPackage(delivered),
		AutoRenewOptIn: client.AutoRenewOptIn, HasSubscription: sub != nil,
	}
	if credits != nil {
		m.SubscriptionRemaining = credits.Remaining
	}
	switch {
	case m.SubscriptionRemaining > 0:
		m.CreditSource = "subscription"
	case m.PackageRemaining > 0:
		m.CreditSource = "package"
	}
	out.Model = m
	return out, nil
}

// Checkout is a started checkout: where to send the client and which gateway.
type Checkout struct {
	URL     string
	Gateway string
}

// subscriptionGateway resolves a gateway that can bill the Care plan. A
// switched-on gateway with no credentials, on a dev machine, is not_configured.
func (s *Service) subscriptionGateway(ctx context.Context, requested string) (billing.SubscriptionGateway, error) {
	gw, err := s.registry.Resolve(ctx, requested)
	switch {
	case errors.Is(err, billing.ErrGatewayUnavailable):
		return nil, billing.ErrGatewayUnavailable
	case err != nil:
		return nil, s.store("subscription_gateway", err)
	}
	if gw.ID() == billing.GatewayDev {
		return nil, ErrNotConfigured
	}
	sg, ok := gw.(billing.SubscriptionGateway)
	if !ok {
		return nil, billing.ErrGatewayUnavailable
	}
	return sg, nil
}

// StartSubscription starts the Care plan checkout. The plan row is created by
// the webhook once the provider reports it, never here.
func (s *Service) StartSubscription(ctx context.Context, userID uuid.UUID, gateway, loc string) (Checkout, error) {
	if gateway != "" && !validate.OneOf(gateway, []string{billing.GatewayStripe, billing.GatewayPayPal, billing.GatewayManual}) {
		return Checkout{}, ErrInvalid
	}
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return Checkout{}, err
	}
	existing, err := s.clientSubscription(ctx, client.ID)
	if err != nil {
		return Checkout{}, err
	}
	if existing != nil {
		return Checkout{}, ErrAlreadySubscribed
	}
	sg, err := s.subscriptionGateway(ctx, gateway)
	if err != nil {
		return Checkout{}, err
	}
	email, err := s.emailOf(ctx, userID)
	if err != nil {
		return Checkout{}, err
	}
	carePlan := s.ActiveCarePlan(ctx)
	price, err := pricing.Tiers(ctx, s.db).Apply(int64(carePlan.PriceCents), client.BudgetTier)
	if err != nil {
		return Checkout{}, s.store("subscription_price", err)
	}
	var stripePriceID string
	if client.BudgetTier == "standard" && carePlan.StripePriceID != nil {
		stripePriceID = *carePlan.StripePriceID
	}
	res, err := sg.CreateSubscriptionCheckout(ctx, billing.SubscriptionCheckout{
		ClientID: client.ID.String(), ClientEmail: email, CustomerID: deref(client.StripeCustomerID),
		PriceCents: price, PriceID: stripePriceID, Currency: carePlan.Currency, Description: fmt.Sprintf("RONAS Care - %d sessions / month", carePlan.SessionsCount),
		Locale: locale(loc), SuccessURL: s.url(loc, "/dashboard?subscribed=1"), CancelURL: s.url(loc, "/plans"),
	})
	if err != nil {
		if errors.Is(err, billing.ErrGatewayUnavailable) {
			return Checkout{}, err
		}
		return Checkout{}, ErrPaymentFailed
	}
	s.saveCustomer(ctx, client, res.CustomerID)
	return Checkout{URL: res.CheckoutURL, Gateway: sg.ID()}, nil
}

func planDescription() string {
	return fmt.Sprintf("RONAS Care - %d sessions / month", payments.CarePlan.SessionsPerPeriod)
}

func (s *Service) saveCustomer(ctx context.Context, client model.ClientProfile, id string) {
	if id == "" || client.StripeCustomerID != nil {
		return
	}
	if err := s.db.WithContext(ctx).Model(&model.ClientProfile{}).Where("id = ? AND stripe_customer_id IS NULL", client.ID).
		Updates(map[string]any{"stripe_customer_id": id, "updated_at": s.now()}).Error; err != nil {
		_ = s.store("customer_store", err)
	}
}

// MonthlyPlanRequest is POST /billing/monthly-plan.
type MonthlyPlanRequest struct {
	StartsAtMs int64
	Format     *string
	Gateway    string
	Locale     string
}

// MonthlyPlanResult is either a reservation or a started checkout.
type MonthlyPlanResult struct {
	Reserved int
	Skipped  int
	Checkout *Checkout
}

// StartMonthlyPlan subscribes the client and reserves the chosen weekday and
// time for the plan's weeks. With credits left it reserves against them. With no
// payment provider it reserves the series unpaid, as a single booking confirms.
// Otherwise it starts a subscription checkout; the webhook reserves the series
// once the plan is active, so nothing is held before the plan is paid for.
func (s *Service) StartMonthlyPlan(ctx context.Context, userID uuid.UUID, req MonthlyPlanRequest) (MonthlyPlanResult, error) {
	format := "video"
	if req.Format != nil {
		if !validate.OneOf(*req.Format, []string{"video", "audio", "chat"}) {
			return MonthlyPlanResult{}, ErrInvalid
		}
		format = *req.Format
	}
	if req.StartsAtMs <= 0 || (req.Gateway != "" && !validate.OneOf(req.Gateway, []string{billing.GatewayStripe, billing.GatewayPayPal, billing.GatewayManual})) {
		return MonthlyPlanResult{}, ErrInvalid
	}
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return MonthlyPlanResult{}, err
	}
	if client.SelectedTherapistID == nil {
		return MonthlyPlanResult{}, ErrNoTherapist
	}
	if s.series == nil {
		return MonthlyPlanResult{}, s.store("series_unbound", errors.New("no series"))
	}
	reserve := func(sub *uuid.UUID, limit int, gateway string) (MonthlyPlanResult, error) {
		res, err := s.series.FulfillRecurring(ctx, bookings.FulfillRequest{
			ClientID: client.ID, TherapistID: *client.SelectedTherapistID, FirstStartsAtMs: req.StartsAtMs,
			Format: format, SubscriptionID: sub, Limit: limit, Gateway: gateway,
		})
		if err != nil {
			if errors.Is(err, bookings.ErrInvalid) {
				return MonthlyPlanResult{}, ErrInvalid
			}
			return MonthlyPlanResult{}, ErrStore
		}
		if len(res.BookingIDs) == 0 {
			return MonthlyPlanResult{}, ErrSlotTaken
		}
		return MonthlyPlanResult{Reserved: len(res.BookingIDs), Skipped: res.Skipped}, nil
	}

	credits, err := s.subscriptionCredits(ctx, client.ID)
	if err != nil {
		return MonthlyPlanResult{}, err
	}
	if credits != nil {
		if credits.Remaining < 1 {
			return MonthlyPlanResult{}, ErrNoCredits
		}
		id := credits.Subscription.ID
		return reserve(&id, credits.Remaining, "")
	}

	gw, err := s.registry.Resolve(ctx, req.Gateway)
	switch {
	case errors.Is(err, billing.ErrGatewayUnavailable):
		return MonthlyPlanResult{}, billing.ErrGatewayUnavailable
	case err != nil:
		return MonthlyPlanResult{}, s.store("monthly_gateway", err)
	}
	carePlan := s.ActiveCarePlan(ctx)
	if billing.ChargesNothing(gw.ID()) {
		if gw.ID() == billing.GatewayManual {
			// Every session of the series waits for the transfer, so the whole
			// series must fit the unpaid allowance (bookings.MaxUnpaidTransfers).
			now := s.now()
			if time.UnixMilli(req.StartsAtMs).Before(now.Add(bookings.TransferLeadTime)) {
				return MonthlyPlanResult{}, bookings.ErrTransferTooSoon
			}
			unpaid, err := bookings.UnpaidTransfers(ctx, s.db, client.ID, now)
			if err != nil {
				return MonthlyPlanResult{}, s.store("unpaid_transfers", err)
			}
			if unpaid+int(carePlan.SessionsCount) > bookings.MaxUnpaidTransfers {
				return MonthlyPlanResult{}, bookings.ErrUnpaidLimit
			}
		}
		return reserve(nil, int(carePlan.SessionsCount), gw.ID())
	}
	sg, ok := gw.(billing.SubscriptionGateway)
	if !ok {
		return MonthlyPlanResult{}, billing.ErrGatewayUnavailable
	}
	email, err := s.emailOf(ctx, userID)
	if err != nil {
		return MonthlyPlanResult{}, err
	}
	price, err := pricing.Tiers(ctx, s.db).Apply(int64(carePlan.PriceCents), client.BudgetTier)
	if err != nil {
		return MonthlyPlanResult{}, s.store("monthly_price", err)
	}
	var stripePriceID string
	if client.BudgetTier == "standard" && carePlan.StripePriceID != nil {
		stripePriceID = *carePlan.StripePriceID
	}
	res, err := sg.CreateSubscriptionCheckout(ctx, billing.SubscriptionCheckout{
		ClientID: client.ID.String(), ClientEmail: email, CustomerID: deref(client.StripeCustomerID),
		PriceCents: price, PriceID: stripePriceID, Currency: carePlan.Currency, Description: fmt.Sprintf("RONAS Care - %d sessions / month", carePlan.SessionsCount),
		Recurring: &billing.Recurring{TherapistID: client.SelectedTherapistID.String(), StartsAtMs: req.StartsAtMs, Format: format},
		Locale:    locale(req.Locale), SuccessURL: s.url(req.Locale, "/dashboard?subscribed=1"),
		// Back to the booking page with the plan, slot and format intact.
		CancelURL: s.url(req.Locale, fmt.Sprintf("/book?plan=monthly&slot=%d&format=%s", req.StartsAtMs, url.QueryEscape(format))),
	})
	if err != nil {
		if errors.Is(err, billing.ErrGatewayUnavailable) {
			return MonthlyPlanResult{}, err
		}
		return MonthlyPlanResult{}, ErrPaymentFailed
	}
	s.saveCustomer(ctx, client, res.CustomerID)
	return MonthlyPlanResult{Checkout: &Checkout{URL: res.CheckoutURL, Gateway: sg.ID()}}, nil
}

// Portal returns where a client manages their plan: Stripe's billing portal, or
// PayPal's automatic-payments page when the plan bills through PayPal.
func (s *Service) Portal(ctx context.Context, userID uuid.UUID, loc string) (Checkout, error) {
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return Checkout{}, err
	}
	sub, err := s.clientSubscription(ctx, client.ID)
	if err != nil {
		return Checkout{}, err
	}
	provider := billing.GatewayStripe
	if sub != nil && sub.Provider == billing.GatewayPayPal {
		provider = billing.GatewayPayPal
	}
	if provider == billing.GatewayStripe && client.StripeCustomerID == nil {
		return Checkout{}, ErrNoCustomer
	}
	gw, ok := s.registry.Get(provider)
	portal, isPortal := gw.(billing.PortalGateway)
	if !ok || !isPortal || !gw.Enabled(ctx) {
		if provider == billing.GatewayStripe {
			return Checkout{}, ErrNotConfigured
		}
		return Checkout{}, billing.ErrGatewayUnavailable
	}
	subID := ""
	if sub != nil {
		subID = deref(sub.PayPalSubscriptionID)
	}
	u, err := portal.PortalURL(ctx, billing.PortalRequest{
		CustomerID: deref(client.StripeCustomerID), SubscriptionID: subID, ReturnURL: s.url(loc, "/dashboard"),
	})
	if err != nil {
		return Checkout{}, ErrPaymentFailed
	}
	return Checkout{URL: u, Gateway: provider}, nil
}

// StartPayoutOnboarding starts Stripe Connect onboarding for a therapist. The
// account is created on first use; payouts switch on only from account.updated.
func (s *Service) StartPayoutOnboarding(ctx context.Context, userID uuid.UUID, loc string) (Checkout, error) {
	var t model.TherapistProfile
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Checkout{}, ErrNoProfile
	}
	if err != nil {
		return Checkout{}, s.store("onboarding_profile", err)
	}
	gw, ok := s.registry.Get(billing.GatewayStripe)
	connect, isConnect := gw.(billing.ConnectGateway)
	if !ok || !isConnect || !gw.Enabled(ctx) {
		return Checkout{}, ErrNotConfigured
	}
	email, err := s.emailOf(ctx, userID)
	if err != nil {
		return Checkout{}, err
	}
	account, link, err := connect.OnboardingURL(ctx, billing.ConnectRequest{
		AccountID: deref(t.StripeAccountID), Email: email, TherapistID: t.ID.String(),
		RefreshURL: s.url(loc, "/dashboard?payouts=retry"), ReturnURL: s.url(loc, "/dashboard?payouts=done"),
	})
	if account != "" && t.StripeAccountID == nil {
		if serr := s.db.WithContext(ctx).Model(&model.TherapistProfile{}).Where("id = ? AND stripe_account_id IS NULL", t.ID).
			Updates(map[string]any{"stripe_account_id": account, "updated_at": s.now()}).Error; serr != nil {
			return Checkout{}, s.store("onboarding_store", serr)
		}
	}
	if err != nil {
		return Checkout{}, ErrPaymentFailed
	}
	return Checkout{URL: link, Gateway: billing.GatewayStripe}, nil
}
