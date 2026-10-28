// Translated from src/features/payments/gift-codes.test.ts
package payments_test

import (
	"regexp"
	"testing"
	"time"

	"github.com/ronas/api/internal/domain/payments"
)

func giftNow(t *testing.T) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, "2026-03-01T12:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func giftState(over payments.GiftCodeState) payments.GiftCodeState {
	base := payments.GiftCodeState{
		Status:         "active",
		RemainingCents: 5000,
		Currency:       "USD",
	}
	if over.Status != "" {
		base.Status = over.Status
	}
	if over.RemainingCents != 0 || over.Status == "spent-zero" {
		base.RemainingCents = over.RemainingCents
	}
	if over.Currency != "" {
		base.Currency = over.Currency
	}
	base.ExpiresAt = over.ExpiresAt
	base.RecipientEmail = over.RecipientEmail
	return base
}

func TestNormalizeGiftCode(t *testing.T) {
	t.Run("upper-cases and drops separators", func(t *testing.T) {
		if payments.NormalizeGiftCode("abcd-efgh jkmn") != "ABCDEFGHJKMN" {
			t.Fatal(payments.NormalizeGiftCode("abcd-efgh jkmn"))
		}
	})

	t.Run("folds Persian and Arabic-Indic digits to ASCII", func(t *testing.T) {
		persian := "ABCD-\u06f2\u06f3\u06f4\u06f5-EFGH"
		arabic := "ABCD-\u0662\u0663\u0664\u0665-EFGH"
		if payments.NormalizeGiftCode(persian) != "ABCD2345EFGH" {
			t.Fatal("persian")
		}
		if payments.NormalizeGiftCode(arabic) != "ABCD2345EFGH" {
			t.Fatal("arabic")
		}
	})

	t.Run("drops anything that isn't alphanumeric", func(t *testing.T) {
		if payments.NormalizeGiftCode("  ab*cd\n_ef  ") != "ABCDEF" {
			t.Fatal("mixed")
		}
		if payments.NormalizeGiftCode("—") != "" {
			t.Fatal("dash")
		}
	})
}

func TestFormatGiftCode(t *testing.T) {
	t.Run("groups a full code in fours", func(t *testing.T) {
		if payments.FormatGiftCode("abcdefghjkmn") != "ABCD-EFGH-JKMN" {
			t.Fatal(payments.FormatGiftCode("abcdefghjkmn"))
		}
	})

	t.Run("is idempotent over its own output", func(t *testing.T) {
		once := payments.FormatGiftCode("ABCDEFGHJKMN")
		if payments.FormatGiftCode(once) != once {
			t.Fatal(once)
		}
	})

	t.Run("leaves a trailing partial group alone", func(t *testing.T) {
		if payments.FormatGiftCode("ABCDEF") != "ABCD-EF" {
			t.Fatal(payments.FormatGiftCode("ABCDEF"))
		}
	})
}

func TestGenerateGiftCode(t *testing.T) {
	alphabet := regexp.MustCompile(`^[ABCDEFGHJKMNPQRSTVWXYZ23456789]+$`)

	t.Run("returns codes of the expected length from the safe alphabet", func(t *testing.T) {
		if payments.GiftCodeLength != 12 || payments.GiftAlphabet != "ABCDEFGHJKMNPQRSTVWXYZ23456789" {
			t.Fatal("alphabet")
		}
		for i := 0; i < 200; i++ {
			generated, err := payments.GenerateGiftCode(0)
			if err != nil {
				t.Fatal(err)
			}
			if len(generated) != payments.GiftCodeLength || !alphabet.MatchString(generated) {
				t.Fatal(generated)
			}
			if payments.NormalizeGiftCode(generated) != generated {
				t.Fatal("not canonical")
			}
		}
	})

	t.Run("does not repeat itself", func(t *testing.T) {
		seen := map[string]struct{}{}
		for i := 0; i < 500; i++ {
			generated, err := payments.GenerateGiftCode(0)
			if err != nil {
				t.Fatal(err)
			}
			seen[generated] = struct{}{}
		}
		if len(seen) != 500 {
			t.Fatalf("unique %d", len(seen))
		}
	})
}

