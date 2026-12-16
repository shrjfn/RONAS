package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/model"
)

// Phase 12: payment reconciliation. Money the provider moves back is recorded,
// bank transfers have limits, and staff edits follow the session's state.
func TestPhase12(t *testing.T) {
	e := newPayEnv(t)
	cases := []struct {
		name string
		run  func(*testing.T, *env)
	}{
		{"a stripe dashboard refund is recorded and closes the room", testStripeDashboardRefund},
		{"a stripe chargeback holds the payout until it is decided", testStripeDispute},
		{"a refund of a package charge voids the package", testPackageRefund},
		{"paypal refunds and disputes are recorded", testPayPalReversals},
		{"bank transfer has a lead time, a cap, and a deadline", testTransferLimits},
		{"a monthly plan by transfer must fit the unpaid cap", testTransferMonthlyPlan},
		{"staff edit sessions only along valid changes", testAdminSessionEdits},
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

// paidStripeBooking books a session through Stripe and confirms it by webhook.
// Its payment intent is pi_test_<first 8 of the id>.
func (e *env) paidStripeBooking(w world, after time.Duration) string {
	e.t.Helper()
	res := e.book(w.client, w, e.slotAfter(e.slots(w.client, w.profile.ID), after), map[string]any{"gateway": "stripe"})
	e.expectOK(res, "book")
	id := e.bookingID(res)
	raw, headers := stripeEvent(e.t, stripeHookKey, "evt_paid_"+id[:8], "checkout.session.completed", completedSession(id, nil))
	e.expectReceived(e.stripeHook(raw, headers), "paid")
	if b := e.bookingRow(id); b.PaymentStatus != "paid" {
		e.t.Fatalf("not paid: %s", b.PaymentStatus)
	}
	return id
}

func (e *env) stripeSend(id, typ string, object map[string]any) {
	e.t.Helper()
	raw, headers := stripeEvent(e.t, stripeHookKey, id, typ, object)
	e.expectReceived(e.stripeHook(raw, headers), typ)
}

func charge(intent string, refunded bool, amountRefunded int) map[string]any {
	return map[string]any{
		"id": "ch_" + intent, "object": "charge", "payment_intent": intent, "amount": 4000,
		"amount_refunded": amountRefunded, "refunded": refunded, "currency": "usd",
	}
}

func dispute(intent, status string) map[string]any {
	return map[string]any{"id": "dp_" + intent, "object": "dispute", "payment_intent": intent, "amount": 4000, "currency": "usd", "status": status}
}

// startSoon moves a booking into its join window.
func (e *env) startSoon(id string) {
	e.t.Helper()
	if err := e.db.Model(&model.Booking{}).Where("id = ?", id).Update("starts_at", time.Now().UTC().Add(5*time.Minute)).Error; err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) overviewBilling(admin person) map[string]any {
	e.t.Helper()
	res := e.do(http.MethodGet, "/api/v1/admin/overview", admin.token, nil)
	e.expectOK(res, "overview")
	return res.body["billing"].(map[string]any)
}

func (e *env) expectOKRes(res response, what string) response {
	e.t.Helper()
	e.expectOK(res, what)
	return res
}

func testStripeDashboardRefund(t *testing.T, e *env) {
	w := e.newWorld()
	id := e.paidStripeBooking(w, 30*time.Hour)
	intent := "pi_test_" + id[:8]

	// A partial refund changes nothing: staff decide what it means.
	e.stripeSend("evt_p12_partial", "charge.refunded", charge(intent, false, 1000))
	if b := e.bookingRow(id); b.PaymentStatus != "paid" {
		t.Fatalf("a partial refund changed the booking: %s", b.PaymentStatus)
	}

	e.stripeSend("evt_p12_full", "charge.refunded", charge(intent, true, 4000))
	e.stripeSend("evt_p12_full", "charge.refunded", charge(intent, true, 4000))
	b := e.bookingRow(id)
	if b.PaymentStatus != "refunded" || b.Status != "confirmed" {
		t.Fatalf("dashboard refund: status %s payment %s", b.Status, b.PaymentStatus)
	}
	if e.eventRows("stripe", "evt_p12_full") != 1 {
		t.Fatal("the replayed refund event was stored twice")
	}

	e.startSoon(id)
	e.expectError(e.do(http.MethodPost, "/api/v1/sessions/"+id+"/token", w.client.token, nil),
		http.StatusForbidden, "payment_required", "join a refunded session")
	e.expectError(e.do(http.MethodPost, "/api/v1/sessions/"+id+"/token", w.th.token, nil),
		http.StatusForbidden, "payment_required", "the therapist cannot open it either")

	if got := e.overviewBilling(e.admin())["paymentIssues"]; got != float64(1) {
		t.Fatalf("overview payment issues: %v", got)
	}
}

func testStripeDispute(t *testing.T, e *env) {
	w := e.newWorld()
	id := e.paidStripeBooking(w, 30*time.Hour)
	intent := "pi_test_" + id[:8]
	// As if the money had been collected for a later payout.
	if err := e.db.Model(&model.Booking{}).Where("id = ?", id).Update("payout_state", "owed").Error; err != nil {
		t.Fatal(err)
	}

	e.stripeSend("evt_p12_dp1", "charge.dispute.created", dispute(intent, "needs_response"))
	if b := e.bookingRow(id); b.PaymentStatus != "disputed" || b.PayoutState != "held" {
		t.Fatalf("dispute opened: %s / %s", b.PaymentStatus, b.PayoutState)
	}
	e.stripeSend("evt_p12_dp2", "charge.dispute.closed", dispute(intent, "won"))
	if b := e.bookingRow(id); b.PaymentStatus != "paid" || b.PayoutState != "owed" {
		t.Fatalf("dispute won: %s / %s", b.PaymentStatus, b.PayoutState)
	}
	e.stripeSend("evt_p12_dp3", "charge.dispute.created", dispute(intent, "needs_response"))
	e.stripeSend("evt_p12_dp4", "charge.dispute.closed", dispute(intent, "lost"))
	if b := e.bookingRow(id); b.PaymentStatus != "refunded" || b.PayoutState != "none" {
		t.Fatalf("dispute lost: %s / %s", b.PaymentStatus, b.PayoutState)
	}
}

func testPackageRefund(t *testing.T, e *env) {
	w := e.newWorld()
	id := e.paidStripeBooking(w, 30*time.Hour)
	b := e.bookingRow(id)
	intent := "pi_pkg_" + id[:8]
	now := time.Now().UTC()
	pkg := model.SessionPackage{
		ID: uuid.New(), ClientID: b.ClientID, TherapistID: b.TherapistID, SessionsTotal: 4, SessionPriceCents: 4000,
		PriceCents: 16000, Currency: "USD", Status: "active", StripePaymentIntentID: &intent,
		ExpiresAt: now.AddDate(0, 3, 0), CreatedAt: now, UpdatedAt: now,
	}
	if err := e.db.Create(&pkg).Error; err != nil {
		t.Fatal(err)
	}
	if err := e.db.Model(&model.Booking{}).Where("id = ?", id).
		Updates(map[string]any{"payment_status": "covered", "stripe_payment_intent_id": intent, "package_id": pkg.ID}).Error; err != nil {
		t.Fatal(err)
	}
	// 4000 back on a 16000 package is partial; Stripe says so.
	e.stripeSend("evt_p12_pkg_part", "charge.refunded", charge(intent, false, 4000))
	if b := e.bookingRow(id); b.PaymentStatus != "covered" {
		t.Fatalf("a partial package refund changed the booking: %s", b.PaymentStatus)
	}
	e.stripeSend("evt_p12_pkg_full", "charge.refunded", charge(intent, true, 16000))
	var after model.SessionPackage
	e.db.Where("id = ?", pkg.ID).Take(&after)
	if after.Status != "refunded" || e.bookingRow(id).PaymentStatus != "refunded" {
		t.Fatalf("package refund: package %s booking %s", after.Status, e.bookingRow(id).PaymentStatus)
	}
}

func testPayPalReversals(t *testing.T, e *env) {
	admin := e.admin()
	e.enablePayPal(admin)
	w := e.newWorld()
	first, second := e.paidStripeBooking(w, 30*time.Hour), e.paidStripeBooking(w, 60*time.Hour)
	for i, id := range []string{first, second} {
		capture := []string{"CAP-P12-A", "CAP-P12-B"}[i]
		if err := e.db.Model(&model.Booking{}).Where("id = ?", id).Updates(map[string]any{
			"payment_provider": "paypal", "paypal_capture_id": capture, "stripe_payment_intent_id": nil, "payout_state": "owed",
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	e.expectReceived(e.paypalHook(paypalEvent(t, "WH-P12-REF", "PAYMENT.CAPTURE.REFUNDED", map[string]any{
		"id": "REF-1", "amount": map[string]any{"currency_code": "USD", "value": "40.00"},
		"links": []any{
			map[string]any{"href": "https://api.sandbox.paypal.com/v2/payments/refunds/REF-1", "rel": "self"},
			map[string]any{"href": "https://api.sandbox.paypal.com/v2/payments/captures/CAP-P12-A", "rel": "up"},
		},
	})), "paypal refund")
	if b := e.bookingRow(first); b.PaymentStatus != "refunded" || b.PayoutState != "none" {
		t.Fatalf("paypal refund: %s / %s", b.PaymentStatus, b.PayoutState)
	}

	e.expectReceived(e.paypalHook(paypalEvent(t, "WH-P12-DSP", "CUSTOMER.DISPUTE.CREATED", map[string]any{
		"dispute_id":            "PP-D-1",
		"disputed_transactions": []any{map[string]any{"seller_transaction_id": "CAP-P12-B"}},
		"dispute_amount":        map[string]any{"currency_code": "USD", "value": "40.00"},
	})), "paypal dispute")
	if b := e.bookingRow(second); b.PaymentStatus != "disputed" || b.PayoutState != "held" {
		t.Fatalf("paypal dispute: %s / %s", b.PaymentStatus, b.PayoutState)
	}
	e.expectReceived(e.paypalHook(paypalEvent(t, "WH-P12-RES", "CUSTOMER.DISPUTE.RESOLVED", map[string]any{
		"dispute_id":            "PP-D-1",
		"disputed_transactions": []any{map[string]any{"seller_transaction_id": "CAP-P12-B"}},
		"dispute_outcome":       map[string]any{"outcome_code": "RESOLVED_SELLER_FAVOUR"},
	})), "paypal dispute resolved")
	if b := e.bookingRow(second); b.PaymentStatus != "paid" || b.PayoutState != "owed" {
		t.Fatalf("paypal dispute won: %s / %s", b.PaymentStatus, b.PayoutState)
	}
}

func testTransferLimits(t *testing.T, e *env) {
	e.setting(billing.KeyManualEnabled, true)
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	manual := map[string]any{"gateway": "manual"}

	e.expectError(e.book(w.client, w, e.slotAfter(slots, 30*time.Hour), manual),
		http.StatusConflict, "transfer_too_soon", "a transfer cannot arrive in time")
	var held int64
	e.db.Model(&model.Booking{}).Where("client_id = ? AND status IN ?", e.clientProfileID(w.client), []string{"pending", "confirmed"}).Count(&held)
	if held != 0 {
		t.Fatalf("the refused booking kept its slot: %d", held)
	}

	first := e.bookingID(e.expectOKRes(e.book(w.client, w, e.slotAfter(slots, 80*time.Hour), manual), "first transfer"))
	second := e.bookingID(e.expectOKRes(e.book(w.client, w, e.slotAfter(slots, 110*time.Hour), manual), "second transfer"))
	b := e.bookingRow(first)
	if b.Status != "confirmed" || b.PaymentStatus != "unpaid" || b.PaymentProvider != "manual" {
		t.Fatalf("transfer booking: %s %s %s", b.Status, b.PaymentStatus, b.PaymentProvider)
	}
	e.expectError(e.book(w.client, w, e.slotAfter(slots, 140*time.Hour), manual),
		http.StatusConflict, "unpaid_limit", "a third unpaid transfer")
	// Card payment is still open to them.
	e.expectOK(e.book(w.client, w, e.slotAfter(slots, 140*time.Hour), map[string]any{"gateway": "stripe"}), "card instead")

	quote := e.do(http.MethodGet, "/api/v1/bookings/"+first+"/manual-payment", w.client.token, nil)
	e.expectOK(quote, "quote")
	payBy, _ := time.Parse(time.RFC3339, quote.body["payBy"].(string))
	if want := b.StartsAt.Add(-48 * time.Hour); !payBy.Equal(want.Truncate(time.Second)) {
		t.Fatalf("pay by %s, want %s", payBy, want)
	}

	// No room until paid.
	e.startSoon(second)
	e.expectError(e.do(http.MethodPost, "/api/v1/sessions/"+second+"/token", w.client.token, nil),
		http.StatusForbidden, "payment_required", "join an unpaid transfer session")

	// The deadline passes for the first: it is released, the other stays.
	if err := e.db.Model(&model.Booking{}).Where("id = ?", first).Update("starts_at", time.Now().UTC().Add(47*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if err := e.db.Model(&model.Booking{}).Where("id = ?", second).Update("starts_at", time.Now().UTC().Add(100*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	released, err := e.pay.SweepUnpaidTransfers(t.Context())
	if err != nil || released != 1 {
		t.Fatalf("sweep: %d %v", released, err)
	}
	if b := e.bookingRow(first); b.Status != "cancelled_by_admin" {
		t.Fatalf("past its pay-by time: %s", b.Status)
	}
	if b := e.bookingRow(second); b.Status != "confirmed" {
		t.Fatalf("a session still in time was released: %s", b.Status)
	}
	if got := e.overviewBilling(e.admin())["awaitingTransfer"]; got != float64(1) {
		t.Fatalf("overview awaiting transfer: %v", got)
	}
}

func testTransferMonthlyPlan(t *testing.T, e *env) {
	e.setting(billing.KeyManualEnabled, true)
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	e.expectError(e.do(http.MethodPost, "/api/v1/billing/monthly-plan", w.client.token, map[string]any{
		"startsAtMs": e.slotAfter(slots, 80*time.Hour), "gateway": "manual",
	}), http.StatusConflict, "unpaid_limit", "four unpaid sessions at once")
	var n int64
	e.db.Model(&model.Booking{}).Where("client_id = ?", e.clientProfileID(w.client)).Count(&n)
	if n != 0 {
		t.Fatalf("a refused plan reserved %d sessions", n)
	}
}

func testAdminSessionEdits(t *testing.T, e *env) {
	e.setting(billing.KeyManualEnabled, true)
	admin := e.admin()
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	card := e.paidStripeBooking(w, 30*time.Hour)
	transfer := e.bookingID(e.expectOKRes(e.book(w.client, w, e.slotAfter(slots, 80*time.Hour), map[string]any{"gateway": "manual"}), "transfer"))
	patch := func(id string, body map[string]any) response {
		return e.do(http.MethodPatch, "/api/v1/admin/sessions/"+id, admin.token, body)
	}

	// The form resends current values: no change, no error.
	e.expectOK(patch(card, map[string]any{"status": "confirmed", "paymentStatus": "paid"}), "unchanged")
	e.expectError(patch(card, map[string]any{"status": "completed"}), http.StatusConflict, "invalid_transition", "complete a future session")
	e.expectError(patch(card, map[string]any{"status": "cancelled_by_admin"}), http.StatusConflict, "invalid_transition", "cancel by edit")
	e.expectError(patch(card, map[string]any{"paymentStatus": "refunded"}), http.StatusConflict, "invalid_transition", "refund by edit")
	e.expectError(patch(card, map[string]any{"startsAt": time.Now().UTC().Add(200 * time.Hour)}), http.StatusConflict, "invalid_transition", "move by edit")
	e.expectError(patch(card, map[string]any{"format": "hologram"}), http.StatusBadRequest, "invalid", "unknown format")
	e.expectOK(patch(card, map[string]any{"format": "audio"}), "format of an upcoming session")

	// A card booking cannot be marked paid by hand; an arrived transfer can.
	if err := e.db.Model(&model.Booking{}).Where("id = ?", card).Update("payment_status", "unpaid").Error; err != nil {
		t.Fatal(err)
	}
	e.expectError(patch(card, map[string]any{"paymentStatus": "paid"}), http.StatusConflict, "invalid_transition", "mark a card booking paid")
	e.expectOK(patch(transfer, map[string]any{"paymentStatus": "paid"}), "transfer arrived")
	if b := e.bookingRow(transfer); b.PaymentStatus != "paid" || b.PayoutState != "owed" {
		t.Fatalf("transfer marked paid: %s / %s", b.PaymentStatus, b.PayoutState)
	}

	// Once it has ended, a session can be marked completed.
	if err := e.db.Model(&model.Booking{}).Where("id = ?", transfer).Update("starts_at", time.Now().UTC().Add(-2*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	e.expectOK(patch(transfer, map[string]any{"status": "completed"}), "complete an ended session")
	if b := e.bookingRow(transfer); b.Status != "completed" {
		t.Fatalf("completed: %s", b.Status)
	}
}
