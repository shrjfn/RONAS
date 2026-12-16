package integration

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/bookings"
	domain "github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/integrations/paypalgw"
	"github.com/ronas/api/internal/integrations/stripegw"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/payments"
	stripewebhook "github.com/stripe/stripe-go/v86/webhook"
	"gorm.io/gorm"
)

const (
	stripeKey     = "sk_test_phase7_fake_key_0001"
	stripeHookKey = "whsec_phase7_fake_secret_0001"
	paypalSecret  = "pp-client-secret-phase7-0001"
	paypalHookID  = "WH-PHASE7-0001"
	paypalClient  = "pp-client-id-phase7"
)

// newPayEnv is the booking environment with the real payment stack. The only
// things faked are the two provider HTTP servers and the video room provider.
func newPayEnv(t *testing.T) *env { return buildEnv(t, true) }

// wireBilling binds the real registry, ledger, and payments service. The Stripe
// credentials come from the environment; PayPal has none until the admin saves some.
func (e *env) wireBilling(db *gorm.DB, registry *billing.Registry, opts *bookings.Options, log *slog.Logger) {
	e.fstripe = newFakeStripe(e.t)
	e.fpaypal = newFakePayPal(e.t)
	creds := billing.NewStore(db, e.cipher, billing.Env{
		StripeSecretKey: stripeKey, StripeWebhookSecret: stripeHookKey, StripeCareProductID: "prod_care_test",
	})
	registry.Register(billing.Dev{})
	registry.Register(billing.Manual{})
	e.registry, e.stripeGW = registry, stripegw.New(creds, stripegw.WithAPIURL(e.fstripe.srv.URL))
	registry.Register(e.stripeGW)
	registry.Register(paypalgw.New(creds, paypalgw.WithBaseURL(e.fpaypal.srv.URL), paypalgw.WithPlanStore(billing.PlanStore{DB: db})))
	e.giftLedger = billing.NewDBLedger(db, e.clock.Now)
	pay, err := payments.New(payments.Options{
		DB: db, Registry: registry, Ledger: e.giftLedger, Settings: creds, Rooms: e.rooms, Log: log,
		BaseURL: "https://app.example.test", Now: e.clock.Now, Calendar: e.pusher,
	})
	if err != nil {
		e.t.Fatal(err)
	}
	e.pay = pay
	e.adminSettings = billing.NewAdminSettings(db, creds, e.cipher, e.clock.Now)
	opts.Ledger = e.giftLedger
	opts.Payouts = pay
	e.track(stripeKey, stripeHookKey, paypalSecret, paypalHookID)
}

// TestPhase7 shares one Postgres across the subtests.
func TestPhase7(t *testing.T) {
	e := newPayEnv(t)
	cases := []struct {
		name string
		run  func(*testing.T, *env)
	}{
		{"stripe webhook replay", testStripeReplay},
		{"stripe webhook signature", testStripeSignature},
		{"stripe expiry releases hold and gift", testStripeExpiry},
		{"stripe transfers a part-gifted share", testStripeGiftTransfer},
		{"stripe subscription webhook", testStripeSubscription},
		{"paypal webhook replay", testPayPalReplay},
		{"paypal webhook verification", testPayPalVerification},
		{"paypal package and credit payout", testPayPalPackage},
		{"paypal monthly plan", testPayPalMonthlyPlan},
		{"settings", testSettings},
		{"gateways listing", testGatewaysListing},
		{"payout split", testPayoutSplit},
		{"gift preview and admin", testGiftAdmin},
		{"gift ledger", testGiftLedger},
		{"gift ledger concurrency", testGiftLedgerConcurrent},
		{"manual payment quote", testManualQuote},
		{"auto subscription sweep", testAutoSweep},
		{"dev fallback confirms without a charge", testDevFallback},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e.t = t
			e.fresh7()
			tc.run(t, e)
		})
	}
	e.t = t
}

func (e *env) fresh7() {
	e.t.Helper()
	e.fresh()
	for _, table := range []string{"payment_events", "audit_logs"} {
		if err := e.db.Exec("DELETE FROM " + table).Error; err != nil {
			e.t.Fatal(err)
		}
	}
	e.fstripe.reset()
	e.fpaypal.reset()
	e.fstripe.mu.Lock()
	e.fstripe.destination, e.fstripe.failRefunds = false, false
	e.fstripe.mu.Unlock()
	e.fpaypal.setVerify(true)
	e.clock.offset = 0
}

// ---- webhook helpers

func (e *env) webhook(path string, raw []byte, headers map[string]string) response {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.routers[routerNoKey].ServeHTTP(rec, req)
	res := response{code: rec.Code, raw: rec.Body.String()}
	if err := json.Unmarshal(rec.Body.Bytes(), &res.body); err != nil {
		e.t.Fatalf("webhook %s status %d: body is not JSON", path, rec.Code)
	}
	return res
}

func (e *env) expectReceived(res response, what string) {
	e.t.Helper()
	if res.code != http.StatusOK || res.body["received"] != true {
		e.t.Fatalf("%s: status %d body %s", what, res.code, res.raw)
	}
}

// stripeEvent builds an event body and its Stripe-Signature header.
func stripeEvent(t *testing.T, secret, id, typ string, object map[string]any) ([]byte, map[string]string) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"id": id, "object": "event", "type": typ, "api_version": "2025-01-01",
		"data": map[string]any{"object": object},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw, map[string]string{"Stripe-Signature": signStripe(raw, secret, time.Now())}
}

func (e *env) stripeHook(raw []byte, headers map[string]string) response {
	return e.webhook("/api/stripe/webhook", raw, headers)
}

func paypalHeaders() map[string]string {
	return map[string]string{
		"Paypal-Auth-Algo": "SHA256withRSA", "Paypal-Cert-Url": "https://api.paypal.test/cert.pem",
		"Paypal-Transmission-Id": "tx-" + uuid.NewString(), "Paypal-Transmission-Sig": "c2ln",
		"Paypal-Transmission-Time": "2026-10-27T10:00:00Z",
	}
}

func paypalEvent(t *testing.T, id, typ string, resource map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"id": id, "event_type": typ, "create_time": "2026-10-27T10:00:00Z", "resource": resource,
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (e *env) paypalHook(raw []byte) response {
	return e.webhook("/api/paypal/webhook", raw, paypalHeaders())
}

func (e *env) eventRows(provider, id string) int64 {
	e.t.Helper()
	var n int64
	if err := e.db.Model(&model.PaymentEvent{}).Where("provider = ? AND external_id = ?", provider, id).Count(&n).Error; err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) allEventRows() int64 {
	e.t.Helper()
	var n int64
	if err := e.db.Model(&model.PaymentEvent{}).Count(&n).Error; err != nil {
		e.t.Fatal(err)
	}
	return n
}

// enablePayPal saves PayPal credentials through the admin API, the way the
// settings page will. The secrets are tracked so the log check covers them.
func (e *env) enablePayPal(admin person) {
	e.t.Helper()
	e.expectOK(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{
		billing.KeyPayPalEnabled: true, billing.KeyPayPalClientID: paypalClient, billing.KeyPayPalClientSecret: paypalSecret,
		billing.KeyPayPalWebhookID: paypalHookID, billing.KeyPayPalEnv: "sandbox",
	}), "enable paypal")
}

func (e *env) giftCode(code string, cents int32) uuid.UUID {
	e.t.Helper()
	now := time.Now().UTC()
	row := model.GiftCode{
		ID: uuid.New(), Code: domain.NormalizeGiftCode(code), AmountCents: cents, RemainingCents: cents, Currency: "USD",
		Status: "active", CreatedAt: now, UpdatedAt: now,
	}
	if err := e.db.Create(&row).Error; err != nil {
		e.t.Fatal(err)
	}
	e.track(code)
	return row.ID
}

