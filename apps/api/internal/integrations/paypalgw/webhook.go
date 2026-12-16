package paypalgw

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ronas/api/internal/billing"
)

type priceInfo struct {
	cents    int64
	currency string
}

type webhookEnvelope struct {
	ID         string          `json:"id"`
	EventType  string          `json:"event_type"`
	CreateTime string          `json:"create_time"`
	Resource   json.RawMessage `json:"resource"`
}

// verify asks PayPal to check the transmission against the webhook id. The raw
// body is spliced in byte for byte: PayPal checks a CRC of the exact payload, so
// it is never decoded and re-encoded first. Nothing in the body is acted on
// before this returns true.
func (g *Gateway) verify(ctx context.Context, c billing.PayPalCredentials, h http.Header, raw []byte) (bool, error) {
	webhookID, err := json.Marshal(c.WebhookID)
	if err != nil {
		return false, ErrRequest
	}
	field := func(name string) []byte {
		b, _ := json.Marshal(h.Get(name))
		return b
	}
	var buf bytes.Buffer
	buf.WriteString(`{"auth_algo":`)
	buf.Write(field("Paypal-Auth-Algo"))
	buf.WriteString(`,"cert_url":`)
	buf.Write(field("Paypal-Cert-Url"))
	buf.WriteString(`,"transmission_id":`)
	buf.Write(field("Paypal-Transmission-Id"))
	buf.WriteString(`,"transmission_sig":`)
	buf.Write(field("Paypal-Transmission-Sig"))
	buf.WriteString(`,"transmission_time":`)
	buf.Write(field("Paypal-Transmission-Time"))
	buf.WriteString(`,"webhook_id":`)
	buf.Write(webhookID)
	buf.WriteString(`,"webhook_event":`)
	buf.Write(raw)
	buf.WriteString(`}`)
	var out struct {
		Status string `json:"verification_status"`
	}
	if _, err := g.callRaw(ctx, c, http.MethodPost, "/v1/notifications/verify-webhook-signature", buf.Bytes(), "", &out); err != nil {
		return false, ErrRequest
	}
	return out.Status == "SUCCESS", nil
}

