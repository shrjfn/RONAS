// Translated from src/features/payments/gift-ledger.test.ts.
// Quote decisions that do not need SQL are tested here.
// The debit, settle, and refund statements are skipped for phase 7.
package payments_test

import (
	"testing"
	"time"

	"github.com/ronas/api/internal/domain/payments"
)

func quoteNow(t *testing.T) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, "2026-07-01T12:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func quoteInput(now time.Time) payments.QuoteInput {
	return payments.QuoteInput{
		Code:       "ABCD2345JKMN",
		PriceCents: 9000,
		Currency:   "USD",
		Email:      "client@example.com",
		Now:        now,
	}
}

func activeGift(over payments.GiftRow) *payments.GiftRow {
	row := &payments.GiftRow{
		ID: "gc_1",
		GiftCodeState: payments.GiftCodeState{
			Status:         "active",
			RemainingCents: 6000,
			Currency:       "USD",
		},
	}
	if over.ID != "" {
		row.ID = over.ID
	}
	if over.Status != "" {
		row.Status = over.Status
	}
	if over.RemainingCents != 0 {
		row.RemainingCents = over.RemainingCents
	}
	if over.Currency != "" {
		row.Currency = over.Currency
	}
	row.ExpiresAt = over.ExpiresAt
	row.RecipientEmail = over.RecipientEmail
	return row
}