func (e *env) giftRow(id uuid.UUID) model.GiftCode {
	e.t.Helper()
	var row model.GiftCode
	if err := e.db.Where("id = ?", id).Take(&row).Error; err != nil {
		e.t.Fatal(err)
	}
	return row
}

func (e *env) redemptionFor(bookingID string) model.GiftRedemption {
	e.t.Helper()
	var row model.GiftRedemption
	if err := e.db.Where("booking_id = ?", bookingID).Take(&row).Error; err != nil {
		e.t.Fatal(err)
	}
	return row
}

func completedSession(bookingID string, extra map[string]any) map[string]any {
	return merge(map[string]any{
		"id": "cs_test_" + bookingID[:8], "object": "checkout.session", "mode": "payment", "payment_intent": "pi_test_" + bookingID[:8],
		"amount_total": 4000, "currency": "usd", "metadata": map[string]any{"bookingId": bookingID},
	}, extra)
}

// ---- Stripe

func testStripeReplay(t *testing.T, e *env) {
	w := e.newWorld()
	ms := e.slotAfter(e.slots(w.client, w.profile.ID), 5*time.Hour)

	res := e.book(w.client, w, ms, map[string]any{"gateway": "stripe"})
	e.expectOK(res, "book through the real Stripe gateway")
	id := e.bookingID(res)
	if url, _ := res.body["checkoutUrl"].(string); !strings.HasPrefix(url, "https://checkout.stripe.test/c/cs_test_") {
		t.Fatalf("checkout url: %s", res.raw)
	}
	b := e.bookingRow(id)
	if b.Status != "pending" || b.PaymentStatus != "unpaid" || b.StripeCheckoutSessionID == nil {
		t.Fatalf("pending booking: %+v", b)
	}
	if e.fstripe.count(http.MethodPost, "/v1/checkout/sessions") != 1 {
		t.Fatal("one checkout session is created")
	}
	if c, _ := e.fstripe.last(http.MethodPost, "/v1/checkout/sessions"); !strings.Contains(c.body, "4000") {
		t.Fatalf("the session is priced by the server: %s", c.body)
	}

	raw, headers := stripeEvent(t, stripeHookKey, "evt_replay_1", "checkout.session.completed", completedSession(id, nil))
	e.expectReceived(e.stripeHook(raw, headers), "first delivery")
	e.expectReceived(e.stripeHook(raw, headers), "replayed delivery")

	b = e.bookingRow(id)
	if b.Status != "confirmed" || b.PaymentStatus != "paid" || b.PaymentProvider != "stripe" ||
		b.StripePaymentIntentID == nil || *b.StripePaymentIntentID != "pi_test_"+id[:8] || b.PayoutState != "none" {
		t.Fatalf("confirmed booking: %+v", b)
	}
	if n := e.bookingCount(e.clientProfileID(w.client)); n != 1 {
		t.Fatalf("replay created %d bookings", n)
	}
	if n := e.eventRows("stripe", "evt_replay_1"); n != 1 {
		t.Fatalf("event recorded %d times", n)
	}
	if b.PriceCents != 4000 || b.PlatformFeeCents+b.TherapistPayoutCents != b.PriceCents {
		t.Fatalf("split: %+v", b)
	}
	if e.rooms.Count() != 1 || e.bookingRow(id).VideoRoomURL == nil {
		t.Fatalf("rooms created: %d", e.rooms.Count())
	}

	// A different event for the same checkout (a provider retry under a new id)
	// finds the booking already paid and changes nothing.
	raw, headers = stripeEvent(t, stripeHookKey, "evt_replay_2", "checkout.session.completed", completedSession(id, nil))
	e.expectReceived(e.stripeHook(raw, headers), "second event, same booking")
	if e.rooms.Count() != 1 || e.bookingCount(e.clientProfileID(w.client)) != 1 {
		t.Fatal("a second event created a room or a booking")
	}
	if e.fstripe.count(http.MethodPost, "/v1/transfers") != 0 {
		t.Fatal("a card payment with no gift is not a transfer")
	}

	// Events this API does not act on are acknowledged.
	raw, headers = stripeEvent(t, stripeHookKey, "evt_other", "charge.succeeded", map[string]any{"id": "ch_1", "object": "charge"})
	e.expectReceived(e.stripeHook(raw, headers), "ignored event")
}

func testStripeSignature(t *testing.T, e *env) {
	w := e.newWorld()
	id := e.bookingID(e.book(w.client, w, e.slotAfter(e.slots(w.client, w.profile.ID), 5*time.Hour), map[string]any{"gateway": "stripe"}))
	raw, good := stripeEvent(t, stripeHookKey, "evt_sig", "checkout.session.completed", completedSession(id, nil))

	res := e.stripeHook(raw, nil)
	if res.code != http.StatusBadRequest || res.body["error"] != "missing signature" {
		t.Fatalf("no header: %d %s", res.code, res.raw)
	}
	_, wrong := stripeEvent(t, "whsec_some_other_secret", "evt_sig", "checkout.session.completed", completedSession(id, nil))
	res = e.stripeHook(raw, wrong)
	if res.code != http.StatusBadRequest || res.body["error"] != "invalid signature" {
		t.Fatalf("wrong secret: %d %s", res.code, res.raw)
	}
	tampered := []byte(strings.Replace(string(raw), `"amount_total":4000`, `"amount_total":1`, 1))
	res = e.stripeHook(tampered, good)
	if res.code != http.StatusBadRequest || res.body["error"] != "invalid signature" {
		t.Fatalf("tampered body: %d %s", res.code, res.raw)
	}
	old := signStripe(raw, stripeHookKey, time.Now().Add(-time.Hour))
	res = e.stripeHook(raw, map[string]string{"Stripe-Signature": old})
	if res.code != http.StatusBadRequest {
		t.Fatalf("stale timestamp: %d %s", res.code, res.raw)
	}
	if b := e.bookingRow(id); b.Status != "pending" || b.PaymentStatus != "unpaid" {
		t.Fatalf("an unverified event changed the booking: %+v", b)
	}
	if e.allEventRows() != 0 {
		t.Fatal("an unverified event was recorded")
	}
	e.expectReceived(e.stripeHook(raw, good), "signed")
	if b := e.bookingRow(id); b.PaymentStatus != "paid" {
		t.Fatalf("signed event: %+v", b)
	}
}

func testStripeExpiry(t *testing.T, e *env) {
	w := e.newWorld()
	code := e.giftCode("EXPIRYGIFT01", 1500)
	id := e.bookingID(e.book(w.client, w, e.slotAfter(e.slots(w.client, w.profile.ID), 5*time.Hour),
		map[string]any{"gateway": "stripe", "giftCode": "EXPIRYGIFT01"}))
	if e.giftRow(code).RemainingCents != 0 || e.redemptionFor(id).Status != "held" {
		t.Fatal("the gift is held while the checkout is open")
	}
	raw, headers := stripeEvent(t, stripeHookKey, "evt_exp", "checkout.session.expired", completedSession(id, nil))
	e.expectReceived(e.stripeHook(raw, headers), "expired")
	e.expectReceived(e.stripeHook(raw, headers), "expired again")
	if b := e.bookingRow(id); b.Status != "cancelled_by_client" || b.GiftCreditCents != 0 {
		t.Fatalf("released booking: %+v", b)
	}
	if got := e.giftRow(code).RemainingCents; got != 1500 {
		t.Fatalf("the gift balance after two expiry events is %d, want 1500", got)
	}
	if e.redemptionFor(id).Status != "released" {
		t.Fatal("redemption is not released")
	}

	// A paid booking is never released by a late expiry.
	id2 := e.bookingID(e.book(w.client, w, e.slotAfter(e.slots(w.client, w.profile.ID), 8*time.Hour), map[string]any{"gateway": "stripe"}))
	paid, h := stripeEvent(t, stripeHookKey, "evt_paid2", "checkout.session.completed", completedSession(id2, nil))
	e.expectReceived(e.stripeHook(paid, h), "paid")
	late, h := stripeEvent(t, stripeHookKey, "evt_late", "checkout.session.expired", completedSession(id2, nil))
	e.expectReceived(e.stripeHook(late, h), "late expiry")
	if b := e.bookingRow(id2); b.Status != "confirmed" || b.PaymentStatus != "paid" {
		t.Fatalf("late expiry touched a paid booking: %+v", b)
	}
}