func TestCheckGiftCode(t *testing.T) {
	now := giftNow(t)
	ctx := payments.GiftCodeContext{Currency: "USD", Email: "client@example.com", Now: now}

	t.Run("accepts a live code", func(t *testing.T) {
		if payments.CheckGiftCode(giftState(payments.GiftCodeState{}), ctx) != "" {
			t.Fatal("live")
		}
	})

	t.Run("rejects voided, spent and expired codes", func(t *testing.T) {
		if payments.CheckGiftCode(giftState(payments.GiftCodeState{Status: "void"}), ctx) != "void" {
			t.Fatal("void")
		}
		spent := payments.GiftCodeState{Status: "active", RemainingCents: 0, Currency: "USD"}
		if payments.CheckGiftCode(spent, ctx) != "spent" {
			t.Fatal("spent")
		}
		exp := time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)
		if payments.CheckGiftCode(giftState(payments.GiftCodeState{ExpiresAt: &exp}), ctx) != "expired" {
			t.Fatal("expired")
		}
	})

	t.Run("treats the expiry instant itself as expired, and a later one as live", func(t *testing.T) {
		exact := now
		if payments.CheckGiftCode(giftState(payments.GiftCodeState{ExpiresAt: &exact}), ctx) != "expired" {
			t.Fatal("exact")
		}
		later := now.Add(time.Millisecond)
		if payments.CheckGiftCode(giftState(payments.GiftCodeState{ExpiresAt: &later}), ctx) != "" {
			t.Fatal("later")
		}
	})

	t.Run("rejects a code issued in another currency", func(t *testing.T) {
		if payments.CheckGiftCode(giftState(payments.GiftCodeState{Currency: "EUR"}), ctx) != "currency" {
			t.Fatal("eur")
		}
		if payments.CheckGiftCode(giftState(payments.GiftCodeState{Currency: "usd"}), ctx) != "" {
			t.Fatal("case")
		}
	})

	t.Run("honours a named recipient, case- and space-insensitively", func(t *testing.T) {
		other := "someone@else.com"
		if payments.CheckGiftCode(giftState(payments.GiftCodeState{RecipientEmail: &other}), ctx) != "recipient" {
			t.Fatal("other")
		}
		same := " Client@Example.com "
		if payments.CheckGiftCode(giftState(payments.GiftCodeState{RecipientEmail: &same}), ctx) != "" {
			t.Fatal("same")
		}
	})

	t.Run("checks the code's own state before the redeemer's", func(t *testing.T) {
		other := "someone@else.com"
		if payments.CheckGiftCode(giftState(payments.GiftCodeState{Status: "void", RecipientEmail: &other}), ctx) != "void" {
			t.Fatal("void first")
		}
	})
}

func TestSettleGiftCredit(t *testing.T) {
	if payments.MinChargeCents != 50 {
		t.Fatal(payments.MinChargeCents)
	}

	t.Run("covers a session outright when the balance allows", func(t *testing.T) {
		full, err := payments.SettleGiftCredit(5000, 5000)
		if err != nil || full.CreditCents != 5000 || full.ChargeCents != 0 {
			t.Fatal(full, err)
		}
		more, err := payments.SettleGiftCredit(5000, 9000)
		if err != nil || more.CreditCents != 5000 || more.ChargeCents != 0 {
			t.Fatal(more, err)
		}
	})

	t.Run("covers part of a session and charges the rest", func(t *testing.T) {
		got, err := payments.SettleGiftCredit(5000, 2000)
		if err != nil || got.CreditCents != 2000 || got.ChargeCents != 3000 {
			t.Fatal(got, err)
		}
	})

	t.Run("shaves the credit so the remainder clears the processor minimum", func(t *testing.T) {
		shaved, err := payments.SettleGiftCredit(5000, 4980)
		if err != nil || shaved.CreditCents != 4950 || shaved.ChargeCents != 50 {
			t.Fatal(shaved, err)
		}
		exact, err := payments.SettleGiftCredit(5000, 4950)
		if err != nil || exact.CreditCents != 4950 || exact.ChargeCents != 50 {
			t.Fatal(exact, err)
		}
	})

	t.Run("never overdraws the balance while shaving", func(t *testing.T) {
		partial, err := payments.SettleGiftCredit(40, 20)
		if err != nil || partial.CreditCents != 0 || partial.ChargeCents != 40 {
			t.Fatal(partial, err)
		}
		full, err := payments.SettleGiftCredit(40, 40)
		if err != nil || full.CreditCents != 40 || full.ChargeCents != 0 {
			t.Fatal(full, err)
		}
	})

	t.Run("yields nothing from an empty balance", func(t *testing.T) {
		got, err := payments.SettleGiftCredit(5000, 0)
		if err != nil || got.CreditCents != 0 || got.ChargeCents != 5000 {
			t.Fatal(got, err)
		}
	})

	t.Run("keeps the split exact, integral and non-negative", func(t *testing.T) {
		for _, price := range []int64{0, 1, 49, 50, 99, 3000, 5000, 12_900} {
			for _, balance := range []int64{0, 1, 49, 50, 51, 2999, 5000, 20_000} {
				got, err := payments.SettleGiftCredit(price, balance)
				if err != nil {
					t.Fatal(err)
				}
				if got.CreditCents+got.ChargeCents != price || got.CreditCents < 0 || got.CreditCents > balance || got.ChargeCents < 0 {
					t.Fatalf("price %d balance %d %+v", price, balance, got)
				}
				if price == 0 || price >= payments.MinChargeCents {
					if !(got.ChargeCents == 0 || got.ChargeCents >= payments.MinChargeCents) {
						t.Fatalf("unchargeable remainder %+v", got)
					}
				}
			}
		}
	})

	t.Run("rejects invalid input", func(t *testing.T) {
		if _, err := payments.ParseNonNegativeCents(12.5); err == nil {
			t.Fatal("12.5")
		}
		if _, err := payments.SettleGiftCredit(-1, 5000); err == nil {
			t.Fatal("negative price")
		}
		if _, err := payments.SettleGiftCredit(5000, -1); err == nil {
			t.Fatal("negative balance")
		}
		if _, err := payments.ParseNonNegativeCents(10.5); err == nil {
			t.Fatal("10.5")
		}
	})
}
