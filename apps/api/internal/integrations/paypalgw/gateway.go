package paypalgw

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/ronas/api/internal/billing"
)

// ownerRef is what an order or subscription carries so the webhook can find its
// rows. It holds ids only, never a name, email, or anything from the record.
// Orders use b= (booking), p= (package), g= (group seat); subscriptions use
// c= (client profile) and, for a monthly plan, t=, s=, f= (the chosen series).
func ownerRef(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			parts = append(parts, pairs[i]+"="+pairs[i+1])
		}
	}
	return strings.Join(parts, ";")
}

func parseOwnerRef(s string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(s, ";") {
		if k, v, ok := strings.Cut(part, "="); ok {
			out[k] = v
		}
	}
	return out
}

type amount struct {
	CurrencyCode string `json:"currency_code"`
	Value        string `json:"value"`
}

// CreateCheckout starts an Orders v2 order for a session, a package, or a
// group seat. The buyer is sent to the returned approval link; the API captures
// the order when PayPal reports it approved. A PayPal charge never rides a
// destination: the therapist's share is recorded as owed, not sent.
func (g *Gateway) CreateCheckout(ctx context.Context, in billing.Checkout) (billing.CheckoutResult, error) {
	value, err := ToDecimal(in.AmountCents)
	if err != nil {
		return billing.CheckoutResult{}, err
	}
	custom := ownerRef("b", in.BookingID, "p", in.PackageID, "g", in.GroupMembershipID)
	ref := in.BookingID
	if ref == "" {
		ref = in.GroupMembershipID
	}
	body := map[string]any{
		"intent": "CAPTURE",
		"purchase_units": []any{map[string]any{
			"reference_id": ref,
			"custom_id":    custom,
			"description":  truncate(in.Description, 120),
			"amount":       amount{CurrencyCode: strings.ToUpper(in.Currency), Value: value},
		}},
		"payment_source": map[string]any{"paypal": map[string]any{"experience_context": map[string]any{
			"return_url": in.SuccessURL, "cancel_url": in.CancelURL,
			"user_action": "PAY_NOW", "shipping_preference": "NO_SHIPPING",
		}}},
	}
	var out struct {
		ID    string `json:"id"`
		Links []link `json:"links"`
	}
	if _, err := g.call(ctx, http.MethodPost, "/v2/checkout/orders", body, "order:"+custom, &out); err != nil {
		if err == ErrUnconfigured {
			return billing.CheckoutResult{}, billing.ErrGatewayUnavailable
		}
		return billing.CheckoutResult{}, ErrRequest
	}
	href := findLink(out.Links, "payer-action", "approve")
	if out.ID == "" || href == "" {
		return billing.CheckoutResult{}, ErrRequest
	}
	return billing.CheckoutResult{CheckoutURL: href, ProviderRef: out.ID}, nil
}

// CaptureOrder captures an approved order. An order that is already captured
// counts as done, so a redelivered approval is harmless.
func (g *Gateway) CaptureOrder(ctx context.Context, orderID string) error {
	var out struct {
		Details []struct {
			Issue string `json:"issue"`
		} `json:"details"`
	}
	status, err := g.call(ctx, http.MethodPost, "/v2/checkout/orders/"+orderID+"/capture", []byte("{}"), "capture:"+orderID, &out)
	if err == nil {
		return nil
	}
	if status == http.StatusUnprocessableEntity {
		for _, d := range out.Details {
			if d.Issue == "ORDER_ALREADY_CAPTURED" {
				return nil
			}
		}
	}
	return ErrRequest
}

// Refund returns a capture in full. PayPal has no payout transfer to reverse:
// a therapist's share on a PayPal charge was only ever recorded as owed.
func (g *Gateway) Refund(ctx context.Context, in billing.RefundRequest) error {
	if in.PaymentRef == "" {
		return nil
	}
	if _, err := g.call(ctx, http.MethodPost, "/v2/payments/captures/"+in.PaymentRef+"/refund", []byte("{}"), "refund:"+in.BookingID, nil); err != nil {
		return ErrRequest
	}
	return nil
}

// PortalURL is PayPal's own page for managing automatic payments. PayPal has no
// per-customer portal session, so the URL is fixed per environment.
func (g *Gateway) PortalURL(ctx context.Context, _ billing.PortalRequest) (string, error) {
	c, err := g.creds.PayPal(ctx)
	if err != nil || c.ClientID == "" {
		return "", billing.ErrGatewayUnavailable
	}
	if c.Live {
		return "https://www.paypal.com/myaccount/autopay/", nil
	}
	return "https://www.sandbox.paypal.com/myaccount/autopay/", nil
}

