// Translated from src/features/payments/fees.test.ts
package payments_test

import (
	"testing"

	"github.com/ronas/api/internal/domain/payments"
)

func TestComputePayoutSplit(t *testing.T) {
	t.Run("takes 25% platform fee by default", func(t *testing.T) {
		if payments.PlatformFeeBps != 2500 {
			t.Fatal(payments.PlatformFeeBps)
		}
		got, err := payments.ComputePayoutSplit(5000, payments.PlatformFeeBps)
		if err != nil {
			t.Fatal(err)
		}
		if got.PlatformFeeCents != 1250 || got.TherapistPayoutCents != 3750 {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("always sums exactly to the price, remainder to the therapist", func(t *testing.T) {
		for _, price := range []int64{1, 3, 99, 101, 4999, 5001, 123457} {
			for _, bps := range []int{2500, 2750, 3000, 3333} {
				got, err := payments.ComputePayoutSplit(price, bps)
				if err != nil {
					t.Fatal(err)
				}
				if got.PlatformFeeCents+got.TherapistPayoutCents != price {
					t.Fatalf("price %d bps %d %+v", price, bps, got)
				}
				if float64(got.PlatformFeeCents) > float64(price)*float64(bps)/10_000 {
					t.Fatalf("fee above the exact quotient: %d", got.PlatformFeeCents)
				}
			}
		}
	})

	t.Run("rounds the fee down (never overcharges the therapist's share)", func(t *testing.T) {
		got, err := payments.ComputePayoutSplit(3999, payments.PlatformFeeBps)
		if err != nil {
			t.Fatal(err)
		}
		if got.PlatformFeeCents != 999 || got.TherapistPayoutCents != 3000 {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("handles edge fees", func(t *testing.T) {
		zero, err := payments.ComputePayoutSplit(5000, 0)
		if err != nil || zero.PlatformFeeCents != 0 || zero.TherapistPayoutCents != 5000 {
			t.Fatalf("%+v %v", zero, err)
		}
		all, err := payments.ComputePayoutSplit(5000, 10_000)
		if err != nil || all.PlatformFeeCents != 5000 || all.TherapistPayoutCents != 0 {
			t.Fatalf("%+v %v", all, err)
		}
		empty, err := payments.ComputePayoutSplit(0, payments.PlatformFeeBps)
		if err != nil || empty.PlatformFeeCents != 0 || empty.TherapistPayoutCents != 0 {
			t.Fatalf("%+v %v", empty, err)
		}
	})

	t.Run("rejects invalid input", func(t *testing.T) {
		// 12.5 is not an integer minor unit. fees.test.ts expects a throw.
		if _, err := payments.ParseNonNegativeCents(12.5); err == nil {
			t.Fatal("accepted 12.5")
		}
		if _, err := payments.ComputePayoutSplit(-1, payments.PlatformFeeBps); err == nil {
			t.Fatal("accepted negative price")
		}
		if _, err := payments.ComputePayoutSplit(5000, 10_001); err == nil {
			t.Fatal("accepted fee above 10000")
		}
	})
}