func testStripeGiftTransfer(t *testing.T, e *env) {
	w := e.newWorld()
	if err := e.db.Model(&model.TherapistProfile{}).Where("id = ?", w.profile.ID).
		Updates(map[string]any{"payouts_enabled": true, "stripe_account_id": "acct_test_payee"}).Error; err != nil {
		t.Fatal(err)
	}
	code := e.giftCode("PARTGIFT0001", 1500)
	slots := e.slots(w.client, w.profile.ID)
	id := e.bookingID(e.book(w.client, w, e.slotAfter(slots, 5*time.Hour), map[string]any{"gateway": "stripe", "giftCode": "PARTGIFT0001"}))
	b := e.bookingRow(id)
	if b.GiftCreditCents != 1500 || b.TherapistPayoutCents != 3000 || b.PlatformFeeCents != 1000 {
		t.Fatalf("gift must not reduce the therapist's share: %+v", b)
	}
	// The card is charged the remainder, with no destination: the platform holds the gift.
	if c, _ := e.fstripe.last(http.MethodPost, "/v1/checkout/sessions"); !strings.Contains(c.body, "2500") || strings.Contains(c.body, "acct_test_payee") {
		t.Fatalf("checkout body: %s", c.body)
	}
	raw, h := stripeEvent(t, stripeHookKey, "evt_gift_paid", "checkout.session.completed", completedSession(id, map[string]any{"amount_total": 2500}))
	e.expectReceived(e.stripeHook(raw, h), "paid")
	e.expectReceived(e.stripeHook(raw, h), "replayed")

	b = e.bookingRow(id)
	if b.PaymentStatus != "paid" || b.StripeTransferID == nil {
		t.Fatalf("the therapist's full share is transferred: %+v", b)
	}
	if n := e.fstripe.count(http.MethodPost, "/v1/transfers"); n != 1 {
		t.Fatalf("%d transfers after a replay", n)
	}
	tr, _ := e.fstripe.last(http.MethodPost, "/v1/transfers")
	if tr.form.Get("amount") != "3000" || tr.form.Get("destination") != "acct_test_payee" || tr.header.Get("Idempotency-Key") != "transfer:"+id {
		t.Fatalf("transfer: %v key %q", tr.form, tr.header.Get("Idempotency-Key"))
	}
	if e.redemptionFor(id).Status != "consumed" || e.giftRow(code).RemainingCents != 0 {
		t.Fatal("the gift credit is spent once the card payment lands")
	}
}

func testStripeSubscription(t *testing.T, e *env) {
	w := e.newWorld()
	cp := e.clientProfileID(w.client)
	e.fstripe.mu.Lock()
	e.fstripe.subMeta = map[string]string{"clientProfileId": cp.String()}
	e.fstripe.mu.Unlock()

	sub := map[string]any{
		"id": "sub_phase7", "object": "subscription", "status": "active", "customer": "cus_test_1",
		"metadata": map[string]any{"clientProfileId": cp.String()},
		"items": map[string]any{"object": "list", "data": []any{map[string]any{
			"id": "si_1", "current_period_start": 1_700_000_000, "current_period_end": 1_702_592_000,
			"price": map[string]any{"unit_amount": 12900, "currency": "usd"},
		}}},
	}
	raw, h := stripeEvent(t, stripeHookKey, "evt_sub_created", "customer.subscription.created", sub)
	e.expectReceived(e.stripeHook(raw, h), "created")
	e.expectReceived(e.stripeHook(raw, h), "replayed")
	var subs []model.Subscription
	if err := e.db.Where("client_id = ?", cp).Find(&subs).Error; err != nil || len(subs) != 1 {
		t.Fatalf("subscriptions: %d %v", len(subs), err)
	}
	if s := subs[0]; s.Provider != "stripe" || s.Status != "active" || s.PriceCents != 12900 || s.Currency != "USD" || s.SessionsPerPeriod != 4 {
		t.Fatalf("subscription: %+v", s)
	}

	sub["status"] = "canceled"
	raw, h = stripeEvent(t, stripeHookKey, "evt_sub_deleted", "customer.subscription.deleted", sub)
	e.expectReceived(e.stripeHook(raw, h), "deleted")
	if err := e.db.Where("client_id = ?", cp).Take(&subs[0]).Error; err != nil || subs[0].Status != "canceled" {
		t.Fatalf("canceled: %+v %v", subs[0], err)
	}

	// A subscription for a client this API does not know is dropped, not stored.
	sub["metadata"] = map[string]any{"clientProfileId": uuid.NewString()}
	sub["id"] = "sub_stranger"
	raw, h = stripeEvent(t, stripeHookKey, "evt_sub_stranger", "customer.subscription.created", sub)
	e.expectReceived(e.stripeHook(raw, h), "unknown client")
	var n int64
	e.db.Model(&model.Subscription{}).Count(&n)
	if n != 1 {
		t.Fatalf("subscription rows: %d", n)
	}

	// Connect progress: payouts switch on only when charges and payouts are both enabled.
	if err := e.db.Model(&model.TherapistProfile{}).Where("id = ?", w.profile.ID).Update("stripe_account_id", "acct_connect_1").Error; err != nil {
		t.Fatal(err)
	}
	acct := func(id string, payouts, charges bool) {
		raw, h := stripeEvent(t, stripeHookKey, id, "account.updated", map[string]any{
			"id": "acct_connect_1", "object": "account", "payouts_enabled": payouts, "charges_enabled": charges,
		})
		e.expectReceived(e.stripeHook(raw, h), id)
	}
	acct("evt_acct_1", true, false)
	if e.therapistProfile(w.th.id).PayoutsEnabled {
		t.Fatal("payouts need charges enabled too")
	}
	acct("evt_acct_2", true, true)
	if !e.therapistProfile(w.th.id).PayoutsEnabled {
		t.Fatal("payouts should be on")
	}
}

// ---- PayPal

