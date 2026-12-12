package payments

import (
	"errors"
	"testing"
)

func TestTiersDefaultsMatchTheOldHelpers(t *testing.T) {
	d := DefaultTiers()
	for _, tier := range []string{TierStandard, TierReduced, TierSliding} {
		for _, price := range []int64{0, 1, 999, 5000, 5500, 12900} {
			a, _ := d.Apply(price, tier)
			b, _ := ApplySlidingScale(price, tier)
			if a != b {
				t.Fatalf("%s %d: %d vs %d", tier, price, a, b)
			}
			p, _ := d.PackageSessionPrice(price, tier, PackageDiscountBps)
			q, _ := PackageSessionPriceCents(price, tier)
			if p != q {
				t.Fatalf("package %s %d: %d vs %d", tier, price, p, q)
			}
		}
	}
	if got, _ := d.PackageSessionPrice(5000, TierSliding, PackageDiscountBps); got != 2700 {
		t.Fatalf("sliding package unit: %d", got)
	}
}

func TestTiersWithKeepsOnlyValidOverrides(t *testing.T) {
	d := DefaultTiers()
	got := d.With(
		map[string]int64{TierReduced: 2500, TierSliding: -1, "vip": 9000, TierStandard: 10_001},
		map[string]int64{TierSliding: 4500, TierReduced: 0, TierStandard: MaxTierPriceCents + 1, "vip": 1},
	)
	want := map[string]int64{TierStandard: 0, TierReduced: 2500, TierSliding: 4000}
	for k, v := range want {
		if got.DiscountBps[k] != v {
			t.Errorf("discount %s = %d, want %d", k, got.DiscountBps[k], v)
		}
	}
	if len(got.DiscountBps) != 3 || len(got.MaxPriceCents) != 3 {
		t.Fatalf("unknown tiers leaked: %v %v", got.DiscountBps, got.MaxPriceCents)
	}
	if got.MaxPriceCents[TierSliding] != 4500 || got.MaxPriceCents[TierReduced] != 4000 || got.MaxPriceCents[TierStandard] != 5000 {
		t.Fatalf("caps: %v", got.MaxPriceCents)
	}
	// With copies: the defaults are untouched.
	if d.DiscountBps[TierReduced] != 2000 || TierDiscountBps[TierReduced] != 2000 {
		t.Fatal("With changed its receiver or the package defaults")
	}
}

func TestTiersApplyRoundsForTheClientAndRejectsBadInput(t *testing.T) {
	tiers := DefaultTiers().With(map[string]int64{TierReduced: 3333}, nil)
	// 999 * 3333 / 10000 = 332.97 -> discount 333, client pays 666.
	if got, _ := tiers.Apply(999, TierReduced); got != 666 {
		t.Fatalf("got %d", got)
	}
	if _, err := tiers.Apply(-1, TierReduced); !errors.Is(err, ErrPriceCents) {
		t.Fatal(err)
	}
	if _, err := tiers.Apply(5000, "vip"); !errors.Is(err, ErrBudgetTier) {
		t.Fatal(err)
	}
	if _, err := tiers.PackageSessionPrice(5000, TierStandard, 10_001); !errors.Is(err, ErrDiscountBps) {
		t.Fatal(err)
	}
	if cap, ok := tiers.MaxPrice("vip"); ok || cap != 0 {
		t.Fatal("unknown tier has a cap")
	}
}