const productKey = "paypal.product"

// CreateSubscriptionCheckout starts a PayPal subscription for the Care plan at
// the same integer sliding-scale price Stripe bills. PayPal plans are fixed
// price, so one is made lazily per currency and price and remembered.
func (g *Gateway) CreateSubscriptionCheckout(ctx context.Context, in billing.SubscriptionCheckout) (billing.CheckoutResult, error) {
	c, err := g.creds.PayPal(ctx)
	if err != nil {
		return billing.CheckoutResult{}, ErrRequest
	}
	if c.ClientID == "" || c.ClientSecret == "" {
		return billing.CheckoutResult{}, billing.ErrGatewayUnavailable
	}
	value, err := ToDecimal(in.PriceCents)
	if err != nil {
		return billing.CheckoutResult{}, err
	}
	planID, err := g.plan(ctx, c, strings.ToUpper(in.Currency), in.PriceCents, value, in.Description)
	if err != nil {
		return billing.CheckoutResult{}, err
	}
	pairs := []string{"c", in.ClientID}
	if r := in.Recurring; r != nil {
		pairs = append(pairs, "t", r.TherapistID, "s", strconv.FormatInt(r.StartsAtMs, 10), "f", r.Format)
	}
	body := map[string]any{
		"plan_id":   planID,
		"custom_id": ownerRef(pairs...),
		"application_context": map[string]any{
			"brand_name": "RONAS", "user_action": "SUBSCRIBE_NOW", "shipping_preference": "NO_SHIPPING",
			"return_url": in.SuccessURL, "cancel_url": in.CancelURL,
		},
	}
	if in.ClientEmail != "" {
		body["subscriber"] = map[string]any{"email_address": in.ClientEmail}
	}
	var out struct {
		ID    string `json:"id"`
		Links []link `json:"links"`
	}
	if _, err := g.callRaw(ctx, c, http.MethodPost, "/v1/billing/subscriptions", body, "", &out); err != nil {
		return billing.CheckoutResult{}, ErrRequest
	}
	href := findLink(out.Links, "approve")
	if out.ID == "" || href == "" {
		return billing.CheckoutResult{}, ErrRequest
	}
	return billing.CheckoutResult{CheckoutURL: href, ProviderRef: out.ID}, nil
}

// plan finds or creates the PayPal plan for a currency and price.
func (g *Gateway) plan(ctx context.Context, c billing.PayPalCredentials, currency string, cents int64, value, name string) (string, error) {
	key := fmt.Sprintf("paypal.plan.%s.%s.%d", envName(c), currency, cents)
	if id, err := g.plans.Get(ctx, key); err != nil {
		return "", ErrRequest
	} else if id != "" {
		return id, nil
	}
	pkey := productKey + "." + envName(c)
	productID, err := g.plans.Get(ctx, pkey)
	if err != nil {
		return "", ErrRequest
	}
	if productID == "" {
		var p struct {
			ID string `json:"id"`
		}
		if _, err := g.callRaw(ctx, c, http.MethodPost, "/v1/catalogs/products",
			map[string]any{"name": "RONAS Care", "type": "SERVICE", "category": "HEALTH_AND_BEAUTY_SERVICES"}, "product:ronas-care", &p); err != nil || p.ID == "" {
			return "", ErrRequest
		}
		if productID, err = g.plans.Put(ctx, pkey, p.ID); err != nil {
			return "", ErrRequest
		}
	}
	var pl struct {
		ID string `json:"id"`
	}
	if _, err := g.callRaw(ctx, c, http.MethodPost, "/v1/billing/plans", map[string]any{
		"product_id": productID, "name": truncate(name, 120),
		"billing_cycles": []any{map[string]any{
			"frequency":      map[string]any{"interval_unit": "MONTH", "interval_count": 1},
			"tenure_type":    "REGULAR",
			"sequence":       1,
			"total_cycles":   0,
			"pricing_scheme": map[string]any{"fixed_price": amount{CurrencyCode: currency, Value: value}},
		}},
		"payment_preferences": map[string]any{"auto_bill_outstanding": true, "payment_failure_threshold": 3},
	}, "plan:"+key, &pl); err != nil || pl.ID == "" {
		return "", ErrRequest
	}
	id, err := g.plans.Put(ctx, key, pl.ID)
	if err != nil {
		return "", ErrRequest
	}
	g.prices.Store(id, priceInfo{cents: cents, currency: currency})
	return id, nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