func testPayPalReplay(t *testing.T, e *env) {
	admin := e.admin()
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)

	// Not configured: the webhook says so and nothing is verified.
	res := e.paypalHook(paypalEvent(t, "WH-NOPE", "PAYMENT.CAPTURE.COMPLETED", map[string]any{"id": "CAP-X"}))
	if res.code != http.StatusServiceUnavailable || res.body["error"] != "not configured" {
		t.Fatalf("unconfigured webhook: %d %s", res.code, res.raw)
	}
	e.expectError(e.book(w.client, w, e.slotAfter(slots, 5*time.Hour), map[string]any{"gateway": "paypal"}), http.StatusBadRequest, "gateway_unavailable", "paypal is off")

	e.enablePayPal(admin)
	res = e.book(w.client, w, e.slotAfter(slots, 5*time.Hour), map[string]any{"gateway": "paypal"})
	e.expectOK(res, "book through PayPal")
	id := e.bookingID(res)
	if url, _ := res.body["checkoutUrl"].(string); !strings.HasPrefix(url, "https://www.paypal.test/checkoutnow?token=ORDER-") {
		t.Fatalf("checkout url: %s", res.raw)
	}
	b := e.bookingRow(id)
	if b.PaymentProvider != "paypal" || b.PayPalOrderID == nil || b.Status != "pending" {
		t.Fatalf("pending booking: %+v", b)
	}
	order := *b.PayPalOrderID
	// The integer price is converted to PayPal's decimal string only at the edge.
	if c, ok := e.fpaypal.last(http.MethodPost, "/v2/checkout/orders"); !ok || !strings.Contains(c.body, `"value":"40.00"`) ||
		!strings.Contains(c.body, `"custom_id":"b=`+id+`"`) || c.header.Get("Paypal-Request-Id") == "" {
		t.Fatalf("order request: %+v", c)
	}

	// Approval captures. It does not confirm the booking: the capture event does.
	approved := paypalEvent(t, "WH-APPROVED-1", "CHECKOUT.ORDER.APPROVED", map[string]any{
		"id": order, "purchase_units": []any{map[string]any{"custom_id": "b=" + id}},
	})
	e.expectReceived(e.paypalHook(approved), "approved")
	if e.fpaypal.count(http.MethodPost, "/v2/checkout/orders/"+order+"/capture") < 1 {
		t.Fatal("an approved order is captured")
	}
	if e.bookingRow(id).PaymentStatus != "unpaid" {
		t.Fatal("approval alone does not confirm the booking")
	}

	completed := paypalEvent(t, "WH-CAPTURE-1", "PAYMENT.CAPTURE.COMPLETED", map[string]any{
		"id": "CAP-1", "status": "COMPLETED", "custom_id": "b=" + id,
		"amount":             map[string]any{"currency_code": "USD", "value": "40.00"},
		"supplementary_data": map[string]any{"related_ids": map[string]any{"order_id": order}},
	})
	e.expectReceived(e.paypalHook(completed), "first delivery")
	e.expectReceived(e.paypalHook(completed), "replayed delivery")

	b = e.bookingRow(id)
	if b.Status != "confirmed" || b.PaymentStatus != "paid" || b.PaymentProvider != "paypal" ||
		b.PayPalCaptureID == nil || *b.PayPalCaptureID != "CAP-1" || b.PayoutState != "owed" {
		t.Fatalf("confirmed booking: %+v", b)
	}
	if b.PlatformFeeCents+b.TherapistPayoutCents != b.PriceCents {
		t.Fatalf("split: %+v", b)
	}
	if n := e.bookingCount(e.clientProfileID(w.client)); n != 1 {
		t.Fatalf("replay created %d bookings", n)
	}
	if n := e.eventRows("paypal", "WH-CAPTURE-1"); n != 1 {
		t.Fatalf("capture event recorded %d times", n)
	}
	if e.rooms.Count() != 1 || e.bookingRow(id).VideoRoomURL == nil {
		t.Fatalf("rooms created: %d", e.rooms.Count())
	}
	if e.fstripe.count(http.MethodPost, "/v1/transfers") != 0 {
		t.Fatal("a PayPal payment must not pay out through Stripe Connect")
	}

	// Every delivery was verified before it was acted on, with the exact bytes received.
	if n := e.fpaypal.count(http.MethodPost, "/v1/notifications/verify-webhook-signature"); n != 3 {
		t.Fatalf("verified %d deliveries, want 3 (approval, capture, replayed capture; the unconfigured one is not sent)", n)
	}
	v, _ := e.fpaypal.last(http.MethodPost, "/v1/notifications/verify-webhook-signature")
	if !strings.Contains(v.body, `"webhook_event":`+string(completed)+`}`) || !strings.Contains(v.body, `"webhook_id":"`+paypalHookID+`"`) {
		t.Fatalf("verification body does not carry the raw event and the webhook id: %s", v.body)
	}

	// The settings page shows the owed share.
	view := e.do(http.MethodGet, "/api/v1/admin/settings", admin.token, nil)
	e.expectOK(view, "settings")
	owed, _ := view.body["owed"].([]any)
	if len(owed) != 1 || owed[0].(map[string]any)["cents"] != float64(b.TherapistPayoutCents) {
		t.Fatalf("owed: %s", view.raw)
	}
}

func testPayPalVerification(t *testing.T, e *env) {
	admin := e.admin()
	e.enablePayPal(admin)
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	id := e.bookingID(e.book(w.client, w, e.slotAfter(slots, 5*time.Hour), map[string]any{"gateway": "paypal"}))
	capture := func(eventID, value string) []byte {
		return paypalEvent(t, eventID, "PAYMENT.CAPTURE.COMPLETED", map[string]any{
			"id": "CAP-" + eventID, "status": "COMPLETED", "custom_id": "b=" + id,
			"amount": map[string]any{"currency_code": "USD", "value": value},
		})
	}
	unchanged := func(what string) {
		t.Helper()
		if b := e.bookingRow(id); b.Status != "pending" || b.PaymentStatus != "unpaid" || e.allEventRows() != 0 {
			t.Fatalf("%s changed state: %+v", what, b)
		}
	}

	e.fpaypal.setVerify(false)
	res := e.paypalHook(capture("WH-FORGED", "40.00"))
	if res.code != http.StatusBadRequest || res.body["error"] != "invalid signature" {
		t.Fatalf("failed verification: %d %s", res.code, res.raw)
	}
	unchanged("a forged event")
	e.fpaypal.setVerify(true)

	before := e.fpaypal.count(http.MethodPost, "/v1/notifications/verify-webhook-signature")
	res = e.webhook("/api/paypal/webhook", capture("WH-NOHDR", "40.00"), map[string]string{"Paypal-Transmission-Id": "x"})
	if res.code != http.StatusBadRequest || res.body["error"] != "missing signature" {
		t.Fatalf("missing headers: %d %s", res.code, res.raw)
	}
	if e.fpaypal.count(http.MethodPost, "/v1/notifications/verify-webhook-signature") != before {
		t.Fatal("an event with no transmission headers was sent for verification")
	}
	unchanged("an event with no headers")

	// An amount that is not a whole number of cents is rejected, not rounded.
	for _, value := range []string{"40.005", "40.123", "-1.00", "abc", "1e2", ""} {
		res = e.paypalHook(capture("WH-BAD-"+value, value))
		if res.code != http.StatusBadRequest || res.body["error"] != "invalid" {
			t.Fatalf("amount %q: %d %s", value, res.code, res.raw)
		}
	}
	unchanged("a malformed amount")

	// A verified event for an unknown booking is acknowledged and changes nothing.
	ghost := paypalEvent(t, "WH-GHOST", "PAYMENT.CAPTURE.COMPLETED", map[string]any{
		"id": "CAP-G", "custom_id": "b=" + uuid.NewString(), "amount": map[string]any{"currency_code": "USD", "value": "40.00"},
	})
	e.expectReceived(e.paypalHook(ghost), "unknown booking")
	if b := e.bookingRow(id); b.PaymentStatus != "unpaid" {
		t.Fatal("an unknown booking id confirmed another booking")
	}

	// An approval for a booking that was already released is not captured.
	e.expectOK(e.cancel(w.client.token, id), "cancel")
	before = e.fpaypal.count(http.MethodPost, "/v2/checkout/orders/")
	approved := paypalEvent(t, "WH-APPROVED-LATE", "CHECKOUT.ORDER.APPROVED", map[string]any{
		"id": "ORDER-LATE", "purchase_units": []any{map[string]any{"custom_id": "b=" + id}},
	})
	e.expectReceived(e.paypalHook(approved), "late approval")
	if e.fpaypal.count(http.MethodPost, "/v2/checkout/orders/") != before {
		t.Fatal("money was captured for a slot that is gone")
	}
}

