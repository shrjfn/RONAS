package payments

import (
	"errors"
	"time"

	"github.com/ronas/api/internal/domain/onboarding"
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

// MaxTierPriceCents bounds an admin-set cap.
const MaxTierPriceCents int64 = 100_000

// Tiers is the discount and the match cap for each budget tier. The admin
// pricing settings override the defaults, and every charge, quote, and the
// matching filter read the same Tiers, so the price a client is shown is the
// price they are charged.
type Tiers struct {
	DiscountBps   map[string]int64
	MaxPriceCents map[string]int64
}

// DefaultTiers is a fresh copy of the built-in discounts and caps.
func DefaultTiers() Tiers {
	t := Tiers{DiscountBps: map[string]int64{}, MaxPriceCents: map[string]int64{}}
	for k, v := range TierDiscountBps {
		t.DiscountBps[k] = v
	}
	for k, v := range onboarding.TierMaxPriceCents {
		t.MaxPriceCents[k] = v
	}
	return t
}

// With returns a copy with the valid overrides applied: known tiers only, a
// discount from 0 to 10000 bps, a cap from 1 to MaxTierPriceCents. Anything
// else is ignored, so a bad stored value falls back to the default.
func (t Tiers) With(discounts, caps map[string]int64) Tiers {
	out := Tiers{DiscountBps: map[string]int64{}, MaxPriceCents: map[string]int64{}}
	for k, v := range t.DiscountBps {
		out.DiscountBps[k] = v
	}
	for k, v := range t.MaxPriceCents {
		out.MaxPriceCents[k] = v
	}
	for k, v := range discounts {
		if _, known := TierDiscountBps[k]; known && v >= 0 && v <= 10_000 {
			out.DiscountBps[k] = v
		}
	}
	for k, v := range caps {
		if _, known := TierDiscountBps[k]; known && v > 0 && v <= MaxTierPriceCents {
			out.MaxPriceCents[k] = v
		}
	}
	return out
}

// Apply discounts priceCents for tier. The discount is rounded up.
func (t Tiers) Apply(priceCents int64, tier string) (int64, error) {
	if priceCents < 0 {
		return 0, ErrPriceCents
	}
	bps, ok := t.DiscountBps[tier]
	if !ok {
		return 0, ErrBudgetTier
	}
	return priceCents - ceilDiv(priceCents*bps, 10_000), nil
}

// PackageSessionPrice applies the tier discount, then packageBps (the active
// package plan's discount). Both round in the client's favor.
func (t Tiers) PackageSessionPrice(sessionPriceCents int64, tier string, packageBps int64) (int64, error) {
	if packageBps < 0 || packageBps > 10_000 {
		return 0, ErrDiscountBps
	}
	discounted, err := t.Apply(sessionPriceCents, tier)
	if err != nil {
		return 0, err
	}
	return discounted - ceilDiv(discounted*packageBps, 10_000), nil
}

// ErrDiscountBps means a discount is outside 0 to 10000 basis points.
var ErrDiscountBps = errors.New("discount must be 0 to 10000 bps")

// MaxPrice is the match cap for tier.
func (t Tiers) MaxPrice(tier string) (int64, bool) {
	v, ok := t.MaxPriceCents[tier]
	return v, ok
}

// ErrBudgetTier means the tier is not one of the three known values.
var ErrBudgetTier = errors.New("unknown budget tier")

// ceilDiv is ceiling division for non-negative n and positive d.
func ceilDiv(n, d int64) int64 {
	if n <= 0 {
		return 0
	}
	return (n + d - 1) / d
}

// ApplySlidingScale discounts priceCents for tier with the default discounts.
// The discount is rounded up. Request paths use Tiers.Apply with the admin
// settings instead.
func ApplySlidingScale(priceCents int64, tier string) (int64, error) {
	return DefaultTiers().Apply(priceCents, tier)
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

// PackageSessionPriceCents applies the default sliding scale first, then the
// package discount. Both round in the client's favor.
func PackageSessionPriceCents(sessionPriceCents int64, tier string) (int64, error) {
	return DefaultTiers().PackageSessionPrice(sessionPriceCents, tier, PackageDiscountBps)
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
