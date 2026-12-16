package stripegw

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ronas/api/internal/billing"
	stripe "github.com/stripe/stripe-go/v86"
	"github.com/stripe/stripe-go/v86/webhook"
)

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

// ParseWebhook verifies the signature on the raw body and only then parses it.
// The body is never logged and never echoed.
func (g *Gateway) ParseWebhook(ctx context.Context, headers http.Header, raw []byte) (billing.Event, error) {
	creds, err := g.creds.Stripe(ctx)
	if err != nil || creds.SecretKey == "" || creds.WebhookSecret == "" {
		return billing.Event{}, billing.ErrNotConfigured
	}
	sig := headers.Get("Stripe-Signature")
	if sig == "" {
		return billing.Event{}, billing.ErrMissingSignature
	}
	ev, err := webhook.ConstructEventWithOptions(raw, sig, creds.WebhookSecret, webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil {
		return billing.Event{}, billing.ErrInvalidSignature
	}
	out := billing.Event{Provider: billing.GatewayStripe, ID: ev.ID, Type: string(ev.Type), Kind: billing.EventIgnored}
	switch ev.Type {
	case stripe.EventTypeCheckoutSessionCompleted, stripe.EventTypeCheckoutSessionAsyncPaymentSucceeded:
		var s stripe.CheckoutSession
		if err := json.Unmarshal(ev.Data.Raw, &s); err != nil {
			return out, nil
		}
		// A delayed method (a bank debit, a voucher) completes the session
		// before any money arrives: payment_status is "unpaid" until
		// checkout.session.async_payment_succeeded, which is the paid event.
		if s.PaymentStatus == stripe.CheckoutSessionPaymentStatusUnpaid {
			return out, nil
		}
		out.Kind = billing.EventPaid
		out.BookingID, out.PackageID, out.GroupMembershipID = s.Metadata["bookingId"], s.Metadata["packageId"], s.Metadata["groupMembershipId"]
		out.ProviderRef = s.ID
		if s.PaymentIntent != nil {
			out.PaymentRef = s.PaymentIntent.ID
		}
		out.AmountCents, out.Currency = s.AmountTotal, strings.ToUpper(string(s.Currency))
		if s.Mode == stripe.CheckoutSessionModeSubscription && s.Subscription != nil {
			cl, _, err := g.client(ctx)
			if err != nil {
				return out, err
			}
			sub, err := cl.V1Subscriptions.Retrieve(ctx, s.Subscription.ID, nil)
			if err != nil {
				return out, ErrRequest
			}
			if state := subscriptionState(sub); state != nil {
				state.Recurring = recurringFrom(sub.Metadata)
				out.Subscription = state
			}
		}
	case stripe.EventTypeCheckoutSessionExpired:
		var s stripe.CheckoutSession
		if err := json.Unmarshal(ev.Data.Raw, &s); err != nil {
			return out, nil
		}
		out.Kind = billing.EventExpired
		out.BookingID, out.PackageID, out.GroupMembershipID = s.Metadata["bookingId"], s.Metadata["packageId"], s.Metadata["groupMembershipId"]
		out.ProviderRef = s.ID
	case stripe.EventTypeCustomerSubscriptionCreated, stripe.EventTypeCustomerSubscriptionUpdated, stripe.EventTypeCustomerSubscriptionDeleted:
		var sub stripe.Subscription
		if err := json.Unmarshal(ev.Data.Raw, &sub); err != nil {
			return out, nil
		}
		if state := subscriptionState(&sub); state != nil {
			out.Kind, out.Subscription = billing.EventSubscription, state
		}
	case stripe.EventTypeChargeRefunded:
		var ch stripe.Charge
		if err := json.Unmarshal(ev.Data.Raw, &ch); err != nil || ch.PaymentIntent == nil {
			return out, nil
		}
		out.Kind, out.Reversal, out.PaymentRef = billing.EventReversed, billing.ReversalRefund, ch.PaymentIntent.ID
		out.AmountCents, out.Currency, out.RefundedInFull = ch.AmountRefunded, strings.ToUpper(string(ch.Currency)), ch.Refunded
	case stripe.EventTypeChargeDisputeCreated, stripe.EventTypeChargeDisputeClosed:
		var d stripe.Dispute
		if err := json.Unmarshal(ev.Data.Raw, &d); err != nil || d.PaymentIntent == nil {
			return out, nil
		}
		out.Kind, out.PaymentRef = billing.EventReversed, d.PaymentIntent.ID
		out.AmountCents, out.Currency = d.Amount, strings.ToUpper(string(d.Currency))
		switch {
		case ev.Type == stripe.EventTypeChargeDisputeCreated:
			out.Reversal = billing.ReversalDispute
		case d.Status == stripe.DisputeStatusWon:
			out.Reversal = billing.ReversalDisputeWon
		case d.Status == stripe.DisputeStatusLost:
			out.Reversal = billing.ReversalDisputeLost
		default:
			out.Kind = billing.EventIgnored
		}
	case stripe.EventTypeAccountUpdated:
		var a stripe.Account
		if err := json.Unmarshal(ev.Data.Raw, &a); err != nil {
			return out, nil
		}
		out.Kind, out.AccountID = billing.EventAccount, a.ID
		out.PayoutsEnabled = a.PayoutsEnabled && a.ChargesEnabled
	}
	return out, nil
}

func recurringFrom(meta map[string]string) *billing.Recurring {
	therapist := meta["recurringTherapistId"]
	ms, err := strconv.ParseInt(meta["recurringStartsAtMs"], 10, 64)
	if therapist == "" || err != nil || ms <= 0 {
		return nil
	}
	format := meta["recurringFormat"]
	if format != "audio" && format != "chat" {
		format = "video"
	}
	return &billing.Recurring{TherapistID: therapist, StartsAtMs: ms, Format: format}
}

// subscriptionState maps a Stripe subscription. It returns nil when the plan is
// not ours (no clientProfileId) or has no billing period yet.
func subscriptionState(sub *stripe.Subscription) *billing.SubscriptionState {
	clientID := sub.Metadata["clientProfileId"]
	if clientID == "" || sub.Items == nil || len(sub.Items.Data) == 0 {
		return nil
	}
	item := sub.Items.Data[0]
	if item.CurrentPeriodStart == 0 || item.CurrentPeriodEnd == 0 {
		return nil
	}
	state := &billing.SubscriptionState{
		Provider: billing.GatewayStripe, ExternalID: sub.ID, ClientProfileID: clientID,
		Status:      mapStatus(sub.Status),
		PeriodStart: time.Unix(item.CurrentPeriodStart, 0).UTC(), PeriodEnd: time.Unix(item.CurrentPeriodEnd, 0).UTC(),
	}
	if sub.Customer != nil {
		state.CustomerID = sub.Customer.ID
	}
	if item.Price != nil {
		state.PriceCents, state.Currency = item.Price.UnitAmount, strings.ToUpper(string(item.Price.Currency))
	}
	return state
}

func mapStatus(s stripe.SubscriptionStatus) string {
	switch s {
	case stripe.SubscriptionStatusActive, stripe.SubscriptionStatusTrialing:
		return "active"
	case stripe.SubscriptionStatusPastDue, stripe.SubscriptionStatusUnpaid:
		return "past_due"
	case stripe.SubscriptionStatusCanceled, stripe.SubscriptionStatusIncompleteExpired:
		return "canceled"
	}
	return "incomplete"
}
