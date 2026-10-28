package payments

import (
	"errors"
	"math"
)

// ErrNonNegativeInteger is returned when a money amount is not a non-negative integer.
var ErrNonNegativeInteger = errors.New("must be a non-negative integer")

// ParseNonNegativeCents rejects values that are not non-negative integers.
// JavaScript numbers are floats, so the TypeScript guards use Number.isInteger.
// Call this at the boundary, then keep the rest of the math in int64.
func ParseNonNegativeCents(v float64) (int64, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v != math.Trunc(v) || v > float64(math.MaxInt64) {
		return 0, ErrNonNegativeInteger
	}
	return int64(v), nil
}
