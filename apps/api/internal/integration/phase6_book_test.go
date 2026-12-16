package integration

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/model"
)

func (e *env) book(c person, w world, ms int64, over map[string]any) response {
	e.t.Helper()
	return e.do(http.MethodPost, "/api/v1/bookings", c.token, e.bookBody(w, ms, over))
}

// markPaid is what the phase 7 webhook will do: confirm the held booking as paid.
func (e *env) markPaid(id string, over map[string]any) {
	e.t.Helper()
	updates := merge(map[string]any{"status": "confirmed", "payment_status": "paid", "stripe_payment_intent_id": "pi_test_" + id[:8]}, over)
	if err := e.db.Model(&model.Booking{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) cancel(token, id string) response {
	e.t.Helper()
	return e.do(http.MethodPost, "/api/v1/bookings/"+id+"/cancel", token, nil)
}

func testBookRejectsNonSlot(t *testing.T, e *env) {
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	ms := e.slotAfter(slots, 5*time.Hour)
	now := time.Now()
	rejected := map[string]int64{
		"one millisecond off":    ms + 1,
		"half past":              ms + 30*60*1000,
		"inside the lead time":   now.Add(30 * time.Minute).UnixMilli(),
		"in the past":            now.Add(-3 * time.Hour).UnixMilli(),
		"beyond the horizon":     now.AddDate(0, 0, 40).Truncate(time.Hour).UnixMilli(),
		"an hour the day before": ms - 24*3600*1000 - 1,
		"a made up large number": 4102444800000,
	}
	for name, at := range rejected {
		e.expectError(e.book(w.client, w, at, nil), http.StatusConflict, "slot_taken", name)
		e.expectError(e.do(http.MethodPost, "/api/v1/bookings/intro", w.client.token,
			map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": at}), http.StatusConflict, "slot_taken", "intro "+name)
	}
	if n := e.bookingCount(e.clientProfileID(w.client)); n != 0 {
		t.Fatalf("a rejected slot left %d bookings", n)
	}
	if e.stripe.CheckoutCount() != 0 || e.rooms.Count() != 0 {
		t.Fatal("a rejected slot reached the gateway or the room provider")
	}

	invalid := map[string]map[string]any{
		"zero time":         {"therapistId": w.profile.ID.String(), "startsAtMs": 0},
		"negative time":     {"therapistId": w.profile.ID.String(), "startsAtMs": -1},
		"missing time":      {"therapistId": w.profile.ID.String()},
		"time as text":      {"therapistId": w.profile.ID.String(), "startsAtMs": "soon"},
		"fractional time":   {"therapistId": w.profile.ID.String(), "startsAtMs": 1.5},
		"bad therapist id":  {"therapistId": "nope", "startsAtMs": ms},
		"missing therapist": {"startsAtMs": ms},
		"unknown format":    {"therapistId": w.profile.ID.String(), "startsAtMs": ms, "format": "phone"},
		"empty format":      {"therapistId": w.profile.ID.String(), "startsAtMs": ms, "format": ""},
		"unknown payWith":   {"therapistId": w.profile.ID.String(), "startsAtMs": ms, "payWith": "gift"},
		"unknown gateway":   {"therapistId": w.profile.ID.String(), "startsAtMs": ms, "gateway": "venmo"},
		"dev gateway":       {"therapistId": w.profile.ID.String(), "startsAtMs": ms, "gateway": "dev"},
		"long gift code":    {"therapistId": w.profile.ID.String(), "startsAtMs": ms, "giftCode": strings.Repeat("A", 33)},
	}
	for name, body := range invalid {
		e.expectError(e.do(http.MethodPost, "/api/v1/bookings", w.client.token, body), http.StatusBadRequest, "invalid", name)
	}
	e.expectError(e.do(http.MethodPost, "/api/v1/bookings", w.client.token, "{not json"), http.StatusBadRequest, "invalid", "malformed")

	// An open slot books once. The next client finds it gone.
	e.expectOK(e.book(w.client, w, ms, nil), "open slot")
	other := e.selectedClient(w.profile)
	e.expectError(e.book(other, w, ms, nil), http.StatusConflict, "slot_taken", "second client, same slot")
}

func testBookSelectedTherapistOnly(t *testing.T, e *env) {
	w := e.newWorld()
	ms := e.slotAfter(e.slots(w.client, w.profile.ID), 5*time.Hour)
	otherTh, otherRow := e.seedTherapist(therapistSpec{timezone: "UTC"})
	e.openAllWeek(otherTh)

	// A different approved therapist is not bookable.
	e.expectError(e.do(http.MethodPost, "/api/v1/bookings", w.client.token,
		map[string]any{"therapistId": otherRow.ID.String(), "startsAtMs": e.slotAfter(e.slots(w.client, otherRow.ID), 5*time.Hour)}),
		http.StatusBadRequest, "invalid", "another approved therapist")
	e.expectError(e.do(http.MethodPost, "/api/v1/bookings/intro", w.client.token,
		map[string]any{"therapistId": otherRow.ID.String(), "startsAtMs": ms}), http.StatusBadRequest, "invalid", "intro with another therapist")

	// A client who selected nobody cannot book.
	unselected := e.intakeClient(nil)
	e.expectError(e.book(unselected, w, ms, nil), http.StatusBadRequest, "invalid", "no selection")
	// A client with no profile at all gets no_profile.
	e.expectError(e.book(e.client(), w, ms, nil), http.StatusNotFound, "no_profile", "no profile")
	e.expectError(e.do(http.MethodPost, "/api/v1/bookings/intro", e.client().token,
		map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": ms}), http.StatusNotFound, "no_profile", "intro, no profile")

	// Clearing the selection ends it.
	e.expectOK(e.do(http.MethodDelete, "/api/v1/matches/selection", w.client.token, nil), "clear")
	e.expectError(e.book(w.client, w, ms, nil), http.StatusBadRequest, "invalid", "cleared selection")
	e.expectOK(e.do(http.MethodPost, "/api/v1/matches/selection", w.client.token, map[string]any{"therapistId": w.profile.ID.String()}), "select again")

	// A therapist who is no longer approved is not bookable, even when selected.
	if err := e.db.Model(&model.TherapistProfile{}).Where("id = ?", w.profile.ID).Update("vetting_status", "in_review").Error; err != nil {
		t.Fatal(err)
	}
	e.expectError(e.book(w.client, w, ms, nil), http.StatusBadRequest, "invalid", "no longer approved")
	e.expectError(e.do(http.MethodPost, "/api/v1/bookings/intro", w.client.token,
		map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": ms}), http.StatusBadRequest, "invalid", "intro, no longer approved")
	if n := e.bookingCount(e.clientProfileID(w.client)); n != 0 {
		t.Fatalf("%d bookings were written", n)
	}
}

func testBookDefaultGateway(t *testing.T, e *env) {
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	ms := e.slotAfter(slots, 5*time.Hour)

	// The body names an amount. It is ignored: the server prices the session.
	res := e.book(w.client, w, ms, map[string]any{"amountCents": 1, "priceCents": 1, "format": "audio"})
	e.expectOK(res, "book")
	id := e.bookingID(res)
	if res.body["gateway"] != "stripe" || res.body["checkoutUrl"] != "https://pay.fake.test/stripe/"+id {
		t.Fatalf("response: %s", res.raw)
	}
	b := e.bookingRow(id)
	if b.Status != "pending" || b.PaymentStatus != "unpaid" || b.PaymentProvider != "stripe" ||
		b.PriceCents != 4000 || b.PlatformFeeCents != 1000 || b.TherapistPayoutCents != 3000 ||
		b.Currency != "USD" || b.DurationMin != 50 || b.Format != "audio" || b.GiftCreditCents != 0 ||
		b.StartsAt.UnixMilli() != ms || b.IsIntroSession || b.PackageID != nil || b.SubscriptionID != nil {
		t.Fatalf("booking row: %+v", b)
	}
	if b.StripeCheckoutSessionID == nil || *b.StripeCheckoutSessionID != "fake_stripe_1" || b.PayPalOrderID != nil {
		t.Fatalf("provider reference not stored: %+v", b)
	}
	if b.VideoRoomURL != nil || e.rooms.Count() != 0 {
		t.Fatal("a pending booking must not have a room before payment")
	}
	if e.paypal.CheckoutCount() != 0 || e.dev.CheckoutCount() != 0 || e.stripe.CheckoutCount() != 1 {
		t.Fatal("the default gateway is the only one called")
	}
	co, _ := e.stripe.LastCheckout()
	if co.AmountCents != 4000 || co.Currency != "USD" || co.Kind != billing.KindSession || co.BookingID != id || co.PackageID != "" ||
		co.PlatformFeeCents != 1000 || co.TherapistPayoutCents != 3000 || co.PayoutAccountID != "" || co.Locale != "fa" {
		t.Fatalf("checkout: %+v", co)
	}
	if co.ClientEmail != e.userRow(w.client.id).Email {
		t.Fatal("the checkout does not carry the client's email")
	}
	// The hold lasts 30 minutes.
	if d := time.Until(co.ExpiresAt); d < 29*time.Minute || d > 31*time.Minute {
		t.Fatalf("checkout hold expires in %s, want 30 minutes", d)
	}
	if co.SuccessURL != "https://app.example.test/fa/dashboard?paid=1" ||
		!strings.HasPrefix(co.CancelURL, "https://app.example.test/fa/book?plan=single&slot=") || !strings.HasSuffix(co.CancelURL, "&format=audio") {
		t.Fatalf("return urls: %q %q", co.SuccessURL, co.CancelURL)
	}
	// The held slot is gone from the offered list.
	for _, s := range e.slots(w.client, w.profile.ID) {
		if s == ms {
			t.Fatal("a pending hold must keep its slot")
		}
	}

	// The locale in the body picks the return links. Anything else is fa.
	ms2 := e.slotAfter(slots, 30*time.Hour)
	e.expectOK(e.book(w.client, w, ms2, map[string]any{"locale": "en"}), "english")
	co, _ = e.stripe.LastCheckout()
	if !strings.Contains(co.SuccessURL, "/en/dashboard") {
		t.Fatalf("locale en: %q", co.SuccessURL)
	}
	ms3 := e.slotAfter(slots, 31*time.Hour)
	e.expectOK(e.book(w.client, w, ms3, map[string]any{"locale": "de"}), "unknown locale")
	co, _ = e.stripe.LastCheckout()
	if !strings.Contains(co.SuccessURL, "/fa/dashboard") {
		t.Fatalf("locale de: %q", co.SuccessURL)
	}

	// A payout account is passed only when the therapist can receive one.
	if err := e.db.Model(&model.TherapistProfile{}).Where("id = ?", w.profile.ID).
		Updates(map[string]any{"payouts_enabled": true, "stripe_account_id": "acct_test"}).Error; err != nil {
		t.Fatal(err)
	}
	e.expectOK(e.book(w.client, w, e.slotAfter(slots, 32*time.Hour), nil), "with payouts")
	co, _ = e.stripe.LastCheckout()
	if co.PayoutAccountID != "acct_test" {
		t.Fatalf("payout account %q", co.PayoutAccountID)
	}

	// A gateway that cannot start the checkout releases the hold.
	e.stripe.CheckoutErr = errors.New("provider down")
	failed := e.slotAfter(slots, 40*time.Hour)
	res = e.book(w.client, w, failed, nil)
	e.expectError(res, http.StatusBadGateway, "payment_failed", "checkout failure")
	var cancelled int64
	e.db.Model(&model.Booking{}).Where("client_id = ? AND starts_at = ? AND status = ?", e.clientProfileID(w.client), time.UnixMilli(failed).UTC(), "cancelled_by_client").Count(&cancelled)
	if cancelled != 1 {
		t.Fatal("the failed hold was not released")
	}
	if e.ledger.ReleaseCount() == 0 {
		t.Fatal("the gift hold is released on failure")
	}
	found := false
	for _, s := range e.slots(w.client, w.profile.ID) {
		found = found || s == failed
	}
	if !found {
		t.Fatal("the slot is open again after a failed checkout")
	}
	// A gateway that reports itself unavailable maps to the same code as a disabled one.
	e.stripe.CheckoutErr = billing.ErrGatewayUnavailable
	e.expectError(e.book(w.client, w, failed, nil), http.StatusBadRequest, "gateway_unavailable", "gateway reports unavailable")
}

func testGatewayRouting(t *testing.T, e *env) {
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	n := 4
	next := func() int64 { n += 3; return e.slotAfter(slots, time.Duration(n)*time.Hour) }

	// PayPal ships disabled. A request that names it is refused and nothing is called.
	e.expectError(e.book(w.client, w, next(), map[string]any{"gateway": "paypal"}), http.StatusBadRequest, "gateway_unavailable", "paypal disabled")
	if e.paypal.CheckoutCount()+e.stripe.CheckoutCount()+e.dev.CheckoutCount() != 0 {
		t.Fatal("a disabled gateway was called")
	}
	if e.bookingCount(e.clientProfileID(w.client)) != 0 {
		t.Fatal("a refused gateway left a booking")
	}

	// Enabled, a paypal request reaches the PayPal fake and never the Stripe fake.
	e.setting("gateways.paypal.enabled", true)
	res := e.book(w.client, w, next(), map[string]any{"gateway": "paypal"})
	e.expectOK(res, "paypal")
	id := e.bookingID(res)
	if res.body["gateway"] != "paypal" || res.body["checkoutUrl"] != "https://pay.fake.test/paypal/"+id {
		t.Fatalf("paypal response: %s", res.raw)
	}
	if e.paypal.CheckoutCount() != 1 || e.stripe.CheckoutCount() != 0 || e.dev.CheckoutCount() != 0 {
		t.Fatalf("calls: paypal %d stripe %d dev %d", e.paypal.CheckoutCount(), e.stripe.CheckoutCount(), e.dev.CheckoutCount())
	}
	b := e.bookingRow(id)
	if b.PaymentProvider != "paypal" || b.PayPalOrderID == nil || *b.PayPalOrderID != "fake_paypal_1" || b.StripeCheckoutSessionID != nil || b.Status != "pending" {
		t.Fatalf("paypal booking: %+v", b)
	}
	co, _ := e.paypal.LastCheckout()
	if co.AmountCents != 4000 || co.BookingID != id {
		t.Fatalf("paypal checkout: %+v", co)
	}

	// The default setting decides when the body names none.
	e.setting("gateways.default", "paypal")
	res = e.book(w.client, w, next(), nil)
	e.expectOK(res, "default paypal")
	if res.body["gateway"] != "paypal" || e.paypal.CheckoutCount() != 2 || e.stripe.CheckoutCount() != 0 {
		t.Fatalf("the default gateway was not used: %s", res.raw)
	}
	// An explicit gateway beats the default.
	res = e.book(w.client, w, next(), map[string]any{"gateway": "stripe"})
	e.expectOK(res, "explicit stripe")
	if res.body["gateway"] != "stripe" || e.stripe.CheckoutCount() != 1 || e.paypal.CheckoutCount() != 2 {
		t.Fatalf("explicit gateway: %s", res.raw)
	}

	// A disabled default, with no gateway named, is gateway_unavailable.
	e.setting("gateways.paypal.enabled", false)
	e.expectError(e.book(w.client, w, next(), nil), http.StatusBadRequest, "gateway_unavailable", "disabled default")
	e.setting("gateways.default", "stripe")
	e.setting("gateways.stripe.enabled", false)
	e.expectError(e.book(w.client, w, next(), nil), http.StatusBadRequest, "gateway_unavailable", "stripe off, default stripe")
	e.expectError(e.book(w.client, w, next(), map[string]any{"gateway": "stripe"}), http.StatusBadRequest, "gateway_unavailable", "stripe off, named")

	// Manual confirms the booking unpaid, with a room, and calls no checkout.
	before := e.stripe.CheckoutCount() + e.paypal.CheckoutCount()
	res = e.book(w.client, w, e.slotAfter(slots, 90*time.Hour), map[string]any{"gateway": "manual"}) // a transfer needs 72 hours
	e.expectOK(res, "manual")
	if _, has := res.body["checkoutUrl"]; has {
		t.Fatalf("manual returns no checkout url: %s", res.raw)
	}
	b = e.bookingRow(e.bookingID(res))
	if b.Status != "confirmed" || b.PaymentStatus != "unpaid" || b.PaymentProvider != "manual" || b.VideoRoomURL == nil {
		t.Fatalf("manual booking: %+v", b)
	}
	if e.stripe.CheckoutCount()+e.paypal.CheckoutCount() != before {
		t.Fatal("manual called a card gateway")
	}

	// A gateway that is switched on but not configured falls back to dev, which
	// confirms without a charge: today's behavior with no Stripe key.
	e.setting("gateways.stripe.enabled", true)
	e.stripe.Configured = false
	res = e.book(w.client, w, next(), nil)
	e.expectOK(res, "dev fallback")
	if _, has := res.body["checkoutUrl"]; has {
		t.Fatalf("dev returns no checkout url: %s", res.raw)
	}
	b = e.bookingRow(e.bookingID(res))
	if b.Status != "confirmed" || b.PaymentStatus != "paid" || b.PaymentProvider != "none" || b.VideoRoomURL == nil || b.StripeCheckoutSessionID != nil {
		t.Fatalf("dev booking: %+v", b)
	}
	if e.dev.CheckoutCount() != 1 || e.rooms.Count() != 2 {
		t.Fatalf("dev calls %d, rooms %d", e.dev.CheckoutCount(), e.rooms.Count())
	}
	// A disabled gateway never falls back to dev, even though dev is available.
	e.setting("gateways.paypal.enabled", false)
	e.expectError(e.book(w.client, w, next(), map[string]any{"gateway": "paypal"}), http.StatusBadRequest, "gateway_unavailable", "disabled does not fall back")
}

func (e *env) addSubscription(clientProfile uuid.UUID, sessions int32) model.Subscription {
	e.t.Helper()
	now := time.Now().UTC()
	stripeSub, stripeCustomer := "sub_"+uuid.NewString(), "cus_test"
	sub := model.Subscription{
		ID: uuid.New(), ClientID: clientProfile, StripeSubscriptionID: &stripeSub, StripeCustomerID: &stripeCustomer, Provider: "stripe",
		Plan: "care_monthly", Status: "active", SessionsPerPeriod: sessions, PriceCents: 12900, Currency: "USD",
		CurrentPeriodStart: now.Add(-24 * time.Hour), CurrentPeriodEnd: now.Add(29 * 24 * time.Hour), CreatedAt: now, UpdatedAt: now,
	}
	if err := e.db.Create(&sub).Error; err != nil {
		e.t.Fatal(err)
	}
	return sub
}

func (e *env) addPackage(clientProfile, therapist uuid.UUID, sessions, unitPrice int32, status string, expires time.Time) model.SessionPackage {
	e.t.Helper()
	now := time.Now().UTC()
	pkg := model.SessionPackage{
		ID: uuid.New(), ClientID: clientProfile, TherapistID: therapist, SessionsTotal: sessions, SessionPriceCents: unitPrice,
		PriceCents: unitPrice * sessions, Currency: "USD", Status: status, ExpiresAt: expires, CreatedAt: now, UpdatedAt: now,
	}
	if err := e.db.Create(&pkg).Error; err != nil {
		e.t.Fatal(err)
	}
	return pkg
}

func testCreditOrder(t *testing.T, e *env) {
	w := e.newWorld()
	cp := e.clientProfileID(w.client)
	slots := e.slots(w.client, w.profile.ID)
	n := 3
	next := func() int64 { n += 2; return e.slotAfter(slots, time.Duration(n)*time.Hour) }

	sub := e.addSubscription(cp, 2)
	pkg := e.addPackage(cp, w.profile.ID, 4, 3240, "active", time.Now().Add(100*24*time.Hour))

	// Subscription credit is spent first. A gift code and a package request change nothing.
	for i := 0; i < 2; i++ {
		res := e.book(w.client, w, next(), map[string]any{"payWith": "package", "giftCode": "NOPE-NOPE", "gateway": "paypal"})
		e.expectOK(res, "subscription credit")
		b := e.bookingRow(e.bookingID(res))
		if b.SubscriptionID == nil || *b.SubscriptionID != sub.ID || b.PackageID != nil ||
			b.Status != "confirmed" || b.PaymentStatus != "covered" || b.PaymentProvider != "none" ||
			b.PriceCents != 4000 || b.PlatformFeeCents != 1000 || b.TherapistPayoutCents != 3000 || b.VideoRoomURL == nil {
			t.Fatalf("subscription booking: %+v", b)
		}
	}
	// Then package credit, worth what the client paid for it.
	for i := 0; i < 4; i++ {
		res := e.book(w.client, w, next(), nil)
		e.expectOK(res, "package credit")
		b := e.bookingRow(e.bookingID(res))
		if b.PackageID == nil || *b.PackageID != pkg.ID || b.SubscriptionID != nil ||
			b.Status != "confirmed" || b.PaymentStatus != "covered" ||
			b.PriceCents != 3240 || b.PlatformFeeCents != 810 || b.TherapistPayoutCents != 2430 {
			t.Fatalf("package booking: %+v", b)
		}
	}
	if e.stripe.CheckoutCount()+e.paypal.CheckoutCount()+e.dev.CheckoutCount() != 0 || e.ledger.ReleaseCount() != 0 || len(e.ledger.Holds) != 0 {
		t.Fatal("credit bookings touched a gateway or the ledger")
	}
	if e.rooms.Count() != 6 {
		t.Fatalf("rooms %d, want one per booking", e.rooms.Count())
	}
	// With every credit spent the next booking is charged.
	res := e.book(w.client, w, next(), nil)
	e.expectOK(res, "charged after credit")
	if res.body["checkoutUrl"] == nil || e.stripe.CheckoutCount() != 1 {
		t.Fatalf("expected a charge: %s", res.raw)
	}

	// Credit that does not count: a package that is still pending, one past its expiry,
	// and a subscription that is not active.
	other := e.selectedClient(w.profile)
	ocp := e.clientProfileID(other)
	e.addPackage(ocp, w.profile.ID, 4, 3000, "pending", time.Now().Add(100*24*time.Hour))
	e.addPackage(ocp, w.profile.ID, 4, 3000, "active", time.Now().Add(-time.Hour))
	e.addPackage(ocp, w.profile.ID, 4, 3000, "refunded", time.Now().Add(100*24*time.Hour))
	pastDue := e.addSubscription(ocp, 4)
	e.db.Model(&model.Subscription{}).Where("id = ?", pastDue.ID).Update("status", "past_due")
	before := e.stripe.CheckoutCount()
	res = e.book(other, w, next(), nil)
	e.expectOK(res, "no usable credit")
	if e.stripe.CheckoutCount() != before+1 {
		t.Fatalf("credit that does not count was used: %s", res.raw)
	}

	// Of two packages, the one that expires first is spent first.
	third := e.selectedClient(w.profile)
	tcp := e.clientProfileID(third)
	later := e.addPackage(tcp, w.profile.ID, 4, 3000, "active", time.Now().Add(100*24*time.Hour))
	sooner := e.addPackage(tcp, w.profile.ID, 4, 3100, "active", time.Now().Add(10*24*time.Hour))
	_ = later
	b := e.bookingRow(e.bookingID(e.book(third, w, next(), nil)))
	if b.PackageID == nil || *b.PackageID != sooner.ID || b.PriceCents != 3100 {
		t.Fatalf("expected the sooner package: %+v", b)
	}
}

func testGiftCodes(t *testing.T, e *env) {
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	n := 3
	next := func() int64 { n += 2; return e.slotAfter(slots, time.Duration(n)*time.Hour) }
	rows := func() int64 { return e.bookingCount(e.clientProfileID(w.client)) }

	// Part of the session. The code is normalized, the amount is re-quoted, and the
	// charge is net of the gift. Nothing from the browser sets the amount.
	e.ledger.Add("GIFT2345ABCD", 1500, "USD")
	res := e.book(w.client, w, next(), map[string]any{"giftCode": " gift-2345-abcd ", "giftCents": 99999})
	e.expectOK(res, "partial gift")
	id := e.bookingID(res)
	co, _ := e.stripe.LastCheckout()
	if co.AmountCents != 2500 || res.body["checkoutUrl"] == nil {
		t.Fatalf("partial gift checkout %+v body %s", co, res.raw)
	}
	b := e.bookingRow(id)
	if b.GiftCreditCents != 1500 || b.Status != "pending" || b.PriceCents != 4000 || b.TherapistPayoutCents != 3000 {
		t.Fatalf("gift is not part of the therapist's share: %+v", b)
	}
	if len(e.ledger.Holds) != 1 || e.ledger.Holds[0].AmountCents != 1500 || e.ledger.Holds[0].BookingID.String() != id || len(e.ledger.Settled) != 0 {
		t.Fatalf("holds %+v settled %v", e.ledger.Holds, e.ledger.Settled)
	}
	if co.PayoutAccountID != "" {
		t.Fatal("a part-gifted session is not a destination charge")
	}

	// A gift that covers the whole session confirms it at once.
	e.ledger.Reset()
	e.stripe.Reset()
	e.ledger.Add("FULLCOVER99", 10000, "USD")
	res = e.book(w.client, w, next(), map[string]any{"giftCode": "FULLCOVER99"})
	e.expectOK(res, "full gift")
	if res.body["giftCreditCents"] != float64(4000) || res.body["checkoutUrl"] != nil {
		t.Fatalf("full gift body: %s", res.raw)
	}
	b = e.bookingRow(e.bookingID(res))
	if b.Status != "confirmed" || b.PaymentStatus != "paid" || b.GiftCreditCents != 4000 || b.PaymentProvider != "none" || b.VideoRoomURL == nil {
		t.Fatalf("fully gifted booking: %+v", b)
	}
	if len(e.ledger.Settled) != 1 || e.stripe.CheckoutCount() != 0 {
		t.Fatalf("settled %v, checkouts %d", e.ledger.Settled, e.stripe.CheckoutCount())
	}

	// A remainder under the 50 cent minimum is shaved back so the card is charged exactly 50.
	e.ledger.Reset()
	e.stripe.Reset()
	e.ledger.Add("ALMOSTALL22", 3980, "USD")
	res = e.book(w.client, w, next(), map[string]any{"giftCode": "ALMOSTALL22"})
	e.expectOK(res, "near full gift")
	co, _ = e.stripe.LastCheckout()
	if co.AmountCents != 50 || e.bookingRow(e.bookingID(res)).GiftCreditCents != 3950 {
		t.Fatalf("minimum charge: checkout %+v", co)
	}

	// The balance went elsewhere between quote and hold: the client pays in full.
	e.ledger.Reset()
	e.stripe.Reset()
	e.ledger.Add("RACEDAWAY77", 2000, "USD")
	e.ledger.RefuseHold = true
	res = e.book(w.client, w, next(), map[string]any{"giftCode": "RACEDAWAY77"})
	e.expectOK(res, "lost hold")
	co, _ = e.stripe.LastCheckout()
	if co.AmountCents != 4000 || e.bookingRow(e.bookingID(res)).GiftCreditCents != 0 {
		t.Fatalf("lost hold should charge in full: %+v", co)
	}

	// Rejections, one reason each. No booking is left behind.
	e.ledger.Reset()
	e.stripe.Reset()
	e.ledger.Add("VOIDEDCODE5", 2000, "USD").Void = true
	e.ledger.Add("SPENTCODE22", 0, "USD")
	e.ledger.Add("EUROCODE222", 2000, "EUR")
	mine := e.userRow(w.client.id).Email
	other := "someone.else@example.test"
	e.ledger.Add("FORSOMEONE2", 2000, "USD").RecipientEmail = &other
	e.ledger.Add("FORME2345222", 2000, "USD").RecipientEmail = &mine
	before := rows()
	for code, reason := range map[string]string{
		"NOSUCHCODE22": "not_found", "VOIDEDCODE5": "void", "SPENTCODE22": "spent",
		"EUROCODE222": "currency", "FORSOMEONE2": "recipient",
	} {
		res = e.book(w.client, w, next(), map[string]any{"giftCode": code})
		if res.code != http.StatusBadRequest || res.body["error"] != "gift_rejected" || res.body["reason"] != reason {
			t.Fatalf("%s: want gift_rejected/%s, got %d %s", code, reason, res.code, res.raw)
		}
	}
	if rows() != before || len(e.ledger.Holds) != 0 || e.stripe.CheckoutCount() != 0 {
		t.Fatal("a rejected gift left a booking, a hold, or a checkout")
	}
	e.expectOK(e.book(w.client, w, next(), map[string]any{"giftCode": "FORME2345222"}), "recipient matches")

	// A gift is never combined with a package.
	res = e.book(w.client, w, next(), map[string]any{"giftCode": "FORME2345222", "payWith": "package"})
	if res.code != http.StatusBadRequest || res.body["error"] != "gift_rejected" || res.body["reason"] != "unavailable" {
		t.Fatalf("gift with package: %d %s", res.code, res.raw)
	}

	// On the no-charge path the gift is not looked at, so a bad code is not an error.
	holds := len(e.ledger.Holds)
	res = e.book(w.client, w, e.slotAfter(slots, 100*time.Hour), map[string]any{"giftCode": "NOSUCHCODE22", "gateway": "manual"})
	e.expectOK(res, "manual ignores gifts")
	if len(e.ledger.Holds) != holds {
		t.Fatal("manual path touched the ledger")
	}
}

func testPackageBooking(t *testing.T, e *env) {
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	n := 3
	next := func() int64 { n += 2; return e.slotAfter(slots, time.Duration(n)*time.Hour) }

	// Four sessions at the package rate: 4000 less 10 percent, charged as one 14400 payment.
	res := e.book(w.client, w, next(), map[string]any{"payWith": "package", "autoRenew": true})
	e.expectOK(res, "package checkout")
	id := e.bookingID(res)
	b := e.bookingRow(id)
	if b.Status != "pending" || b.PackageID == nil || b.PriceCents != 3600 || b.PlatformFeeCents != 900 || b.TherapistPayoutCents != 2700 {
		t.Fatalf("package booking: %+v", b)
	}
	var pkg model.SessionPackage
	if err := e.db.Where("id = ?", *b.PackageID).Take(&pkg).Error; err != nil {
		t.Fatal(err)
	}
	if pkg.Status != "pending" || pkg.SessionsTotal != 4 || pkg.SessionPriceCents != 3600 || pkg.PriceCents != 14400 || !pkg.AutoRenew ||
		pkg.StripeCheckoutSessionID == nil || *pkg.StripeCheckoutSessionID != "fake_stripe_1" {
		t.Fatalf("package row: %+v", pkg)
	}
	if d := time.Until(pkg.ExpiresAt); d < 119*24*time.Hour || d > 121*24*time.Hour {
		t.Fatalf("package expires in %s", d)
	}
	co, _ := e.stripe.LastCheckout()
	if co.Kind != billing.KindPackage || co.AmountCents != 14400 || co.PackageID != pkg.ID.String() || !co.AutoRenew {
		t.Fatalf("package checkout: %+v", co)
	}
	// A pending package grants no credit: booking again is another charge, not a covered session.
	e.expectOK(e.book(w.client, w, next(), nil), "second booking")
	if e.stripe.CheckoutCount() != 2 {
		t.Fatal("a pending package must not pay for a session")
	}

	// PayPal records its reference on the booking. The package row has no PayPal column.
	e.setting("gateways.paypal.enabled", true)
	res = e.book(w.client, w, next(), map[string]any{"payWith": "package", "gateway": "paypal"})
	e.expectOK(res, "paypal package")
	b = e.bookingRow(e.bookingID(res))
	if b.PayPalOrderID == nil || b.PaymentProvider != "paypal" || b.PackageID == nil {
		t.Fatalf("paypal package booking: %+v", b)
	}
	if co, _ = e.paypal.LastCheckout(); co.Kind != billing.KindPackage || co.AmountCents != 14400 {
		t.Fatalf("paypal checkout: %+v", co)
	}

	// The sliding tier discounts first, then the package: 4000 -> 2400 -> 2160.
	sliding := e.intakeClient(map[string]any{"budgetTier": "sliding"})
	e.expectOK(e.do(http.MethodPost, "/api/v1/matches/selection", sliding.token, map[string]any{"therapistId": w.profile.ID.String()}), "select")
	res = e.book(sliding, w, next(), nil)
	e.expectOK(res, "sliding single")
	b = e.bookingRow(e.bookingID(res))
	if b.PriceCents != 2400 || b.PlatformFeeCents != 600 || b.TherapistPayoutCents != 1800 {
		t.Fatalf("sliding single: %+v", b)
	}
	if co, _ = e.stripe.LastCheckout(); co.AmountCents != 2400 {
		t.Fatalf("sliding checkout: %+v", co)
	}
	res = e.book(sliding, w, next(), map[string]any{"payWith": "package"})
	e.expectOK(res, "sliding package")
	b = e.bookingRow(e.bookingID(res))
	if co, _ = e.stripe.LastCheckout(); b.PriceCents != 2160 || co.AmountCents != 8640 {
		t.Fatalf("sliding package: %+v checkout %+v", b, co)
	}

	// With no charge (manual), the booking is confirmed and unpaid; the package waits for payment.
	manual := e.selectedClient(w.profile)
	res = e.book(manual, w, e.slotAfter(slots, 90*time.Hour), map[string]any{"payWith": "package", "autoRenew": true, "gateway": "manual"})
	e.expectOK(res, "manual package")
	b = e.bookingRow(e.bookingID(res))
	if b.Status != "confirmed" || b.PaymentStatus != "unpaid" || b.PackageID == nil || b.PaymentProvider != "manual" {
		t.Fatalf("manual package booking: %+v", b)
	}
	e.db.Where("id = ?", *b.PackageID).Take(&pkg)
	if pkg.Status != "pending" {
		t.Fatalf("an unpaid package must stay pending: %s", pkg.Status)
	}
	if !e.clientProfile(manual.id).AutoRenewOptIn {
		t.Fatal("the opt-in was not stored")
	}
	noConsent := e.selectedClient(w.profile)
	e.expectOK(e.book(noConsent, w, e.slotAfter(slots, 120*time.Hour), map[string]any{"payWith": "package", "gateway": "manual"}), "manual package, no consent")
	if e.clientProfile(noConsent.id).AutoRenewOptIn {
		t.Fatal("consent is never assumed")
	}

	// A checkout that fails also releases the held package.
	failing := e.selectedClient(w.profile)
	e.stripe.CheckoutErr = errors.New("down")
	e.expectError(e.book(failing, w, next(), map[string]any{"payWith": "package"}), http.StatusBadGateway, "payment_failed", "failing package")
	var held model.SessionPackage
	if err := e.db.Where("client_id = ?", e.clientProfileID(failing)).Take(&held).Error; err != nil || held.Status != "cancelled" {
		t.Fatalf("held package after failure: %+v (%v)", held, err)
	}
}

func testIntro(t *testing.T, e *env) {
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	ms := e.slotAfter(slots, 5*time.Hour)
	intro := func(at int64, over map[string]any) response {
		return e.do(http.MethodPost, "/api/v1/bookings/intro", w.client.token,
			merge(map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": at}, over))
	}

	res := intro(ms, map[string]any{"format": "audio"})
	e.expectOK(res, "intro")
	id := e.bookingID(res)
	if len(res.body) != 2 {
		t.Fatalf("intro body: %s", res.raw)
	}
	b := e.bookingRow(id)
	if b.DurationMin != 15 || b.PriceCents != 0 || b.PlatformFeeCents != 0 || b.TherapistPayoutCents != 0 || !b.IsIntroSession ||
		b.Status != "confirmed" || b.PaymentStatus != "covered" || b.PaymentProvider != "none" || b.Format != "audio" ||
		b.SubscriptionID != nil || b.PackageID != nil || b.VideoRoomURL == nil || b.StartsAt.UnixMilli() != ms {
		t.Fatalf("intro row: %+v", b)
	}
	if e.stripe.CheckoutCount()+e.paypal.CheckoutCount()+e.dev.CheckoutCount() != 0 || e.rooms.Count() != 1 {
		t.Fatal("an intro needs a room and no gateway")
	}
	if e.rooms.Calls[0].DurationMin != 15 || e.rooms.Calls[0].Format != "audio" {
		t.Fatalf("room request: %+v", e.rooms.Calls[0])
	}

	// One live intro per client, whichever slot is asked for.
	e.expectError(intro(e.slotAfter(slots, 30*time.Hour), nil), http.StatusConflict, "intro_used", "second intro")
	if e.bookingCount(e.clientProfileID(w.client)) != 1 {
		t.Fatal("the second intro left a row")
	}
	// Another client has their own.
	e.expectOK(e.do(http.MethodPost, "/api/v1/bookings/intro", e.selectedClient(w.profile).token,
		map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": e.slotAfter(slots, 31*time.Hour)}), "another client's intro")

	// A completed intro still counts as used.
	e.db.Model(&model.Booking{}).Where("id = ?", id).Update("status", "completed")
	e.expectError(intro(e.slotAfter(slots, 30*time.Hour), nil), http.StatusConflict, "intro_used", "after completion")

	// A cancelled intro does not consume the offer.
	e.db.Model(&model.Booking{}).Where("id = ?", id).Update("status", "confirmed")
	e.expectOK(e.cancel(w.client.token, id), "cancel the intro")
	if got := e.bookingRow(id).Status; got != "cancelled_by_client" {
		t.Fatalf("status %s", got)
	}
	e.expectOK(intro(e.slotAfter(slots, 32*time.Hour), nil), "intro after cancelling")

	// Intro errors keep their order: selection, then used, then slot.
	e.expectError(intro(ms+1, nil), http.StatusConflict, "intro_used", "used wins over a bad slot")
	fresh := e.selectedClient(w.profile)
	e.expectError(e.do(http.MethodPost, "/api/v1/bookings/intro", fresh.token,
		map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": ms + 1}), http.StatusConflict, "slot_taken", "bad slot")
	e.expectError(e.do(http.MethodPost, "/api/v1/bookings/intro", fresh.token,
		map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": e.slotAfter(slots, 40*time.Hour), "format": "phone"}), http.StatusBadRequest, "invalid", "format")
}

func testCancel(t *testing.T, e *env) {
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	paid := func(c person, ms int64, over map[string]any) string {
		e.t.Helper()
		id := e.bookingID(e.book(c, w, ms, nil))
		e.markPaid(id, over)
		return id
	}
	// Slots are fixed up front so a call that lands on an hour boundary cannot pick another.
	var soonAt, farAt [5]int64
	for i := range soonAt {
		soonAt[i] = e.slotAfter(slots, time.Duration(3+i*2)*time.Hour)
		farAt[i] = e.slotAfter(slots, time.Duration(72+i*2)*time.Hour)
	}
	soon := func(i int) int64 { return soonAt[i] }
	far := func(i int) int64 { return farAt[i] }

	// Late client cancel: inside the 24 hour window. Status and flag are set, the payment
	// stays, and neither the gateway nor the ledger is asked for anything.
	lateID := paid(w.client, soon(0), nil)
	e.expectOK(e.cancel(w.client.token, lateID), "late cancel")
	b := e.bookingRow(lateID)
	if b.Status != "cancelled_by_client" || !b.LateCancelled || b.PaymentStatus != "paid" {
		t.Fatalf("late cancel: %+v", b)
	}
	if e.stripe.RefundCount() != 0 || e.ledger.ReleaseCount() != 0 {
		t.Fatalf("late cancel asked for a refund (%d) or a gift release (%d)", e.stripe.RefundCount(), e.ledger.ReleaseCount())
	}
	// The slot is free again either way.
	open := false
	for _, s := range e.slots(w.client, w.profile.ID) {
		open = open || s == soon(0)
	}
	if !open {
		t.Fatal("a cancelled booking must free its slot")
	}

	// Early client cancel: refunded through the gateway, gift released.
	earlyID := paid(w.client, far(0), map[string]any{"gift_credit_cents": 1000})
	e.expectOK(e.cancel(w.client.token, earlyID), "early cancel")
	b = e.bookingRow(earlyID)
	if b.Status != "cancelled_by_client" || b.LateCancelled || b.PaymentStatus != "refunded" {
		t.Fatalf("early cancel: %+v", b)
	}
	if e.stripe.RefundCount() != 1 || e.stripe.Refunds[0].PaymentRef != "pi_test_"+earlyID[:8] || e.stripe.Refunds[0].BookingID != earlyID || e.stripe.Refunds[0].TransferRef != "" {
		t.Fatalf("refund request: %+v", e.stripe.Refunds)
	}
	if e.ledger.ReleaseCount() != 1 || e.ledger.Released[0].String() != earlyID {
		t.Fatalf("gift release: %v", e.ledger.Released)
	}

	// A therapist cancel is never late, even inside the window, and always refunds.
	otherClient := e.selectedClient(w.profile)
	byTherapist := paid(otherClient, soon(1), nil)
	e.expectOK(e.cancel(w.th.token, byTherapist), "therapist cancel")
	b = e.bookingRow(byTherapist)
	if b.Status != "cancelled_by_therapist" || b.LateCancelled || b.PaymentStatus != "refunded" || e.stripe.RefundCount() != 2 {
		t.Fatalf("therapist cancel: %+v refunds %d", b, e.stripe.RefundCount())
	}
	if e.ledger.ReleaseCount() != 2 {
		t.Fatalf("a therapist cancel releases gift credit: %d", e.ledger.ReleaseCount())
	}

	// A PayPal charge is refunded through the PayPal fake, by capture id.
	e.setting("gateways.paypal.enabled", true)
	pp := e.bookingID(e.book(w.client, w, far(1), map[string]any{"gateway": "paypal"}))
	e.markPaid(pp, map[string]any{"stripe_payment_intent_id": nil, "paypal_capture_id": "CAP-123"})
	e.expectOK(e.cancel(w.client.token, pp), "paypal cancel")
	if e.paypal.RefundCount() != 1 || e.paypal.Refunds[0].PaymentRef != "CAP-123" || e.stripe.RefundCount() != 2 {
		t.Fatalf("paypal refund: paypal %v stripe %d", e.paypal.Refunds, e.stripe.RefundCount())
	}

	// An unpaid booking has no charge to refund: only the gift release is requested.
	unpaid := e.bookingID(e.book(w.client, w, far(2), map[string]any{"gateway": "manual"}))
	releases := e.ledger.ReleaseCount()
	refunds := e.stripe.RefundCount() + e.paypal.RefundCount()
	e.expectOK(e.cancel(w.client.token, unpaid), "unpaid cancel")
	if got := e.bookingRow(unpaid); got.PaymentStatus != "unpaid" || got.Status != "cancelled_by_client" {
		t.Fatalf("unpaid cancel: %+v", got)
	}
	if e.stripe.RefundCount()+e.paypal.RefundCount() != refunds || e.ledger.ReleaseCount() != releases+1 {
		t.Fatal("an unpaid cancel refunded, or skipped the gift release")
	}

	// A prepaid session paid out by transfer has the transfer reversed.
	covered := e.insertBooking(w, e.clientProfileID(w.client), bookingSpec{
		status: "confirmed", payment: "covered", starts: time.Now().Add(90 * time.Hour), payout: 2430, price: 3240,
	})
	e.db.Model(&model.Booking{}).Where("id = ?", covered.ID).Update("stripe_transfer_id", "tr_test")
	e.expectOK(e.cancel(w.client.token, covered.ID.String()), "covered cancel")
	last := e.stripe.Refunds[len(e.stripe.Refunds)-1]
	if last.TransferRef != "tr_test" || last.PaymentRef != "" {
		t.Fatalf("transfer reversal: %+v", last)
	}
	if got := e.bookingRow(covered.ID.String()); got.PaymentStatus != "covered" || got.Status != "cancelled_by_client" {
		t.Fatalf("covered cancel: %+v", got)
	}

	// The therapist's window decides late. At zero hours nothing is late.
	e.expectOK(e.do(http.MethodPut, "/api/v1/therapist/cancellation-policy", w.th.token, map[string]any{"windowHours": 0}), "window 0")
	zero := paid(w.client, soon(3), nil)
	refunds = e.stripe.RefundCount()
	e.expectOK(e.cancel(w.client.token, zero), "cancel with a zero window")
	if b = e.bookingRow(zero); b.LateCancelled || b.PaymentStatus != "refunded" || e.stripe.RefundCount() != refunds+1 {
		t.Fatalf("zero window: %+v", b)
	}
	e.expectOK(e.do(http.MethodPut, "/api/v1/therapist/cancellation-policy", w.th.token, map[string]any{"windowHours": 168}), "window 168")
	wide := paid(w.client, far(3), nil) // 72 hours out is inside a one week window
	e.expectOK(e.cancel(w.client.token, wide), "cancel inside a one week window")
	if b = e.bookingRow(wide); !b.LateCancelled || b.PaymentStatus != "paid" {
		t.Fatalf("week window: %+v", b)
	}

	// Who may cancel. Missing or malformed ids, others' bookings, admins, and the past.
	target := paid(w.client, far(4), nil)
	refunds = e.stripe.RefundCount()
	stranger := e.selectedClient(w.profile)
	otherTherapist, _ := e.seedTherapist(therapistSpec{timezone: "UTC"})
	for name, token := range map[string]string{
		"another client": stranger.token, "another therapist": otherTherapist.token, "an admin": e.admin().token,
	} {
		// Someone else's booking answers exactly like one that does not exist, so
		// the response never says whether the id is a real booking.
		e.expectError(e.cancel(token, target), http.StatusNotFound, "not_found", name)
		e.expectError(e.cancel(token, uuid.NewString()), http.StatusNotFound, "not_found", name+", unknown booking")
	}
	// ...including a booking that already started: the time is not told to a stranger.
	foreignStarted := e.insertBooking(w, e.clientProfileID(w.client), bookingSpec{status: "confirmed", payment: "paid", starts: time.Now().Add(-10 * time.Minute)})
	e.expectError(e.cancel(stranger.token, foreignStarted.ID.String()), http.StatusNotFound, "not_found", "another client, started booking")
	e.expectError(e.do(http.MethodPost, "/api/v1/bookings/"+target+"/cancel", "", nil), http.StatusUnauthorized, "unauthorized", "anonymous")
	e.expectError(e.cancel(w.client.token, uuid.NewString()), http.StatusNotFound, "not_found", "unknown booking")
	e.expectError(e.cancel(w.client.token, "nope"), http.StatusBadRequest, "invalid", "malformed id")
	if got := e.bookingRow(target); got.Status != "confirmed" || e.stripe.RefundCount() != refunds {
		t.Fatalf("a refused cancel changed the booking or refunded: %+v", got)
	}
	started := e.insertBooking(w, e.clientProfileID(w.client), bookingSpec{status: "confirmed", payment: "paid", starts: time.Now().Add(-10 * time.Minute)})
	e.expectError(e.cancel(w.client.token, started.ID.String()), http.StatusConflict, "too_late", "already started")
	completed := e.insertBooking(w, e.clientProfileID(w.client), bookingSpec{status: "completed", payment: "paid", starts: time.Now().Add(5 * time.Hour)})
	e.expectError(e.cancel(w.client.token, completed.ID.String()), http.StatusBadRequest, "invalid", "completed")

	// Cancelling again is a no-op: no second refund, no second release.
	releases = e.ledger.ReleaseCount()
	refunds = e.stripe.RefundCount()
	e.expectOK(e.cancel(w.client.token, earlyID), "cancel twice")
	if e.stripe.RefundCount() != refunds || e.ledger.ReleaseCount() != releases {
		t.Fatal("a repeat cancel refunded or released again")
	}
}

func testCancelRefundFailure(t *testing.T, e *env) {
	w := e.newWorld()
	ms := e.slotAfter(e.slots(w.client, w.profile.ID), 72*time.Hour)
	id := e.bookingID(e.book(w.client, w, ms, nil))
	e.markPaid(id, nil)

	e.stripe.RefundErr = errors.New("provider refused")
	e.expectError(e.cancel(w.client.token, id), http.StatusBadGateway, "refund_failed", "refund refused")
	b := e.bookingRow(id)
	if b.Status != "confirmed" || b.PaymentStatus != "paid" || b.LateCancelled {
		t.Fatalf("a failed refund must leave the booking alone: %+v", b)
	}
	if e.ledger.ReleaseCount() != 0 {
		t.Fatal("gift credit was released although the refund failed")
	}
	e.expectError(e.cancel(w.th.token, id), http.StatusBadGateway, "refund_failed", "therapist, refund refused")

	e.stripe.RefundErr = nil
	e.expectOK(e.cancel(w.client.token, id), "retry")
	if b = e.bookingRow(id); b.Status != "cancelled_by_client" || b.PaymentStatus != "refunded" {
		t.Fatalf("after retry: %+v", b)
	}

	// A late cancel never calls the gateway, so a broken gateway cannot block it.
	e.stripe.RefundErr = errors.New("provider refused")
	soon := e.bookingID(e.book(w.client, w, e.slotAfter(e.slots(w.client, w.profile.ID), 3*time.Hour), nil))
	e.markPaid(soon, nil)
	e.expectOK(e.cancel(w.client.token, soon), "late cancel with a broken gateway")
	if !e.bookingRow(soon).LateCancelled {
		t.Fatal("expected a late cancel")
	}
}

func testCancelCredit(t *testing.T, e *env) {
	w := e.newWorld()
	cp := e.clientProfileID(w.client)
	slots := e.slots(w.client, w.profile.ID)
	pkg := e.addPackage(cp, w.profile.ID, 1, 3000, "active", time.Now().Add(100*24*time.Hour))

	// An early cancel frees the credit, so the package pays again.
	first := e.bookingID(e.book(w.client, w, e.slotAfter(slots, 72*time.Hour), nil))
	e.expectOK(e.cancel(w.client.token, first), "early cancel")
	second := e.bookingRow(e.bookingID(e.book(w.client, w, e.slotAfter(slots, 74*time.Hour), nil)))
	if second.PackageID == nil || *second.PackageID != pkg.ID || second.PaymentStatus != "covered" {
		t.Fatalf("the freed credit should pay: %+v", second)
	}
	// A late cancel keeps it spent: the therapist is still paid, and the next booking is charged.
	e.db.Model(&model.Booking{}).Where("id = ?", second.ID).Update("starts_at", time.Now().Add(4*time.Hour))
	e.expectOK(e.cancel(w.client.token, second.ID.String()), "late cancel")
	if !e.bookingRow(second.ID.String()).LateCancelled {
		t.Fatal("expected a late cancel")
	}
	res := e.book(w.client, w, e.slotAfter(slots, 76*time.Hour), nil)
	e.expectOK(res, "no credit left")
	if res.body["checkoutUrl"] == nil || e.stripe.CheckoutCount() != 1 {
		t.Fatalf("a late-cancelled credit must stay spent: %s", res.raw)
	}
	// A late cancel by the therapist is not a late cancel: it frees the credit.
	third := e.selectedClient(w.profile)
	tpkg := e.addPackage(e.clientProfileID(third), w.profile.ID, 1, 3000, "active", time.Now().Add(100*24*time.Hour))
	tb := e.bookingRow(e.bookingID(e.book(third, w, e.slotAfter(slots, 78*time.Hour), nil)))
	e.expectOK(e.cancel(w.th.token, tb.ID.String()), "therapist cancel")
	again := e.bookingRow(e.bookingID(e.book(third, w, e.slotAfter(slots, 80*time.Hour), nil)))
	if again.PackageID == nil || *again.PackageID != tpkg.ID {
		t.Fatalf("a therapist cancel frees the credit: %+v", again)
	}
}

func testReschedule(t *testing.T, e *env) {
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	ms1, ms2 := e.slotAfter(slots, 72*time.Hour), e.slotAfter(slots, 96*time.Hour)
	res := e.book(w.client, w, ms1, map[string]any{"gateway": "manual", "format": "audio"})
	e.expectOK(res, "book")
	id := e.bookingID(res)
	old := e.bookingRow(id)
	now := time.Now().UTC()
	e.db.Model(&model.Booking{}).Where("id = ?", id).Updates(map[string]any{"reminder_24h_sent_at": now, "reminder_1h_sent_at": now})
	roomsBefore := e.rooms.Count()

	move := func(token, bookingID string, at int64) response {
		return e.do(http.MethodPost, "/api/v1/bookings/"+bookingID+"/reschedule", token, map[string]any{"startsAtMs": at})
	}
	e.expectOK(move(w.client.token, id, ms2), "reschedule")
	b := e.bookingRow(id)
	if b.StartsAt.UnixMilli() != ms2 || b.Status != "confirmed" || b.PaymentStatus != old.PaymentStatus || b.PaymentProvider != old.PaymentProvider || b.PriceCents != old.PriceCents {
		t.Fatalf("rescheduled row: %+v", b)
	}
	if b.Reminder24hSentAt != nil || b.Reminder1hSentAt != nil {
		t.Fatal("reminder timestamps must be cleared")
	}
	if e.rooms.Count() != roomsBefore+1 {
		t.Fatalf("a reschedule asks for one new room: %d -> %d", roomsBefore, e.rooms.Count())
	}
	call := e.rooms.Calls[len(e.rooms.Calls)-1]
	if call.StartsAt.UnixMilli() != ms2 || call.DurationMin != 50 || call.Format != "audio" {
		t.Fatalf("room request: %+v", call)
	}
	if b.VideoRoomURL == nil || old.VideoRoomURL == nil || *b.VideoRoomURL == *old.VideoRoomURL {
		t.Fatalf("a new room replaces the old one: %v -> %v", old.VideoRoomURL, b.VideoRoomURL)
	}
	// The old slot is open again and the new one is taken.
	var sawOld, sawNew bool
	for _, s := range e.slots(w.client, w.profile.ID) {
		sawOld = sawOld || s == ms1
		sawNew = sawNew || s == ms2
	}
	if !sawOld || sawNew {
		t.Fatalf("slots after the move: old open %v, new open %v", sawOld, sawNew)
	}

	// Refusals leave the booking and the room count alone.
	e.expectError(move(w.client.token, id, ms2+1), http.StatusConflict, "slot_taken", "not a slot")
	other := e.selectedClient(w.profile)
	e.expectOK(e.book(other, w, ms1, map[string]any{"gateway": "manual"}), "another client takes the old slot")
	roomsBefore = e.rooms.Count()
	e.expectError(move(w.client.token, id, ms1), http.StatusConflict, "slot_taken", "slot held by someone else")
	e.expectError(move(other.token, id, ms2), http.StatusUnauthorized, "unauthorized", "someone else's booking")
	e.expectError(move(w.client.token, uuid.NewString(), ms2), http.StatusUnauthorized, "unauthorized", "unknown booking")
	e.expectError(move(w.client.token, "nope", ms2), http.StatusBadRequest, "invalid", "malformed id")
	e.expectError(move(w.client.token, id, 0), http.StatusBadRequest, "invalid", "zero time")
	e.expectError(move(w.th.token, id, ms2), http.StatusUnauthorized, "unauthorized", "therapist token")
	if e.rooms.Count() != roomsBefore || e.bookingRow(id).StartsAt.UnixMilli() != ms2 {
		t.Fatal("a refused reschedule changed something")
	}

	// Only a confirmed booking in the future can move.
	pending := e.bookingID(e.book(w.client, w, e.slotAfter(slots, 120*time.Hour), nil))
	e.expectError(move(w.client.token, pending, e.slotAfter(slots, 130*time.Hour)), http.StatusConflict, "too_late", "pending booking")
	e.db.Model(&model.Booking{}).Where("id = ?", id).Update("starts_at", time.Now().Add(-time.Hour))
	e.expectError(move(w.client.token, id, e.slotAfter(slots, 130*time.Hour)), http.StatusConflict, "too_late", "already started")
	e.db.Model(&model.Booking{}).Where("id = ?", id).Updates(map[string]any{"starts_at": time.Now().Add(100 * time.Hour), "status": "cancelled_by_client"})
	e.expectError(move(w.client.token, id, e.slotAfter(slots, 130*time.Hour)), http.StatusConflict, "too_late", "cancelled booking")

	// A room provider that fails does not fail the reschedule; the URL is cleared.
	again := e.bookingID(e.book(w.client, w, e.slotAfter(slots, 140*time.Hour), map[string]any{"gateway": "manual"}))
	e.rooms.Err = errors.New("daily down")
	target := e.slotAfter(slots, 150*time.Hour)
	e.expectOK(move(w.client.token, again, target), "reschedule without video")
	if got := e.bookingRow(again); got.VideoRoomURL != nil || got.StartsAt.UnixMilli() != target {
		t.Fatalf("without video: %+v", got)
	}
}

func testBookingReads(t *testing.T, e *env) {
	w := e.newWorld()
	cp := e.clientProfileID(w.client)
	now := time.Now().UTC()
	spec := func(status string, starts time.Time) bookingSpec {
		return bookingSpec{status: status, payment: "paid", starts: starts}
	}

	// Upcoming: pending and confirmed, from an hour ago, soonest first.
	late := e.insertBooking(w, cp, spec("confirmed", now.Add(48*time.Hour)))
	soon := e.insertBooking(w, cp, spec("pending", now.Add(3*time.Hour)))
	running := e.insertBooking(w, cp, spec("confirmed", now.Add(-30*time.Minute)))
	e.insertBooking(w, cp, spec("confirmed", now.Add(-2*time.Hour)))
	e.insertBooking(w, cp, spec("cancelled_by_client", now.Add(5*time.Hour)))
	e.insertBooking(w, cp, spec("completed", now.Add(6*time.Hour)))
	res := e.do(http.MethodGet, "/api/v1/bookings?scope=upcoming", w.client.token, nil)
	e.expectOK(res, "upcoming")
	list := res.body["bookings"].([]any)
	if len(list) != 3 {
		t.Fatalf("upcoming: %s", res.raw)
	}
	for i, want := range []uuid.UUID{running.ID, soon.ID, late.ID} {
		if list[i].(map[string]any)["id"] != want.String() {
			t.Fatalf("upcoming order at %d: %s", i, res.raw)
		}
	}
	item := list[1].(map[string]any)
	for _, key := range []string{"id", "startsAt", "startsAtMs", "durationMin", "status", "priceCents", "currency", "paymentStatus", "isIntroSession", "counterpartName", "counterpartNameFa"} {
		if _, ok := item[key]; !ok {
			t.Errorf("upcoming item lacks %q", key)
		}
	}
	if item["counterpartName"] != w.th.name || item["startsAtMs"] != float64(soon.StartsAt.UnixMilli()) ||
		item["startsAt"] != soon.StartsAt.UTC().Format(time.RFC3339) {
		t.Fatalf("upcoming item: %v", item)
	}

	// History: confirmed or completed, already started, newest first, at most 20.
	for i := 0; i < 22; i++ {
		e.insertBooking(w, cp, spec("completed", now.Add(-time.Duration(3+i)*24*time.Hour)))
	}
	res = e.do(http.MethodGet, "/api/v1/bookings?scope=history", w.client.token, nil)
	e.expectOK(res, "history")
	hist := res.body["bookings"].([]any)
	if len(hist) != 20 {
		t.Fatalf("history length %d", len(hist))
	}
	if hist[0].(map[string]any)["id"] != running.ID.String() {
		t.Fatalf("history starts with the most recent: %v", hist[0])
	}
	if len(hist[0].(map[string]any)) != 4 || hist[0].(map[string]any)["therapistName"] != w.th.name {
		t.Fatalf("history item: %v", hist[0])
	}
	last := int64(1 << 62)
	for _, h := range hist {
		ms := int64(h.(map[string]any)["startsAtMs"].(float64))
		if ms > last {
			t.Fatal("history is not newest first")
		}
		last = ms
	}

	e.expectError(e.do(http.MethodGet, "/api/v1/bookings", w.client.token, nil), http.StatusBadRequest, "invalid", "no scope")
	e.expectError(e.do(http.MethodGet, "/api/v1/bookings?scope=all", w.client.token, nil), http.StatusBadRequest, "invalid", "unknown scope")
	e.expectError(e.do(http.MethodGet, "/api/v1/bookings?scope=upcoming", e.client().token, nil), http.StatusNotFound, "no_profile", "no profile")
	empty := e.intakeClient(nil)
	res = e.do(http.MethodGet, "/api/v1/bookings?scope=upcoming", empty.token, nil)
	if l, ok := res.body["bookings"].([]any); !ok || len(l) != 0 {
		t.Fatalf("an empty list is []: %s", res.raw)
	}

	// One booking is readable by its two participants and nobody else.
	one := e.insertBooking(w, cp, bookingSpec{status: "confirmed", payment: "paid", starts: now.Add(24 * time.Hour), price: 4000, payout: 3000, provider: "stripe"})
	e.db.Model(&model.Booking{}).Where("id = ?", one.ID).Updates(map[string]any{
		"stripe_payment_intent_id": "pi_secret_value", "stripe_checkout_session_id": "cs_secret_value", "stripe_transfer_id": "tr_secret_value",
	})
	path := "/api/v1/bookings/" + one.ID.String()
	for name, token := range map[string]string{"client": w.client.token, "therapist": w.th.token} {
		res = e.do(http.MethodGet, path, token, nil)
		e.expectOK(res, "participant "+name)
		got := res.body["booking"].(map[string]any)
		want := []string{"id", "clientId", "therapistId", "startsAt", "startsAtMs", "durationMin", "format", "status", "priceCents", "currency",
			"isIntroSession", "videoRoomUrl", "paymentStatus", "giftCreditCents", "platformFeeCents", "therapistPayoutCents", "lateCancelled", "packageId", "subscriptionId"}
		if len(got) != len(want) {
			t.Fatalf("%s sees %d fields: %s", name, len(got), res.raw)
		}
		for _, k := range want {
			if _, ok := got[k]; !ok {
				t.Errorf("booking lacks %q", k)
			}
		}
		if strings.Contains(res.raw, "secret_value") {
			t.Fatal("a provider charge id leaked into the booking body")
		}
	}
	otherTh, _ := e.seedTherapist(therapistSpec{timezone: "UTC"})
	for name, token := range map[string]string{"another client": e.selectedClient(w.profile).token, "another therapist": otherTh.token, "an admin": e.admin().token} {
		e.expectError(e.do(http.MethodGet, path, token, nil), http.StatusNotFound, "not_found", name)
	}
	e.expectError(e.do(http.MethodGet, "/api/v1/bookings/"+uuid.NewString(), w.client.token, nil), http.StatusNotFound, "not_found", "unknown")
	e.expectError(e.do(http.MethodGet, "/api/v1/bookings/nope", w.client.token, nil), http.StatusNotFound, "not_found", "malformed")

	// The therapist's own list: same window, with the client's name.
	res = e.do(http.MethodGet, "/api/v1/therapist/bookings", w.th.token, nil)
	e.expectOK(res, "therapist list")
	tl := res.body["bookings"].([]any)
	if len(tl) != 4 || tl[0].(map[string]any)["id"] != running.ID.String() || tl[0].(map[string]any)["counterpartName"] != w.client.name {
		t.Fatalf("therapist list: %s", res.raw)
	}
	for _, key := range []string{"id", "startsAt", "startsAtMs", "durationMin", "status", "priceCents", "currency", "isIntroSession", "counterpartName"} {
		if _, ok := tl[0].(map[string]any)[key]; !ok {
			t.Errorf("therapist item lacks %q", key)
		}
	}
	e.expectError(e.do(http.MethodGet, "/api/v1/therapist/bookings", e.therapist().token, nil), http.StatusNotFound, "no_profile", "therapist without a profile")
}

type bookingSpec struct {
	status, payment, provider string
	starts                    time.Time
	price, payout             int32
	duration                  int32
	currency                  string
	intro                     bool
}

// insertBooking writes a booking row directly. Tests use it for states that the
// payment phase will produce, and for times in the past.
func (e *env) insertBooking(w world, clientProfile uuid.UUID, s bookingSpec) model.Booking {
	e.t.Helper()
	if s.duration == 0 {
		s.duration = 50
	}
	if s.currency == "" {
		s.currency = "USD"
	}
	if s.provider == "" {
		s.provider = "none"
	}
	now := time.Now().UTC()
	b := model.Booking{
		ID: uuid.New(), ClientID: clientProfile, TherapistID: w.profile.ID, StartsAt: s.starts.UTC(), DurationMin: s.duration,
		Format: "video", Status: s.status, PriceCents: s.price, Currency: s.currency, IsIntroSession: s.intro,
		PaymentStatus: s.payment, PaymentProvider: s.provider, PlatformFeeCents: s.price - s.payout, TherapistPayoutCents: s.payout,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := e.db.Create(&b).Error; err != nil {
		e.t.Fatal(err)
	}
	return b
}

func testEarnings(t *testing.T, e *env) {
	w := e.newWorld()
	cp := e.clientProfileID(w.client)
	now := time.Now().UTC()
	get := func() map[string]any {
		res := e.do(http.MethodGet, "/api/v1/therapist/earnings", w.th.token, nil)
		e.expectOK(res, "earnings")
		return res.body
	}

	empty := get()
	if empty["deliveredCents"] != float64(0) || empty["upcomingCents"] != float64(0) || empty["currency"] != "USD" {
		t.Fatalf("no rows: %v", empty)
	}

	add := func(status, payment string, starts time.Time, price, payout int32) {
		e.insertBooking(w, cp, bookingSpec{status: status, payment: payment, starts: starts, price: price, payout: payout, currency: "EUR"})
	}
	add("completed", "paid", now.Add(-72*time.Hour), 4000, 3000)    // delivered
	add("confirmed", "covered", now.Add(-time.Hour), 3240, 2430)    // started, so delivered
	add("completed", "paid", now.Add(24*time.Hour), 4000, 3001)     // completed counts as delivered even dated ahead
	add("confirmed", "paid", now.Add(48*time.Hour), 4000, 3000)     // upcoming
	add("confirmed", "covered", now.Add(72*time.Hour), 2160, 1620)  // upcoming
	add("pending", "paid", now.Add(48*time.Hour), 4000, 3000)       // not confirmed
	add("confirmed", "unpaid", now.Add(48*time.Hour), 4000, 3000)   // not paid
	add("confirmed", "refunded", now.Add(48*time.Hour), 4000, 3000) // refunded
	add("cancelled_by_client", "paid", now.Add(48*time.Hour), 4000, 3000)
	add("cancelled_by_therapist", "paid", now.Add(-48*time.Hour), 4000, 3000)
	// The stored payout is summed. It is never recomputed from the price.
	add("confirmed", "paid", now.Add(96*time.Hour), 9999, 7)

	got := get()
	if got["deliveredCents"] != float64(3000+2430+3001) || got["upcomingCents"] != float64(3000+1620+7) || got["currency"] != "EUR" {
		t.Fatalf("earnings: %v", got)
	}
	// Another therapist's rows are not counted.
	other, _ := e.seedTherapist(therapistSpec{timezone: "UTC"})
	res := e.do(http.MethodGet, "/api/v1/therapist/earnings", other.token, nil)
	if res.body["deliveredCents"] != float64(0) || res.body["currency"] != "USD" {
		t.Fatalf("another therapist: %s", res.raw)
	}
	e.expectError(e.do(http.MethodGet, "/api/v1/therapist/earnings", e.therapist().token, nil), http.StatusNotFound, "no_profile", "no profile")
}
