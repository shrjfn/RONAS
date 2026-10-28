package integration

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	domain "github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
)

// giftBooking is a pending booking row the ledger can point at. Each gets its own hour.
type giftFixture struct {
	e      *env
	w      world
	client uuid.UUID
	n      int
}

func newGiftFixture(e *env) *giftFixture {
	w := e.newWorld()
	return &giftFixture{e: e, w: w, client: e.clientProfileID(w.client)}
}

func (f *giftFixture) booking() uuid.UUID {
	f.n++
	b := f.e.insertBooking(f.w, f.client, bookingSpec{
		status: "pending", payment: "unpaid", starts: time.Now().UTC().Add(time.Duration(48+f.n) * time.Hour),
		price: 9000, payout: 6750,
	})
	return b.ID
}

func (f *giftFixture) hold(l *billing.DBLedger, code uuid.UUID, booking uuid.UUID, cents int64) bool {
	f.e.t.Helper()
	ok, err := l.Hold(f.e.t.Context(), billing.GiftHold{GiftCodeID: code.String(), ClientID: f.client, BookingID: booking, AmountCents: cents})
	if err != nil {
		f.e.t.Fatal(err)
	}
	return ok
}

func (e *env) redemptions(bookingID uuid.UUID) []model.GiftRedemption {
	e.t.Helper()
	var rows []model.GiftRedemption
	if err := e.db.Where("booking_id = ?", bookingID).Find(&rows).Error; err != nil {
		e.t.Fatal(err)
	}
	return rows
}