func testPayPalPackage(t *testing.T, e *env) {
	admin := e.admin()
	e.enablePayPal(admin)
	w := e.newWorld()
	if err := e.db.Model(&model.TherapistProfile{}).Where("id = ?", w.profile.ID).
		Updates(map[string]any{"payouts_enabled": true, "stripe_account_id": "acct_test_payee"}).Error; err != nil {
		t.Fatal(err)
	}
	slots := e.slots(w.client, w.profile.ID)
	n := 3
	next := func() int64 { n += 2; return e.slotAfter(slots, time.Duration(n)*time.Hour) }

	res := e.book(w.client, w, next(), map[string]any{"payWith": "package", "gateway": "paypal"})
	e.expectOK(res, "package checkout")
	id := e.bookingID(res)
	b := e.bookingRow(id)
	if b.PackageID == nil || b.PayPalOrderID == nil {
		t.Fatalf("package booking: %+v", b)
	}
	if c, _ := e.fpaypal.last(http.MethodPost, "/v2/checkout/orders"); !strings.Contains(c.body, `"value":"144.00"`) ||
		!strings.Contains(c.body, "p="+b.PackageID.String()) {
		t.Fatalf("package order: %s", c.body)
	}
	completed := paypalEvent(t, "WH-PKG-1", "PAYMENT.CAPTURE.COMPLETED", map[string]any{
		"id": "CAP-PKG", "status": "COMPLETED", "custom_id": "b=" + id + ";p=" + b.PackageID.String(),
		"amount":             map[string]any{"currency_code": "USD", "value": "144.00"},
		"supplementary_data": map[string]any{"related_ids": map[string]any{"order_id": *b.PayPalOrderID}},
	})
	e.expectReceived(e.paypalHook(completed), "package paid")
	e.expectReceived(e.paypalHook(completed), "package replay")

	var pkg model.SessionPackage
	if err := e.db.Where("id = ?", *b.PackageID).Take(&pkg).Error; err != nil {
		t.Fatal(err)
	}
	if pkg.Status != "active" || pkg.PayPalCaptureID == nil || *pkg.PayPalCaptureID != "CAP-PKG" {
		t.Fatalf("package: %+v", pkg)
	}
	b = e.bookingRow(id)
	if b.Status != "confirmed" || b.PaymentStatus != "covered" || b.PayoutState != "owed" || b.TherapistPayoutCents != 2700 {
		t.Fatalf("first session: %+v", b)
	}
	var covered int64
	e.db.Model(&model.Booking{}).Where("package_id = ?", pkg.ID).Count(&covered)
	if covered != 1 {
		t.Fatalf("replay created %d bookings", covered)
	}

	// The next session spends a credit. The package was bought with PayPal money,
	// so the therapist's share is owed even though they have a Connect account.
	res = e.book(w.client, w, next(), nil)
	e.expectOK(res, "second session")
	if res.body["covered"] != true && res.body["checkoutUrl"] != nil {
		t.Fatalf("the second session should spend a credit: %s", res.raw)
	}
	second := e.bookingRow(e.bookingID(res))
	if second.PaymentStatus != "covered" || second.PayoutState != "owed" || second.StripeTransferID != nil {
		t.Fatalf("credit session: %+v", second)
	}
	if e.fstripe.count(http.MethodPost, "/v1/transfers") != 0 {
		t.Fatal("PayPal-funded credit must not go through Stripe Connect")
	}
}

func testPayPalMonthlyPlan(t *testing.T, e *env) {
	admin := e.admin()
	e.enablePayPal(admin)
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	ms := e.slotAfter(slots, 5*time.Hour)

	res := e.do(http.MethodPost, "/api/v1/billing/monthly-plan", w.client.token, map[string]any{"startsAtMs": ms, "gateway": "paypal"})
	e.expectOK(res, "monthly plan checkout")
	if url, _ := res.body["checkoutUrl"].(string); !strings.HasPrefix(url, "https://www.paypal.test/webapps/billing/subscriptions?ba_token=I-SUB-") || res.body["gateway"] != "paypal" {
		t.Fatalf("response: %s", res.raw)
	}
	// The plan costs the same integer sliding-scale price Stripe would bill.
	cp := e.clientProfile(w.client.id)
	want, err := domain.SubscriptionPriceForTier(cp.BudgetTier)
	if err != nil {
		t.Fatal(err)
	}
	value := fmt.Sprintf("%d.%02d", want/100, want%100)
	plan, _ := e.fpaypal.last(http.MethodPost, "/v1/billing/plans")
	if !strings.Contains(plan.body, `"value":"`+value+`"`) || !strings.Contains(plan.body, `"currency_code":"USD"`) {
		t.Fatalf("plan body: %s", plan.body)
	}
	subReq, _ := e.fpaypal.last(http.MethodPost, "/v1/billing/subscriptions")
	var sent struct {
		PlanID   string `json:"plan_id"`
		CustomID string `json:"custom_id"`
	}
	if err := json.Unmarshal([]byte(subReq.body), &sent); err != nil || sent.PlanID == "" || !strings.HasPrefix(sent.CustomID, "c="+cp.ID.String()) ||
		!strings.Contains(sent.CustomID, "t="+w.profile.ID.String()) {
		t.Fatalf("subscription request: %s", subReq.body)
	}

	// A second client at the same price reuses the plan instead of making another.
	other := e.selectedClient(w.profile)
	if e.clientProfile(other.id).BudgetTier == cp.BudgetTier {
		e.expectOK(e.do(http.MethodPost, "/api/v1/billing/subscription-checkout", other.token, map[string]any{"gateway": "paypal"}), "second checkout")
		if e.fpaypal.count(http.MethodPost, "/v1/billing/plans") != 1 || e.fpaypal.count(http.MethodPost, "/v1/catalogs/products") != 1 {
			t.Fatal("the plan and product are created once per price")
		}
	}

	activated := paypalEvent(t, "WH-SUB-ACTIVE", "BILLING.SUBSCRIPTION.ACTIVATED", map[string]any{
		"id": "I-SUB-PHASE7", "status": "ACTIVE", "plan_id": sent.PlanID, "custom_id": sent.CustomID,
		"start_time": "2026-10-27T10:00:00Z", "subscriber": map[string]any{"payer_id": "PAYER1"},
		"billing_info": map[string]any{"next_billing_time": "2026-11-27T10:00:00Z"},
	})
	e.expectReceived(e.paypalHook(activated), "activated")
	e.expectReceived(e.paypalHook(activated), "activated again")

	var subs []model.Subscription
	if err := e.db.Where("client_id = ?", cp.ID).Find(&subs).Error; err != nil || len(subs) != 1 {
		t.Fatalf("subscriptions: %d %v", len(subs), err)
	}
	s := subs[0]
	if s.Provider != "paypal" || s.PayPalSubscriptionID == nil || *s.PayPalSubscriptionID != "I-SUB-PHASE7" || s.Status != "active" ||
		int64(s.PriceCents) != want || s.Currency != "USD" || s.StripeSubscriptionID != nil {
		t.Fatalf("subscription row: %+v", s)
	}
	// The weekly series chosen at checkout is reserved once.
	var series []model.Booking
	if err := e.db.Where("subscription_id = ?", s.ID).Order("starts_at").Find(&series).Error; err != nil {
		t.Fatal(err)
	}
	if len(series) != 4 || series[0].StartsAt.UnixMilli() != ms {
		t.Fatalf("series has %d bookings", len(series))
	}
	for _, b := range series {
		if b.Status != "confirmed" || b.PaymentStatus != "covered" || b.PayoutState != "owed" || b.TherapistPayoutCents <= 0 {
			t.Fatalf("series booking: %+v", b)
		}
	}
	if e.eventRows("paypal", "WH-SUB-ACTIVE") != 1 {
		t.Fatal("the activation is recorded once")
	}

	// An update event changes the row but never reserves another series.
	updated := paypalEvent(t, "WH-SUB-UPDATE", "BILLING.SUBSCRIPTION.UPDATED", map[string]any{
		"id": "I-SUB-PHASE7", "status": "ACTIVE", "plan_id": sent.PlanID, "custom_id": sent.CustomID,
		"start_time": "2026-10-27T10:00:00Z", "billing_info": map[string]any{"next_billing_time": "2026-12-27T10:00:00Z"},
	})
	e.expectReceived(e.paypalHook(updated), "updated")
	var count int64
	e.db.Model(&model.Booking{}).Where("subscription_id = ?", s.ID).Count(&count)
	if count != 4 {
		t.Fatalf("an update reserved more sessions: %d", count)
	}
	cancelled := paypalEvent(t, "WH-SUB-CANCEL", "BILLING.SUBSCRIPTION.CANCELLED", map[string]any{
		"id": "I-SUB-PHASE7", "status": "CANCELLED", "plan_id": sent.PlanID, "custom_id": sent.CustomID,
	})
	e.expectReceived(e.paypalHook(cancelled), "cancelled")
	e.db.Where("id = ?", s.ID).Take(&s)
	if s.Status != "canceled" {
		t.Fatalf("status: %s", s.Status)
	}
}

