package payments

import "errors"

// PlatformFeeBps is the platform fee, 25% (2500 basis points).
const PlatformFeeBps = 2500

// ErrPriceCents means priceCents was not a non-negative integer.
var ErrPriceCents = errors.New("priceCents must be a non-negative integer")

// ErrFeeBps means feeBps was outside 0…10000.
var ErrFeeBps = errors.New("feeBps must be an integer between 0 and 10000")

// PayoutSplit is the integer split of a session price.
// The two parts sum to the price. The remainder of floor division goes to the therapist.
type PayoutSplit struct {
	PlatformFeeCents     int64
	TherapistPayoutCents int64
}

// ComputePayoutSplit applies feeBps with floor division.
// Pass PlatformFeeBps for the product default of 25%.
func ComputePayoutSplit(priceCents int64, feeBps int) (PayoutSplit, error) {
	if priceCents < 0 {
		return PayoutSplit{}, ErrPriceCents
	}
	if feeBps < 0 || feeBps > 10_000 {
		return PayoutSplit{}, ErrFeeBps
	}
	platform := (priceCents * int64(feeBps)) / 10_000
	return PayoutSplit{
		PlatformFeeCents:     platform,
		TherapistPayoutCents: priceCents - platform,
	}, nil
}
