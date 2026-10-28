package payments

import (
	"errors"
	"time"
)

// Budget tiers. Discounts are basis points off the price being charged.
// standard 0, reduced 2000, sliding 4000. The discount rounds up (client favor).
const (
	TierStandard = "standard"
	TierReduced  = "reduced"
	TierSliding  = "sliding"
)

// TierDiscountBps is the sliding-scale discount for each budget tier.
var TierDiscountBps = map[string]int64{
	TierStandard: 0,
	TierReduced:  2000,
	TierSliding:  4000,
}

// ErrBudgetTier means the tier is not one of the three known values.
var ErrBudgetTier = errors.New("unknown budget tier")

func discountBps(tier string) (int64, error) {
	bps, ok := TierDiscountBps[tier]
	if !ok {
		return 0, ErrBudgetTier
	}
	return bps, nil
}

// ceilDiv is ceiling division for non-negative n and positive d.
func ceilDiv(n, d int64) int64 {
	if n <= 0 {
		return 0
	}
	return (n + d - 1) / d
}

// ApplySlidingScale discounts priceCents for tier. The discount is rounded up.
func ApplySlidingScale(priceCents int64, tier string) (int64, error) {
	if priceCents < 0 {
		return 0, ErrPriceCents
	}
	bps, err := discountBps(tier)
	if err != nil {
		return 0, err
	}
	discount := ceilDiv(priceCents*bps, 10_000)
	return priceCents - discount, nil
}

// ListSessionPriceCents is the schema default and the rate the marketing site quotes.
const ListSessionPriceCents int64 = 5_000

// CarePlan is the launch subscription. Unused credits do not roll over.
var CarePlan = struct {
	ID                string
	PriceCents        int64
	Currency          string
	SessionsPerPeriod int
}{
	ID:                "care_monthly",
	PriceCents:        12_900,
	Currency:          "USD",
	SessionsPerPeriod: 4,
}

// SubscriptionPriceForTier applies the sliding scale to the Care plan price.
func SubscriptionPriceForTier(tier string) (int64, error) {
	return ApplySlidingScale(CarePlan.PriceCents, tier)
}

// Session package: 4 sessions, a further 1000 bps off the already-scaled price,
// expiring after a fixed 120-day duration (not a calendar add).
const (
	PackageSessions     = 4
	PackageDiscountBps  = 1000
	PackageValidityDays = 120
)

// PackageSessionPriceCents applies the sliding scale first, then the package discount.
// Both round in the client's favor.
func PackageSessionPriceCents(sessionPriceCents int64, tier string) (int64, error) {
	discounted, err := ApplySlidingScale(sessionPriceCents, tier)
	if err != nil {
		return 0, err
	}
	extra := ceilDiv(discounted*PackageDiscountBps, 10_000)
	return discounted - extra, nil
}

// PackagePriceCents is sessions times the per-credit price, so there is no remainder.
func PackagePriceCents(sessionPriceCents int64, tier string) (int64, error) {
	unit, err := PackageSessionPriceCents(sessionPriceCents, tier)
	if err != nil {
		return 0, err
	}
	return unit * PackageSessions, nil
}

// PackageExpiresAt is purchasedAt plus a fixed elapsed duration.
// It does not use calendar addition, so a DST transition cannot move it.
func PackageExpiresAt(purchasedAt time.Time) time.Time {
	return purchasedAt.Add(time.Duration(PackageValidityDays) * 24 * time.Hour)
}