// ---- Settings

func testSettings(t *testing.T, e *env) {
	admin := e.admin()
	client := e.client()
	for _, who := range []person{{}, client, e.therapist()} {
		e.expectError(e.do(http.MethodGet, "/api/v1/admin/settings", who.token, nil), http.StatusUnauthorized, "unauthorized", "get as non-admin")
		e.expectError(e.do(http.MethodPut, "/api/v1/admin/settings", who.token, map[string]any{}), http.StatusUnauthorized, "unauthorized", "put as non-admin")
	}

	get := func() response {
		t.Helper()
		res := e.do(http.MethodGet, "/api/v1/admin/settings", admin.token, nil)
		e.expectOK(res, "get settings")
		return res
	}
	nested := func(res response, group, key string) any {
		t.Helper()
		m, _ := res.body[group].(map[string]any)
		return m[key]
	}

	res := get()
	if nested(res, "settings", billing.KeyDefaultGateway) != "stripe" || nested(res, "settings", billing.KeyStripeEnabled) != true ||
		nested(res, "settings", billing.KeyPayPalEnabled) != false || nested(res, "settings", billing.KeyPayPalEnv) != "sandbox" {
		t.Fatalf("defaults: %s", res.raw)
	}
	if nested(res, "secretSet", billing.KeyStripeSecretKey) != true || nested(res, "secretSource", billing.KeyStripeSecretKey) != "env" ||
		nested(res, "secretSet", billing.KeyPayPalClientSecret) != false {
		t.Fatalf("secret flags: %s", res.raw)
	}
	if strings.Contains(res.raw, stripeKey) || strings.Contains(res.raw, stripeHookKey) {
		t.Fatal("an environment secret appears in the settings body")
	}

	// Save a PayPal secret. It never comes back, and it is encrypted at rest.
	e.expectOK(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{
		billing.KeyPayPalEnabled: true, billing.KeyPayPalClientID: paypalClient, billing.KeyPayPalClientSecret: paypalSecret,
		billing.KeyPayPalWebhookID: paypalHookID, billing.KeyManualEmail: "pay@example.test",
	}), "save paypal")
	res = get()
	for _, secret := range []string{paypalSecret, paypalHookID} {
		if strings.Contains(res.raw, secret) {
			t.Fatalf("GET settings returned a saved secret: %s", res.raw)
		}
	}
	if nested(res, "secretSet", billing.KeyPayPalClientSecret) != true || nested(res, "secretSource", billing.KeyPayPalClientSecret) != "settings" ||
		nested(res, "secretSet", billing.KeyPayPalWebhookID) != true ||
		nested(res, "settings", billing.KeyPayPalEnabled) != true || nested(res, "settings", billing.KeyPayPalClientID) != paypalClient ||
		nested(res, "settings", billing.KeyManualEmail) != "pay@example.test" {
		t.Fatalf("after save: %s", res.raw)
	}
	for key := range res.body["settings"].(map[string]any) {
		for _, secretKey := range billing.SecretKeys() {
			if key == secretKey {
				t.Fatalf("secret key %s is in settings", key)
			}
		}
	}
	var row model.SystemSetting
	if err := e.db.Where("key = ?", billing.KeyPayPalClientSecret).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.ValueEncrypted == nil || !strings.HasPrefix(*row.ValueEncrypted, "v1:") || strings.Contains(*row.ValueEncrypted, paypalSecret) || len(row.ValueJSON) != 0 {
		t.Fatalf("the secret is not stored encrypted: %+v", row)
	}
	if plain, err := e.cipher.Decrypt(*row.ValueEncrypted); err != nil || plain != paypalSecret {
		t.Fatal("the stored secret does not decrypt to the saved value")
	}

	// The audit row names keys and carries no value.
	var audit model.AuditLog
	if err := e.db.Where("action = ?", "settings.update").Order("created_at DESC").Take(&audit).Error; err != nil {
		t.Fatal(err)
	}
	if audit.ActorUserID != admin.id || audit.SubjectClientID != nil || audit.Detail == nil {
		t.Fatalf("audit: %+v", audit)
	}
	var names []string
	if err := json.Unmarshal([]byte(*audit.Detail), &names); err != nil || len(names) != 5 {
		t.Fatalf("audit detail %q", *audit.Detail)
	}
	for _, v := range []string{paypalSecret, paypalHookID, paypalClient, "pay@example.test"} {
		if strings.Contains(*audit.Detail, v) {
			t.Fatal("the audit row holds a value")
		}
	}

	// A partial body leaves the other keys alone.
	e.expectOK(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{billing.KeyPayPalEnv: "live"}), "env only")
	res = get()
	if nested(res, "secretSet", billing.KeyPayPalClientSecret) != true || nested(res, "settings", billing.KeyPayPalEnv) != "live" {
		t.Fatalf("partial save: %s", res.raw)
	}

	// An empty secret clears the override; the environment applies again.
	e.expectOK(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{billing.KeyPayPalClientSecret: ""}), "clear paypal secret")
	res = get()
	if nested(res, "secretSet", billing.KeyPayPalClientSecret) != false || nested(res, "secretSource", billing.KeyPayPalClientSecret) != "" {
		t.Fatalf("cleared secret: %s", res.raw)
	}
	var left int64
	e.db.Model(&model.SystemSetting{}).Where("key = ?", billing.KeyPayPalClientSecret).Count(&left)
	if left != 0 {
		t.Fatal("a cleared secret leaves a row")
	}
	// A Stripe key saved in settings wins over the environment; clearing it brings the environment back.
	e.expectOK(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{billing.KeyStripeSecretKey: "sk_test_saved_in_settings"}), "stripe override")
	e.track("sk_test_saved_in_settings")
	res = get()
	if nested(res, "secretSource", billing.KeyStripeSecretKey) != "settings" || strings.Contains(res.raw, "sk_test_saved_in_settings") {
		t.Fatalf("override: %s", res.raw)
	}
	e.expectOK(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{billing.KeyStripeSecretKey: ""}), "clear stripe override")
	if res = get(); nested(res, "secretSource", billing.KeyStripeSecretKey) != "env" {
		t.Fatalf("fallback to env: %s", res.raw)
	}

	// Rejections change nothing.
	bad := []map[string]any{
		{"gateways.unknown": true},
		{billing.KeyPayPalEnabled: "yes"},
		{billing.KeyPayPalEnv: "staging"},
		{billing.KeyDefaultGateway: "bitcoin"},
		{billing.KeyManualEmail: "not an email"},
		{"payments.manual_whatsapp": "+98 912 000 0000"}, // retired with audit F-23
		{billing.KeyPayPalClientSecret: 12},
		{billing.KeyPayPalClientSecret: strings.Repeat("x", 513)},
		{"payout_state": true},
	}
	var before int64
	e.db.Model(&model.AuditLog{}).Count(&before)
	for _, body := range bad {
		e.expectError(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, body), http.StatusBadRequest, "invalid", fmt.Sprint(body))
	}
	e.expectError(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, "[1]"), http.StatusBadRequest, "invalid", "array")
	e.expectError(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, "{"), http.StatusBadRequest, "invalid", "broken json")
	var after int64
	e.db.Model(&model.AuditLog{}).Count(&after)
	if after != before {
		t.Fatal("a rejected save was audited")
	}
	// The default must stay enabled, in either order.
	e.expectError(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{billing.KeyDefaultGateway: "manual", billing.KeyManualEnabled: false}),
		http.StatusBadRequest, "invalid", "default disabled")
	e.expectError(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{billing.KeyStripeEnabled: false}),
		http.StatusBadRequest, "invalid", "disable the default")
	if res = get(); nested(res, "settings", billing.KeyStripeEnabled) != true || nested(res, "settings", billing.KeyDefaultGateway) != "stripe" {
		t.Fatalf("a rejected save partially applied: %s", res.raw)
	}
	e.expectOK(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{billing.KeyDefaultGateway: "paypal"}), "paypal is on, so it can be the default")
	e.expectOK(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{billing.KeyDefaultGateway: "stripe", billing.KeyStripeEnabled: true}), "back")

	// Nothing the admin saved reached the log.
	e.assertLogsClean()
	if strings.Contains(e.logs.String(), `"/api/v1/admin/settings"`) == false {
		t.Fatal("expected the route to be logged")
	}
}

