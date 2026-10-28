// Translated from src/features/payments/pricing.test.ts
// and the package-pricing cases in src/features/payments/packages.test.ts.
package payments_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
)

func TestApplySlidingScale(t *testing.T) {
	t.Run("leaves standard-tier prices untouched", func(t *testing.T) {
		got, err := payments.ApplySlidingScale(5000, payments.TierStandard)
		if err != nil || got != 5000 {
			t.Fatal(got, err)
		}
	})

	t.Run("applies the tier discounts", func(t *testing.T) {
		reduced, err := payments.ApplySlidingScale(5000, payments.TierReduced)
		if err != nil || reduced != 4000 {
			t.Fatal(reduced, err)
		}
		sliding, err := payments.ApplySlidingScale(5000, payments.TierSliding)
		if err != nil || sliding != 3000 {
			t.Fatal(sliding, err)
		}
	})

	t.Run("rounds the discount up (price rounded in the client's favor)", func(t *testing.T) {
		reduced, err := payments.ApplySlidingScale(3999, payments.TierReduced)
		if err != nil || reduced != 3199 {
			t.Fatal(reduced, err)
		}
		sliding, err := payments.ApplySlidingScale(101, payments.TierSliding)
		if err != nil || sliding != 60 {
			t.Fatal(sliding, err)
		}
	})

	t.Run("returns integer, non-negative prices for all tiers", func(t *testing.T) {
		for _, price := range []int64{0, 1, 99, 4001, 6500, 12_900} {
			for tier := range payments.TierDiscountBps {
				p, err := payments.ApplySlidingScale(price, tier)
				if err != nil {
					t.Fatal(err)
				}
				if p < 0 || p > price {
					t.Fatalf("price %d tier %s -> %d", price, tier, p)
				}
			}
		}
	})

	t.Run("rejects invalid input", func(t *testing.T) {
		if _, err := payments.ParseNonNegativeCents(12.5); err == nil {
			t.Fatal("accepted 12.5")
		}
		if _, err := payments.ApplySlidingScale(-1, payments.TierReduced); err == nil {
			t.Fatal("accepted negative")
		}
	})
}

func TestSubscriptionPriceForTier(t *testing.T) {
	t.Run("matches the PRD launch price at standard tier", func(t *testing.T) {
		got, err := payments.SubscriptionPriceForTier(payments.TierStandard)
		if err != nil || got != payments.CarePlan.PriceCents || payments.CarePlan.PriceCents != 12_900 {
			t.Fatal(got, err)
		}
		if payments.CarePlan.ID != "care_monthly" || payments.CarePlan.Currency != "USD" || payments.CarePlan.SessionsPerPeriod != 4 {
			t.Fatalf("%+v", payments.CarePlan)
		}
	})

	t.Run("discounts the plan for reduced and sliding tiers", func(t *testing.T) {
		reduced, err := payments.SubscriptionPriceForTier(payments.TierReduced)
		if err != nil || reduced != 10_320 {
			t.Fatal(reduced, err)
		}
		sliding, err := payments.SubscriptionPriceForTier(payments.TierSliding)
		if err != nil || sliding != 7_740 {
			t.Fatal(sliding, err)
		}
	})
}

func TestListSessionPriceCents(t *testing.T) {
	// pricing.test.ts: therapistProfiles.sessionPriceCents.default matches the constant.
	if payments.ListSessionPriceCents != 5000 {
		t.Fatal(payments.ListSessionPriceCents)
	}
	field, ok := reflect.TypeOf(model.TherapistProfile{}).FieldByName("SessionPriceCents")
	if !ok {
		t.Fatal("model.TherapistProfile.SessionPriceCents is missing")
	}
	needle := fmt.Sprintf("default:%d", payments.ListSessionPriceCents)
	if !strings.Contains(field.Tag.Get("gorm"), needle) {
		t.Fatal("column default does not match ListSessionPriceCents")
	}
}

func TestPackagePricing(t *testing.T) {
	// packages.test.ts "package pricing"
	if payments.PackageSessions != 4 || payments.SessionsForAutoSubscription != 4 {
		t.Fatal("package size")
	}
	if payments.PackageDiscountBps != 1000 || payments.PackageValidityDays != 120 {
		t.Fatal("package discount or validity")
	}

	t.Run("discounts each session below the single-session price", func(t *testing.T) {
		unit, err := payments.PackageSessionPriceCents(5000, payments.TierStandard)
		if err != nil || unit != 4500 {
			t.Fatal(unit, err)
		}
		total, err := payments.PackagePriceCents(5000, payments.TierStandard)
		if err != nil || total != 18_000 {
			t.Fatal(total, err)
		}
	})

	t.Run("stacks the sliding scale before the package discount", func(t *testing.T) {
		scaled, err := payments.ApplySlidingScale(5000, payments.TierSliding)
		if err != nil || scaled != 3000 {
			t.Fatal(scaled, err)
		}
		unit, err := payments.PackageSessionPriceCents(5000, payments.TierSliding)
		if err != nil || unit != 2700 {
			t.Fatal(unit, err)
		}
		total, err := payments.PackagePriceCents(5000, payments.TierSliding)
		if err != nil || total != 10_800 {
			t.Fatal(total, err)
		}
	})

	t.Run("keeps the total an exact multiple of the credit price", func(t *testing.T) {
		for _, price := range []int64{4001, 4999, 6500, 101} {
			for _, tier := range []string{payments.TierStandard, payments.TierReduced, payments.TierSliding} {
				unit, err := payments.PackageSessionPriceCents(price, tier)
				if err != nil {
					t.Fatal(err)
				}
				total, err := payments.PackagePriceCents(price, tier)
				if err != nil {
					t.Fatal(err)
				}
				if total != unit*int64(payments.PackageSessions) {
					t.Fatalf("price %d tier %s", price, tier)
				}
				scaled, err := payments.ApplySlidingScale(price, tier)
				if err != nil || unit > scaled {
					t.Fatalf("unit %d scaled %d", unit, scaled)
				}
			}
		}
	})

	t.Run("expires credits a fixed elapsed duration after purchase", func(t *testing.T) {
		purchased := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
		got := payments.PackageExpiresAt(purchased).Sub(purchased)
		want := time.Duration(payments.PackageValidityDays) * 24 * time.Hour
		if got != want {
			t.Fatalf("%s vs %s", got, want)
		}
	})
}