// ParseWebhook verifies the transmission with the webhook id, then maps the event.
func (g *Gateway) ParseWebhook(ctx context.Context, headers http.Header, raw []byte) (billing.Event, error) {
	c, err := g.creds.PayPal(ctx)
	if err != nil || c.ClientID == "" || c.ClientSecret == "" || c.WebhookID == "" {
		return billing.Event{}, billing.ErrNotConfigured
	}
	for _, name := range []string{"Paypal-Auth-Algo", "Paypal-Cert-Url", "Paypal-Transmission-Id", "Paypal-Transmission-Sig", "Paypal-Transmission-Time"} {
		if headers.Get(name) == "" {
			return billing.Event{}, billing.ErrMissingSignature
		}
	}
	ok, err := g.verify(ctx, c, headers, raw)
	if err != nil {
		return billing.Event{}, err
	}
	if !ok {
		return billing.Event{}, billing.ErrInvalidSignature
	}
	var env webhookEnvelope
	if json.Unmarshal(raw, &env) != nil || env.ID == "" {
		return billing.Event{}, billing.ErrInvalidSignature
	}
	out := billing.Event{Provider: billing.GatewayPayPal, ID: env.ID, Type: env.EventType, Kind: billing.EventIgnored}
	switch env.EventType {
	case "CHECKOUT.ORDER.APPROVED":
		var r struct {
			ID    string `json:"id"`
			Units []struct {
				CustomID string `json:"custom_id"`
			} `json:"purchase_units"`
		}
		if json.Unmarshal(env.Resource, &r) != nil || r.ID == "" || len(r.Units) == 0 {
			return out, nil
		}
		ref := parseOwnerRef(r.Units[0].CustomID)
		if ref["b"] == "" && ref["g"] == "" {
			return out, nil
		}
		out.Kind, out.ProviderRef = billing.EventApproved, r.ID
		out.BookingID, out.PackageID, out.GroupMembershipID = ref["b"], ref["p"], ref["g"]
	case "PAYMENT.CAPTURE.COMPLETED":
		var r struct {
			ID       string `json:"id"`
			CustomID string `json:"custom_id"`
			Amount   amount `json:"amount"`
			Status   string `json:"status"`
			Extra    struct {
				Related struct {
					OrderID string `json:"order_id"`
				} `json:"related_ids"`
			} `json:"supplementary_data"`
		}
		if json.Unmarshal(env.Resource, &r) != nil || r.ID == "" {
			return out, nil
		}
		ref := parseOwnerRef(r.CustomID)
		if ref["b"] == "" && ref["g"] == "" {
			return out, nil
		}
		cents, err := FromDecimal(r.Amount.Value)
		if err != nil {
			return out, ErrBadAmount
		}
		out.Kind, out.PaymentRef, out.ProviderRef = billing.EventPaid, r.ID, r.Extra.Related.OrderID
		out.BookingID, out.PackageID, out.GroupMembershipID = ref["b"], ref["p"], ref["g"]
		out.AmountCents, out.Currency = cents, strings.ToUpper(r.Amount.CurrencyCode)
	case "BILLING.SUBSCRIPTION.ACTIVATED", "BILLING.SUBSCRIPTION.UPDATED", "BILLING.SUBSCRIPTION.RE-ACTIVATED",
		"BILLING.SUBSCRIPTION.SUSPENDED", "BILLING.SUBSCRIPTION.CANCELLED", "BILLING.SUBSCRIPTION.EXPIRED",
		"BILLING.SUBSCRIPTION.PAYMENT.FAILED":
		state, err := g.subscriptionFromResource(ctx, c, env.Resource, env.CreateTime)
		if err != nil {
			return out, err
		}
		if state != nil {
			// The weekly series is reserved once, when the plan first activates.
			if env.EventType != "BILLING.SUBSCRIPTION.ACTIVATED" {
				state.Recurring = nil
			}
			out.Kind, out.Subscription = billing.EventSubscription, state
		}
	case "PAYMENT.CAPTURE.REFUNDED", "PAYMENT.CAPTURE.REVERSED":
		// The resource is the refund; its "up" link names the capture.
		var r struct {
			Amount amount `json:"amount"`
			Links  []struct {
				Href string `json:"href"`
				Rel  string `json:"rel"`
			} `json:"links"`
		}
		if json.Unmarshal(env.Resource, &r) != nil {
			return out, nil
		}
		capture := ""
		for _, l := range r.Links {
			if l.Rel == "up" && strings.Contains(l.Href, "/captures/") {
				capture = l.Href[strings.LastIndex(l.Href, "/")+1:]
			}
		}
		if capture == "" {
			return out, nil
		}
		cents, err := FromDecimal(r.Amount.Value)
		if err != nil {
			return out, ErrBadAmount
		}
		out.Kind, out.Reversal, out.PaymentRef = billing.EventReversed, billing.ReversalRefund, capture
		out.AmountCents, out.Currency = cents, strings.ToUpper(r.Amount.CurrencyCode)
	case "CUSTOMER.DISPUTE.CREATED", "CUSTOMER.DISPUTE.RESOLVED":
		var r struct {
			Transactions []struct {
				SellerTransactionID string `json:"seller_transaction_id"`
			} `json:"disputed_transactions"`
			Amount  amount `json:"dispute_amount"`
			Outcome struct {
				Code string `json:"outcome_code"`
			} `json:"dispute_outcome"`
		}
		if json.Unmarshal(env.Resource, &r) != nil || len(r.Transactions) == 0 || r.Transactions[0].SellerTransactionID == "" {
			return out, nil
		}
		out.Kind, out.PaymentRef = billing.EventReversed, r.Transactions[0].SellerTransactionID
		if cents, err := FromDecimal(r.Amount.Value); err == nil {
			out.AmountCents, out.Currency = cents, strings.ToUpper(r.Amount.CurrencyCode)
		}
		switch {
		case env.EventType == "CUSTOMER.DISPUTE.CREATED":
			out.Reversal = billing.ReversalDispute
		case r.Outcome.Code == "RESOLVED_BUYER_FAVOUR" || r.Outcome.Code == "RESOLVED_WITH_PAYOUT" || r.Outcome.Code == "ACCEPTED":
			out.Reversal = billing.ReversalDisputeLost
		case r.Outcome.Code != "":
			out.Reversal = billing.ReversalDisputeWon
		default:
			out.Kind = billing.EventIgnored
		}
	case "PAYMENT.SALE.COMPLETED":
		// A renewal charge. The sale names its subscription but not the new
		// period, so the subscription is read back.
		var r struct {
			BillingAgreementID string `json:"billing_agreement_id"`
		}
		if json.Unmarshal(env.Resource, &r) != nil || r.BillingAgreementID == "" {
			return out, nil
		}
		var sub json.RawMessage
		if _, err := g.callRaw(ctx, c, http.MethodGet, "/v1/billing/subscriptions/"+r.BillingAgreementID, nil, "", &sub); err != nil {
			return out, ErrRequest
		}
		state, err := g.subscriptionFromResource(ctx, c, sub, env.CreateTime)
		if err != nil {
			return out, err
		}
		if state != nil {
			state.Recurring = nil
			out.Kind, out.Subscription = billing.EventSubscription, state
		}
	}
	return out, nil
}