func testGatewaysListing(t *testing.T, e *env) {
	admin := e.admin()
	c := e.client()
	e.expectError(e.do(http.MethodGet, "/api/v1/billing/gateways", "", nil), http.StatusUnauthorized, "unauthorized", "anonymous")

	res := e.do(http.MethodGet, "/api/v1/billing/gateways", c.token, nil)
	e.expectOK(res, "gateways")
	if got := strList(t, res.body["enabled"]); strings.Join(got, ",") != "stripe,manual" || res.body["default"] != "stripe" {
		t.Fatalf("fresh database: %s", res.raw)
	}
	e.enablePayPal(admin)
	e.expectOK(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{billing.KeyDefaultGateway: "paypal"}), "default paypal")
	res = e.do(http.MethodGet, "/api/v1/billing/gateways", c.token, nil)
	if got := strList(t, res.body["enabled"]); strings.Join(got, ",") != "stripe,paypal,manual" || res.body["default"] != "paypal" {
		t.Fatalf("with paypal: %s", res.raw)
	}
	for _, secret := range []string{stripeKey, stripeHookKey, paypalSecret, paypalHookID, paypalClient} {
		if strings.Contains(res.raw, secret) {
			t.Fatalf("a credential appears in the gateway list: %s", res.raw)
		}
	}
	// A booking with no gateway named goes to the settings default.
	w := e.newWorld()
	book := e.book(w.client, w, e.slotAfter(e.slots(w.client, w.profile.ID), 5*time.Hour), nil)
	e.expectOK(book, "default gateway")
	if book.body["gateway"] != "paypal" {
		t.Fatalf("the default gateway was not used: %s", book.raw)
	}
}

// ---- Payout split

func testPayoutSplit(t *testing.T, e *env) {
	prices := []int32{50, 99, 3333, 3999, 4000, 4999, 12345}
	var codes int
	defer e.setSessionPlanPrice(4000)
	for _, price := range prices {
		// The central single-session plan prices the booking.
		e.setSessionPlanPrice(int(price))
		th, profile := e.seedTherapist(therapistSpec{timezone: "UTC", price: price})
		w := world{th: th, profile: profile}
		e.openAllWeek(th)
		w.client = e.selectedClient(profile)
		slots := e.slots(w.client, profile.ID)
		want, err := domain.ComputePayoutSplit(int64(price), domain.PlatformFeeBps)
		if err != nil {
			t.Fatal(err)
		}

		plain := e.bookingRow(e.bookingID(e.book(w.client, w, e.slotAfter(slots, 5*time.Hour), map[string]any{"gateway": "stripe"})))
		if plain.PriceCents != price || int64(plain.PlatformFeeCents) != want.PlatformFeeCents || int64(plain.TherapistPayoutCents) != want.TherapistPayoutCents ||
			plain.PlatformFeeCents+plain.TherapistPayoutCents != plain.PriceCents {
			t.Fatalf("price %d: fee %d + payout %d: %+v", price, plain.PlatformFeeCents, plain.TherapistPayoutCents, plain)
		}

		// Gift credit covers part of the price. The split does not move.
		credit := int32(price / 3)
		if credit < 1 {
			continue
		}
		codes++
		name := fmt.Sprintf("SPLITGIFT%03d", codes)
		e.giftCode(name, credit)
		gifted := e.book(w.client, w, e.slotAfter(slots, 8*time.Hour), map[string]any{"gateway": "stripe", "giftCode": name})
		if int64(price)-int64(credit) < domain.MinChargeCents {
			// A remainder under the card minimum is refused, and no booking is left behind.
			if gifted.code != http.StatusBadRequest || gifted.body["reason"] != "too_small" {
				t.Fatalf("price %d credit %d: %d %s", price, credit, gifted.code, gifted.raw)
			}
			if e.bookingCount(e.clientProfileID(w.client)) != 1 {
				t.Fatalf("price %d: a refused gift left a booking", price)
			}
			continue
		}
		e.expectOK(gifted, fmt.Sprintf("price %d with gift", price))
		g := e.bookingRow(e.bookingID(gifted))
		if g.GiftCreditCents != credit {
			t.Fatalf("price %d: credit %d, want %d", price, g.GiftCreditCents, credit)
		}
		if g.PlatformFeeCents+g.TherapistPayoutCents != g.PriceCents || g.PriceCents != price ||
			int64(g.PlatformFeeCents) != want.PlatformFeeCents || int64(g.TherapistPayoutCents) != want.TherapistPayoutCents {
			t.Fatalf("price %d with gift %d: fee %d + payout %d != price: %+v", price, g.GiftCreditCents, g.PlatformFeeCents, g.TherapistPayoutCents, g)
		}
		if g.GiftCreditCents > 0 && g.Status == "pending" {
			if c, _ := e.fstripe.last(http.MethodPost, "/v1/checkout/sessions"); !strings.Contains(c.body, fmt.Sprint(price-g.GiftCreditCents)) {
				t.Fatalf("price %d: the card is not charged price minus credit: %s", price, c.body)
			}
		}
	}
}

// ---- Gifts