// testGiftLedger is gift-ledger.test.ts against Postgres: the same lookups,
// rejections, settlement math, and hold/settle/refund transitions, with the real
// guarded updates instead of a recording fake.
func testGiftLedger(t *testing.T, e *env) {
	f := newGiftFixture(e)
	ctx := t.Context()
	quote := func(l *billing.DBLedger, code string, price int64) billing.GiftQuoteResult {
		t.Helper()
		res, err := l.Quote(ctx, billing.GiftQuoteRequest{Code: code, PriceCents: price, Currency: "USD", Email: "client@example.test"})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	pinned := billing.NewDBLedger(e.db, func() time.Time { return now })
	insert := func(code string, remaining int32, mutate func(*model.GiftCode)) uuid.UUID {
		t.Helper()
		id := e.giftCode(code, 20000)
		row := map[string]any{"remaining_cents": remaining}
		if mutate != nil {
			var g model.GiftCode
			mutate(&g)
			if g.Status != "" {
				row["status"] = g.Status
			}
			if g.Currency != "" {
				row["currency"] = g.Currency
			}
			row["expires_at"] = g.ExpiresAt
			row["recipient_email"] = g.RecipientEmail
		}
		if err := e.db.Model(&model.GiftCode{}).Where("id = ?", id).Updates(row).Error; err != nil {
			t.Fatal(err)
		}
		return id
	}
	str := func(s string) *string { return &s }

	t.Run("input that normalizes to nothing is not found", func(t *testing.T) {
		for _, raw := range []string{"", "   ", "----", "!!؟؟"} {
			if r := quote(pinned, raw, 9000); r.OK || r.Reason != "not_found" {
				t.Fatalf("%q: %+v", raw, r)
			}
		}
		if r := quote(pinned, "ZZZZ2222ZZZZ", 9000); r.OK || r.Reason != "not_found" {
			t.Fatalf("unknown code: %+v", r)
		}
	})

	t.Run("lookup is in canonical form", func(t *testing.T) {
		id := insert("ABCD2345JKMN", 6000, nil)
		// Lower case, dashes, and Persian digits, as retyped from a card.
		r := quote(pinned, "abcd-۲۳۴۵-jkmn", 9000)
		if !r.OK || r.Quote.GiftCodeID != id.String() {
			t.Fatalf("%+v", r)
		}
	})

	t.Run("rejection reasons", func(t *testing.T) {
		cases := []struct {
			reason string
			code   string
			remain int32
			mutate func(*model.GiftCode)
		}{
			{"void", "VOIDCODE0001", 6000, func(g *model.GiftCode) { g.Status = "void" }},
			{"expired", "EXPIREDCODE1", 6000, func(g *model.GiftCode) { x := now.Add(-24 * time.Hour); g.ExpiresAt = &x }},
			// A code expiring exactly now is already expired.
			{"expired", "EXPIRESNOW01", 6000, func(g *model.GiftCode) { x := now; g.ExpiresAt = &x }},
			{"spent", "SPENTCODE001", 0, nil},
			{"currency", "EURCODE00001", 6000, func(g *model.GiftCode) { g.Currency = "EUR" }},
			{"recipient", "OTHERPERSON1", 6000, func(g *model.GiftCode) { g.RecipientEmail = str("someone.else@example.test") }},
		}
		for _, tc := range cases {
			insert(tc.code, tc.remain, tc.mutate)
			if r := quote(pinned, tc.code, 9000); r.OK || r.Reason != tc.reason {
				t.Fatalf("%s: %+v", tc.reason, r)
			}
		}
		// The other side of each boundary is accepted.
		insert("EXPIRESSOON01", 6000, func(g *model.GiftCode) { x := now.Add(time.Millisecond); g.ExpiresAt = &x })
		if r := quote(pinned, "EXPIRESSOON01", 9000); !r.OK {
			t.Fatalf("a code that expires just after now: %+v", r)
		}
		insert("NAMEDPERSON1", 6000, func(g *model.GiftCode) { g.RecipientEmail = str("Client@Example.test ") })
		if r := quote(pinned, "NAMEDPERSON1", 9000); !r.OK {
			t.Fatalf("recipient match is case and whitespace insensitive: %+v", r)
		}
	})

	t.Run("settlement math", func(t *testing.T) {
		cases := []struct {
			name           string
			remaining      int32
			price          int64
			credit, charge int64
			reason         string
		}{
			{"covers the whole price", 20000, 9000, 9000, 0, ""},
			{"splits between balance and card", 6000, 9000, 6000, 3000, ""},
			{"shaves the credit to leave the 50 cent minimum", 8980, 9000, 8950, 50, ""},
			{"balance too small to leave a chargeable remainder", 20, 50, 0, 0, "too_small"},
		}
		for i, tc := range cases {
			code := fmt.Sprintf("MATHCODE%04d", i)
			insert(code, tc.remaining, nil)
			r := quote(pinned, code, tc.price)
			if tc.reason != "" {
				if r.OK || r.Reason != tc.reason {
					t.Fatalf("%s: %+v", tc.name, r)
				}
				continue
			}
			if !r.OK || r.Quote.CreditCents != tc.credit || r.Quote.ChargeCents != tc.charge || r.Quote.Currency != "USD" {
				t.Fatalf("%s: %+v", tc.name, r)
			}
		}
		// Invariants across price and balance combinations.
		for _, price := range []int64{1, 49, 50, 51, 99, 100, 5000, 9999} {
			for _, balance := range []int32{1, 25, 49, 50, 51, 4999, 5000, 12345} {
				code := fmt.Sprintf("GRID%d%d", price, balance)
				insert(code, balance, nil)
				r := quote(pinned, code, price)
				if !r.OK {
					if r.Reason != "too_small" {
						t.Fatalf("price %d balance %d: %+v", price, balance, r)
					}
					continue
				}
				q := r.Quote
				if q.CreditCents <= 0 || q.ChargeCents < 0 || q.CreditCents > int64(balance) || q.CreditCents+q.ChargeCents != price ||
					(q.ChargeCents != 0 && q.ChargeCents < domain.MinChargeCents) {
					t.Fatalf("price %d balance %d: %+v", price, balance, q)
				}
			}
		}
		if _, err := pinned.Quote(ctx, billing.GiftQuoteRequest{Code: "MATHCODE0000", PriceCents: -1, Currency: "USD"}); err == nil {
			t.Fatal("a negative price must be refused")
		}
	})

	t.Run("hold debits with a guard and records the hold", func(t *testing.T) {
		id := insert("HOLDCODE0001", 6000, nil)
		b := f.booking()
		if f.hold(e.giftLedger, id, b, 0) || f.hold(e.giftLedger, id, b, -5) {
			t.Fatal("a zero or negative hold must be refused")
		}
		if len(e.redemptions(b)) != 0 || e.giftRow(id).RemainingCents != 6000 {
			t.Fatal("a refused amount touched the database")
		}
		if !f.hold(e.giftLedger, id, b, 2500) {
			t.Fatal("hold refused")
		}
		rows := e.redemptions(b)
		if e.giftRow(id).RemainingCents != 3500 || len(rows) != 1 || rows[0].Status != "held" || rows[0].AmountCents != 2500 || rows[0].GiftCodeID != id || rows[0].ClientID != f.client {
			t.Fatalf("after hold: %+v balance %d", rows, e.giftRow(id).RemainingCents)
		}

		// More than the balance: the guarded debit matches nothing and no ledger row appears.
		b2 := f.booking()
		if f.hold(e.giftLedger, id, b2, 3501) {
			t.Fatal("the balance was overdrawn")
		}
		if len(e.redemptions(b2)) != 0 || e.giftRow(id).RemainingCents != 3500 {
			t.Fatal("a failed hold changed state")
		}

		// A second hold for the same booking rolls its debit back.
		if f.hold(e.giftLedger, id, b, 1000) {
			t.Fatal("a booking can carry one gift")
		}
		if e.giftRow(id).RemainingCents != 3500 || len(e.redemptions(b)) != 1 {
			t.Fatalf("a duplicate hold must restore the debit: balance %d", e.giftRow(id).RemainingCents)
		}

		// A void code cannot be drawn on.
		voided := insert("VOIDHOLD0001", 6000, func(g *model.GiftCode) { g.Status = "void" })
		if f.hold(e.giftLedger, voided, f.booking(), 100) {
			t.Fatal("a void code was drawn on")
		}
		if f.hold(e.giftLedger, uuid.New(), f.booking(), 100) {
			t.Fatal("an unknown code was drawn on")
		}
		if ok, err := e.giftLedger.Hold(ctx, billing.GiftHold{GiftCodeID: "not-a-uuid", ClientID: f.client, BookingID: f.booking(), AmountCents: 1}); ok || err != nil {
			t.Fatalf("a malformed code id: %v %v", ok, err)
		}
	})

	t.Run("settle consumes only a held redemption", func(t *testing.T) {
		id := insert("SETTLECODE01", 6000, nil)
		b := f.booking()
		f.hold(e.giftLedger, id, b, 1000)
		for i := 0; i < 2; i++ {
			if err := e.giftLedger.Settle(ctx, b); err != nil {
				t.Fatal(err)
			}
		}
		if r := e.redemptions(b); len(r) != 1 || r[0].Status != "consumed" || e.giftRow(id).RemainingCents != 5000 {
			t.Fatalf("settled: %+v", r)
		}
		if err := e.giftLedger.Settle(ctx, f.booking()); err != nil {
			t.Fatal(err)
		}
		// A released redemption is not brought back by a late settle.
		if err := e.giftLedger.Release(ctx, b); err != nil {
			t.Fatal(err)
		}
		if err := e.giftLedger.Settle(ctx, b); err != nil {
			t.Fatal(err)
		}
		if r := e.redemptions(b); r[0].Status != "released" {
			t.Fatalf("a released hold was consumed again: %+v", r)
		}
	})

	t.Run("refund returns the amount once", func(t *testing.T) {
		id := insert("REFUNDCODE01", 6000, nil)
		b := f.booking()
		f.hold(e.giftLedger, id, b, 4000)
		if e.giftRow(id).RemainingCents != 2000 {
			t.Fatal("hold")
		}
		for i := 0; i < 3; i++ {
			if err := e.giftLedger.Release(ctx, b); err != nil {
				t.Fatal(err)
			}
		}
		if e.giftRow(id).RemainingCents != 6000 || e.redemptions(b)[0].Status != "released" {
			t.Fatalf("refunded three times: balance %d", e.giftRow(id).RemainingCents)
		}
		// A consumed redemption is also returned: a cancelled-in-time session is not paid for.
		b2 := f.booking()
		f.hold(e.giftLedger, id, b2, 1000)
		if err := e.giftLedger.Settle(ctx, b2); err != nil {
			t.Fatal(err)
		}
		if err := e.giftLedger.Release(ctx, b2); err != nil {
			t.Fatal(err)
		}
		if e.giftRow(id).RemainingCents != 6000 {
			t.Fatalf("consumed credit was not returned: %d", e.giftRow(id).RemainingCents)
		}
		// Nothing to restore for a booking with no hold.
		if err := e.giftLedger.Release(ctx, f.booking()); err != nil {
			t.Fatal(err)
		}
		if e.giftRow(id).RemainingCents != 6000 {
			t.Fatal("a refund with no hold changed a balance")
		}
	})

	t.Run("each released row returns to its own code", func(t *testing.T) {
		a := insert("OWNCODEAAAA1", 5000, nil)
		b := insert("OWNCODEBBBB1", 5000, nil)
		ba, bb := f.booking(), f.booking()
		f.hold(e.giftLedger, a, ba, 1200)
		f.hold(e.giftLedger, b, bb, 3400)
		if err := e.giftLedger.Release(ctx, ba); err != nil {
			t.Fatal(err)
		}
		if e.giftRow(a).RemainingCents != 5000 || e.giftRow(b).RemainingCents != 1600 {
			t.Fatalf("a %d b %d", e.giftRow(a).RemainingCents, e.giftRow(b).RemainingCents)
		}
		if err := e.giftLedger.Release(ctx, bb); err != nil {
			t.Fatal(err)
		}
		if e.giftRow(b).RemainingCents != 5000 {
			t.Fatalf("b %d", e.giftRow(b).RemainingCents)
		}
	})
}

// testGiftLedgerConcurrent draws on one balance from many requests at once. The
// guarded update must let through exactly what the balance covers.
func testGiftLedgerConcurrent(t *testing.T, e *env) {
	f := newGiftFixture(e)
	id := e.giftCode("RACECODE0001", 5000)
	const attempts = 12
	bookings := make([]uuid.UUID, attempts)
	for i := range bookings {
		bookings[i] = f.booking()
	}
	var wg sync.WaitGroup
	results := make([]bool, attempts)
	errs := make([]error, attempts)
	for i := range bookings {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = e.giftLedger.Hold(t.Context(), billing.GiftHold{
				GiftCodeID: id.String(), ClientID: f.client, BookingID: bookings[i], AmountCents: 1000,
			})
		}()
	}
	wg.Wait()
	won := 0
	for i, ok := range results {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if ok {
			won++
		}
	}
	if won != 5 {
		t.Fatalf("%d holds won against a balance that covers 5", won)
	}
	if got := e.giftRow(id).RemainingCents; got != 0 {
		t.Fatalf("balance %d, want 0", got)
	}
	var held int64
	e.db.Model(&model.GiftRedemption{}).Where("gift_code_id = ? AND status = 'held'", id).Count(&held)
	if held != 5 {
		t.Fatalf("%d held rows", held)
	}

	// Releasing every booking in parallel, twice, returns the balance exactly once.
	for round := 0; round < 2; round++ {
		for i := range bookings {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := e.giftLedger.Release(t.Context(), bookings[i]); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
	}
	if got := e.giftRow(id).RemainingCents; got != 5000 {
		t.Fatalf("balance after concurrent refunds %d, want 5000", got)
	}
}