// subscriptionFromResource maps a PayPal subscription. nil means not ours.
func (g *Gateway) subscriptionFromResource(ctx context.Context, c billing.PayPalCredentials, resource json.RawMessage, eventTime string) (*billing.SubscriptionState, error) {
	var r struct {
		ID         string `json:"id"`
		Status     string `json:"status"`
		PlanID     string `json:"plan_id"`
		CustomID   string `json:"custom_id"`
		StartTime  string `json:"start_time"`
		StatusTime string `json:"status_update_time"`
		Subscriber struct {
			PayerID string `json:"payer_id"`
		} `json:"subscriber"`
		Billing struct {
			Next string `json:"next_billing_time"`
			Last struct {
				Time string `json:"time"`
			} `json:"last_payment"`
		} `json:"billing_info"`
	}
	if json.Unmarshal(resource, &r) != nil || r.ID == "" {
		return nil, nil
	}
	ref := parseOwnerRef(r.CustomID)
	if ref["c"] == "" || r.PlanID == "" {
		return nil, nil
	}
	price, err := g.planPrice(ctx, c, r.PlanID)
	if err != nil {
		return nil, err
	}
	start := firstTime(r.Billing.Last.Time, r.StartTime, r.StatusTime, eventTime)
	end := firstTime(r.Billing.Next)
	if start.IsZero() {
		start = g.now()
	}
	if end.IsZero() || !end.After(start) {
		end = start.AddDate(0, 1, 0)
	}
	state := &billing.SubscriptionState{
		Provider: billing.GatewayPayPal, ExternalID: r.ID, CustomerID: r.Subscriber.PayerID,
		ClientProfileID: ref["c"], Status: mapStatus(r.Status),
		PriceCents: price.cents, Currency: price.currency, PeriodStart: start, PeriodEnd: end,
	}
	if ms, err := strconv.ParseInt(ref["s"], 10, 64); err == nil && ms > 0 && ref["t"] != "" {
		format := ref["f"]
		if format != "audio" && format != "chat" {
			format = "video"
		}
		state.Recurring = &billing.Recurring{TherapistID: ref["t"], StartsAtMs: ms, Format: format}
	}
	return state, nil
}

func firstTime(values ...string) time.Time {
	for _, v := range values {
		if v == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func mapStatus(s string) string {
	switch s {
	case "ACTIVE":
		return "active"
	case "SUSPENDED":
		return "past_due"
	case "CANCELLED", "EXPIRED":
		return "canceled"
	}
	return "incomplete"
}

// planPrice reads a plan's fixed price. The value is parsed as exact cents and
// rejected otherwise. Plans never change after creation, so it is cached.
func (g *Gateway) planPrice(ctx context.Context, c billing.PayPalCredentials, planID string) (priceInfo, error) {
	if v, ok := g.prices.Load(planID); ok {
		return v.(priceInfo), nil
	}
	var p struct {
		Cycles []struct {
			Tenure string `json:"tenure_type"`
			Scheme struct {
				Fixed amount `json:"fixed_price"`
			} `json:"pricing_scheme"`
		} `json:"billing_cycles"`
	}
	if _, err := g.callRaw(ctx, c, http.MethodGet, "/v1/billing/plans/"+planID, nil, "", &p); err != nil {
		return priceInfo{}, ErrRequest
	}
	for _, cycle := range p.Cycles {
		if cycle.Tenure != "REGULAR" {
			continue
		}
		cents, err := FromDecimal(cycle.Scheme.Fixed.Value)
		if err != nil {
			return priceInfo{}, ErrBadAmount
		}
		info := priceInfo{cents: cents, currency: strings.ToUpper(cycle.Scheme.Fixed.CurrencyCode)}
		g.prices.Store(planID, info)
		return info, nil
	}
	return priceInfo{}, ErrRequest
}