func testGiftAdmin(t *testing.T, e *env) {
	admin := e.admin()
	w := e.newWorld()
	other := w.client                // the named recipient, who has chosen a therapist
	c := e.selectedClient(w.profile) // someone else who has too
	noProfile := e.client()

	// Issuance and void are admin-only.
	for _, who := range []person{{}, c, e.therapist()} {
		e.expectError(e.do(http.MethodPost, "/api/v1/admin/gift-codes", who.token, map[string]any{"amountCents": 1000, "currency": "USD"}), http.StatusUnauthorized, "unauthorized", "issue")
		e.expectError(e.do(http.MethodPost, "/api/v1/admin/gift-codes/"+uuid.NewString()+"/void", who.token, nil), http.StatusUnauthorized, "unauthorized", "void")
		e.expectError(e.do(http.MethodGet, "/api/v1/admin/gift-codes", who.token, nil), http.StatusUnauthorized, "unauthorized", "list")
	}
	issued := e.do(http.MethodPost, "/api/v1/admin/gift-codes", admin.token, map[string]any{
		"amountCents": 5000, "currency": "usd", "recipientEmail": e.userRow(other.id).Email, "note": "welcome",
	})
	e.expectOK(issued, "issue")
	code, _ := issued.body["code"].(string)
	if len(domain.NormalizeGiftCode(code)) != domain.GiftCodeLength {
		t.Fatalf("issued code %q", code)
	}
	e.track(code)
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/gift-codes", admin.token, map[string]any{"amountCents": 0, "currency": "USD"}), http.StatusBadRequest, "invalid", "zero amount")
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/gift-codes", admin.token, map[string]any{"amountCents": 10.5, "currency": "USD"}), http.StatusBadRequest, "invalid", "fractional amount")
	list := e.do(http.MethodGet, "/api/v1/admin/gift-codes", admin.token, nil)
	e.expectOK(list, "list")
	if codes, _ := list.body["codes"].([]any); len(codes) != 1 {
		t.Fatalf("list: %s", list.raw)
	}

	// The named recipient can preview; anyone else is told the code is not theirs.
	preview := e.do(http.MethodPost, "/api/v1/gift-codes/preview", other.token, map[string]any{"code": strings.ToLower(code)})
	e.expectOK(preview, "preview")
	p, _ := preview.body["preview"].(map[string]any)
	if p["creditCents"] != float64(4000) || p["chargeCents"] != float64(0) || p["currency"] != "USD" || p["code"] != domain.NormalizeGiftCode(code) {
		t.Fatalf("preview: %s", preview.raw)
	}
	e.expectError(e.do(http.MethodPost, "/api/v1/gift-codes/preview", noProfile.token, map[string]any{"code": code}), http.StatusNotFound, "no_profile", "no therapist chosen")
	res := e.do(http.MethodPost, "/api/v1/gift-codes/preview", c.token, map[string]any{"code": code})
	if res.code != http.StatusBadRequest || res.body["error"] != "recipient" {
		t.Fatalf("another client's preview: %d %s", res.code, res.raw)
	}
	e.expectError(e.do(http.MethodPost, "/api/v1/gift-codes/preview", other.token, map[string]any{"code": "NOSUCHCODE22"}), http.StatusNotFound, "not_found", "unknown")
	e.expectError(e.do(http.MethodPost, "/api/v1/gift-codes/preview", other.token, "{"), http.StatusNotFound, "not_found", "broken body")

	// Void ends it.
	var id string
	for _, row := range list.body["codes"].([]any) {
		id = row.(map[string]any)["id"].(string)
	}
	e.expectOK(e.do(http.MethodPost, "/api/v1/admin/gift-codes/"+id+"/void", admin.token, nil), "void")
	res = e.do(http.MethodPost, "/api/v1/gift-codes/preview", other.token, map[string]any{"code": code})
	if res.code != http.StatusBadRequest || res.body["error"] != "void" {
		t.Fatalf("voided preview: %d %s", res.code, res.raw)
	}
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/gift-codes/not-a-uuid/void", admin.token, nil), http.StatusBadRequest, "invalid", "bad id")

	// The code is a credential. No request line or body wrote it to the log.
	e.assertLogsClean()
}

// ---- Manual quote, auto subscription, dev fallback

func testManualQuote(t *testing.T, e *env) {
	admin := e.admin()
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	id := e.bookingID(e.book(w.client, w, e.slotAfter(slots, 80*time.Hour), map[string]any{"gateway": "manual"}))

	res := e.do(http.MethodGet, "/api/v1/bookings/"+id+"/manual-payment", w.client.token, nil)
	e.expectOK(res, "quote")
	if res.body["amountCents"] != float64(4000) || res.body["currency"] != "USD" || res.body["email"] != "pay@ronas.care" ||
		res.body["kind"] != "session" || res.body["reference"] == "" {
		t.Fatalf("quote with env defaults: %s", res.raw)
	}
	// Settings override the defaults.
	e.expectOK(e.do(http.MethodPut, "/api/v1/admin/settings", admin.token, map[string]any{
		billing.KeyManualEmail: "bank@example.test", billing.KeyManualDetails: "IBAN XX00",
	}), "manual settings")
	res = e.do(http.MethodGet, "/api/v1/bookings/"+id+"/manual-payment", w.client.token, nil)
	if res.body["email"] != "bank@example.test" || res.body["details"] != "IBAN XX00" || strings.Contains(res.raw, "wa.me") ||
		res.body["whatsapp"] != nil || res.body["whatsappUrl"] != nil {
		t.Fatalf("quote with settings: %s", res.raw)
	}
	// Someone else's booking, or none at all, gets the general quote: no amount, no booking detail.
	e.expectError(e.do(http.MethodGet, "/api/v1/bookings/"+id+"/manual-payment", e.client().token, nil), http.StatusNotFound, "no_profile", "no profile")
	for what, bookingID := range map[string]string{"another client's": id, "unknown": uuid.NewString(), "malformed": "nope"} {
		token := w.client.token
		if what == "another client's" {
			token = e.selectedClient(w.profile).token
		}
		general := e.do(http.MethodGet, "/api/v1/bookings/"+bookingID+"/manual-payment", token, nil)
		e.expectOK(general, what)
		if general.body["kind"] != "general" || general.body["amountCents"] != nil || general.body["reference"] == res.body["reference"] {
			t.Fatalf("%s booking: %s", what, general.raw)
		}
	}
	e.expectError(e.do(http.MethodGet, "/api/v1/bookings/"+id+"/manual-payment", "", nil), http.StatusUnauthorized, "unauthorized", "anonymous")

	plan := e.do(http.MethodGet, "/api/v1/billing/manual-payment?plan=care_monthly", w.client.token, nil)
	e.expectOK(plan, "plan quote")
	if plan.body["kind"] != "plan" || plan.body["amountCents"] == float64(0) {
		t.Fatalf("plan quote: %s", plan.raw)
	}
	e.expectError(e.do(http.MethodGet, "/api/v1/billing/manual-payment?plan=bogus", w.client.token, nil), http.StatusBadRequest, "invalid", "unknown plan")
}

func testAutoSweep(t *testing.T, e *env) {
	// Nothing is due on an empty database, and the sweep is safe to run twice.
	for i := 0; i < 2; i++ {
		res, err := e.pay.SweepAutoSubscriptions(t.Context(), time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		if res.Checked != 0 || res.Activated != 0 {
			t.Fatalf("sweep: %+v", res)
		}
	}
	// Consent without a delivered session does not subscribe anyone.
	w := e.newWorld()
	if err := e.db.Model(&model.ClientProfile{}).Where("id = ?", e.clientProfileID(w.client)).Update("auto_renew_opt_in", true).Error; err != nil {
		t.Fatal(err)
	}
	res, err := e.pay.SweepAutoSubscriptions(t.Context(), time.Now().UTC())
	if err != nil || res.Activated != 0 {
		t.Fatalf("sweep without a delivered session: %+v %v", res, err)
	}
	// The consent route.
	on := e.do(http.MethodPut, "/api/v1/billing/auto-renew", w.client.token, map[string]any{"enabled": false})
	e.expectOK(on, "auto renew off")
	e.expectError(e.do(http.MethodPut, "/api/v1/billing/auto-renew", w.client.token, map[string]any{}), http.StatusBadRequest, "invalid", "missing flag")
}

func testDevFallback(t *testing.T, e *env) {
	// Stripe is on by default, but with no credentials a non-production API falls
	// back to dev and confirms the booking without a charge.
	e.registry.Register(stripegw.New(billing.NewStore(e.db, e.cipher, billing.Env{}), stripegw.WithAPIURL(e.fstripe.srv.URL)))
	defer e.registry.Register(e.stripeGW)

	w := e.newWorld()
	res := e.book(w.client, w, e.slotAfter(e.slots(w.client, w.profile.ID), 5*time.Hour), nil)
	e.expectOK(res, "book with no gateway configured")
	b := e.bookingRow(e.bookingID(res))
	// The dev path counts as paid so a laptop can join its own session.
	if b.Status != "confirmed" || b.PaymentStatus != "paid" || b.PaymentProvider != "none" || b.VideoRoomURL == nil {
		t.Fatalf("dev booking: %+v", b)
	}
	if e.fstripe.count("", "/v1/") != 0 {
		t.Fatal("an unconfigured gateway reached Stripe")
	}
	// Cancelling needs no refund call either.
	e.expectOK(e.cancel(w.client.token, b.ID.String()), "cancel")
	if e.fstripe.count("", "/v1/") != 0 {
		t.Fatal("a refund went to Stripe for a booking that was never charged")
	}
}

func signStripe(raw []byte, secret string, at time.Time) string {
	return stripewebhook.GenerateTestSignedPayload(&stripewebhook.UnsignedPayload{Payload: raw, Secret: secret, Timestamp: at}).Header
}