func TestQuoteGiftCodeLookup(t *testing.T) {
	now := quoteNow(t)
	in := quoteInput(now)

	t.Run("rejects input that normalizes to nothing without touching the database", func(t *testing.T) {
		for _, raw := range []string{"", "   ", "----", "!!؟؟"} {
			got, err := payments.QuoteGift(payments.QuoteInput{
				Code: raw, PriceCents: in.PriceCents, Currency: in.Currency, Email: in.Email, Now: now,
			}, activeGift(payments.GiftRow{}))
			if err != nil {
				t.Fatal(err)
			}
			if got.OK || got.Reason != "not_found" || got.NeedsLookup {
				t.Fatalf("%q %+v", raw, got)
			}
		}
	})

	t.Run("returns not_found for an unknown code", func(t *testing.T) {
		got, err := payments.QuoteGift(in, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.OK || got.Reason != "not_found" || !got.NeedsLookup {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("looks the code up in canonical form (case, separators, Persian digits)", func(t *testing.T) {
		// gift-ledger.test.ts also asserts the SQL parameter. That assertion is phase 7.
		// The canonical string itself is pure.
		typed := payments.QuoteInput{
			Code: "abcd-\u06f2\u06f3\u06f4\u06f5-jkmn", PriceCents: in.PriceCents,
			Currency: in.Currency, Email: in.Email, Now: now,
		}
		row := activeGift(payments.GiftRow{})
		row.RemainingCents = 20_000
		got, err := payments.QuoteGift(typed, row)
		if err != nil || !got.OK || got.Normalized != "ABCD2345JKMN" {
			t.Fatalf("%+v %v", got, err)
		}
	})

	t.Run("passes rejection reasons through untouched", func(t *testing.T) {
		past := time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)
		other := "someone.else@example.com"
		cases := []struct {
			row    payments.GiftRow
			reason string
		}{
			{payments.GiftRow{GiftCodeState: payments.GiftCodeState{Status: "void"}}, "void"},
			{payments.GiftRow{GiftCodeState: payments.GiftCodeState{ExpiresAt: &past}}, "expired"},
			{payments.GiftRow{GiftCodeState: payments.GiftCodeState{ExpiresAt: &now}}, "expired"},
			{payments.GiftRow{GiftCodeState: payments.GiftCodeState{Status: "active", RemainingCents: 0}}, "spent"},
			{payments.GiftRow{GiftCodeState: payments.GiftCodeState{Currency: "EUR"}}, "currency"},
			{payments.GiftRow{GiftCodeState: payments.GiftCodeState{RecipientEmail: &other}}, "recipient"},
		}
		for _, c := range cases {
			row := activeGift(payments.GiftRow{})
			if c.row.Status != "" {
				row.Status = c.row.Status
			}
			if c.row.Currency != "" {
				row.Currency = c.row.Currency
			}
			if c.row.ExpiresAt != nil {
				row.ExpiresAt = c.row.ExpiresAt
			}
			if c.row.RecipientEmail != nil {
				row.RecipientEmail = c.row.RecipientEmail
			}
			if c.reason == "spent" {
				row.RemainingCents = 0
			}
			got, err := payments.QuoteGift(in, row)
			if err != nil {
				t.Fatal(err)
			}
			if got.OK || got.Reason != c.reason {
				t.Fatalf("want %s got %+v", c.reason, got)
			}
		}
	})

	t.Run("accepts a code that expires just after now", func(t *testing.T) {
		later := now.Add(time.Millisecond)
		row := activeGift(payments.GiftRow{})
		row.ExpiresAt = &later
		row.RemainingCents = 20_000
		got, err := payments.QuoteGift(in, row)
		if err != nil || !got.OK {
			t.Fatalf("%+v %v", got, err)
		}
	})

	t.Run("matches the named recipient case- and whitespace-insensitively", func(t *testing.T) {
		email := "Client@Example.com "
		row := activeGift(payments.GiftRow{})
		row.RecipientEmail = &email
		row.RemainingCents = 20_000
		typed := in
		typed.Email = " client@example.COM"
		got, err := payments.QuoteGift(typed, row)
		if err != nil || !got.OK {
			t.Fatalf("%+v %v", got, err)
		}
	})
}

func TestQuoteGiftCodeSettlement(t *testing.T) {
	now := quoteNow(t)
	in := quoteInput(now)

	t.Run("covers the whole price when the balance allows, charging nothing", func(t *testing.T) {
		row := activeGift(payments.GiftRow{})
		row.RemainingCents = 20_000
		got, err := payments.QuoteGift(in, row)
		if err != nil || !got.OK || got.Quote.GiftCodeID != "gc_1" || got.Quote.CreditCents != 9000 || got.Quote.ChargeCents != 0 || got.Quote.Currency != "USD" {
			t.Fatalf("%+v %v", got, err)
		}
	})

	t.Run("splits price between balance and card when the balance is short", func(t *testing.T) {
		row := activeGift(payments.GiftRow{})
		row.RemainingCents = 6000
		got, err := payments.QuoteGift(in, row)
		if err != nil || !got.OK || got.Quote.CreditCents != 6000 || got.Quote.ChargeCents != 3000 || got.Quote.Currency != "USD" {
			t.Fatalf("%+v %v", got, err)
		}
	})

	t.Run("shaves the credit so the card charge never falls under the 50 cent minimum", func(t *testing.T) {
		row := activeGift(payments.GiftRow{})
		row.RemainingCents = 8980
		got, err := payments.QuoteGift(in, row)
		if err != nil || !got.OK || got.Quote.CreditCents != 8950 || got.Quote.ChargeCents != 50 {
			t.Fatalf("%+v %v", got, err)
		}
	})

	t.Run("rejects a balance too small to leave a chargeable remainder", func(t *testing.T) {
		row := activeGift(payments.GiftRow{})
		row.RemainingCents = 20
		typed := in
		typed.PriceCents = 50
		got, err := payments.QuoteGift(typed, row)
		if err != nil || got.OK || got.Reason != "too_small" {
			t.Fatalf("%+v %v", got, err)
		}
	})

	t.Run("returns the code's stored currency on the quote", func(t *testing.T) {
		row := activeGift(payments.GiftRow{})
		row.Currency = "eur"
		row.RemainingCents = 20_000
		typed := in
		typed.Currency = "EUR"
		got, err := payments.QuoteGift(typed, row)
		if err != nil || !got.OK || got.Quote.Currency != "eur" {
			t.Fatalf("%+v %v", got, err)
		}
	})

	t.Run("holds the ledger invariants across price and balance combinations", func(t *testing.T) {
		for _, price := range []int64{1, 49, 50, 51, 99, 100, 5000, 9999} {
			for _, balance := range []int64{1, 25, 49, 50, 51, 4999, 5000, 12345} {
				row := activeGift(payments.GiftRow{})
				row.RemainingCents = balance
				typed := in
				typed.PriceCents = price
				got, err := payments.QuoteGift(typed, row)
				if err != nil {
					t.Fatal(err)
				}
				if got.OK {
					if got.Quote.CreditCents <= 0 || got.Quote.ChargeCents < 0 || got.Quote.CreditCents > balance || got.Quote.CreditCents+got.Quote.ChargeCents != price {
						t.Fatalf("%+v", got)
					}
					if !(got.Quote.ChargeCents == 0 || got.Quote.ChargeCents >= 50) {
						t.Fatalf("remainder %+v", got.Quote)
					}
				} else if got.Reason != "too_small" {
					t.Fatalf("reason %s", got.Reason)
				}
			}
		}
	})

	t.Run("rejects non-integer and negative prices", func(t *testing.T) {
		if _, err := payments.ParseNonNegativeCents(100.5); err == nil {
			t.Fatal("100.5")
		}
		typed := in
		typed.PriceCents = -1
		if _, err := payments.QuoteGift(typed, activeGift(payments.GiftRow{})); err == nil {
			t.Fatal("negative price")
		}
	})
}

func TestHoldGiftCreditAmount(t *testing.T) {
	// gift-ledger.test.ts: zero or negative amounts do not touch the database.
	if payments.HoldGiftCredit(0) || payments.HoldGiftCredit(-100) {
		t.Fatal("non-positive amount was accepted")
	}
	if !payments.HoldGiftCredit(2500) {
		t.Fatal("positive amount")
	}
}

// The ledger's SQL cases (canonical lookup, guarded hold debit, restore when the
// insert fails, settle, refund, each row back to its own code) run against
// Postgres in internal/integration/phase7_gift_test.go.
