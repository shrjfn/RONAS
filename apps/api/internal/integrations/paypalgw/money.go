// Package paypalgw is the PayPal implementation of the billing gateway: Orders
// v2 for one-time charges and Subscriptions for the Care plan. It speaks plain
// REST; no PayPal SDK is imported.
//
// Money is integer minor units everywhere in the app. PayPal wants a decimal
// string, so the conversion lives here, at the HTTP edge, and is exact: a value
// that is not a whole number of cents is rejected, never rounded.
package paypalgw

import (
	"errors"
	"strconv"
	"strings"
)

// ErrNotCents is a decimal amount that is not a whole number of cents.
var ErrNotCents = errors.New("amount is not a whole number of cents")

// ToDecimal formats integer minor units as PayPal's decimal string, "129.00".
// A negative or zero amount is rejected: PayPal does not accept either.
func ToDecimal(cents int64) (string, error) {
	if cents <= 0 {
		return "", ErrNotCents
	}
	whole, frac := cents/100, cents%100
	f := strconv.FormatInt(frac, 10)
	if len(f) == 1 {
		f = "0" + f
	}
	return strconv.FormatInt(whole, 10) + "." + f, nil
}

// FromDecimal parses PayPal's decimal string into integer minor units. It
// accepts "129", "129.5", and "129.50", and rejects a third decimal digit, a
// sign, an exponent, an empty part, and anything else that is not plain digits.
func FromDecimal(s string) (int64, error) {
	s = strings.TrimSpace(s)
	whole, frac, hasFrac := strings.Cut(s, ".")
	if whole == "" || len(whole) > 15 || !digits(whole) {
		return 0, ErrNotCents
	}
	if hasFrac {
		if frac == "" || len(frac) > 2 || !digits(frac) {
			return 0, ErrNotCents
		}
		frac += strings.Repeat("0", 2-len(frac))
	} else {
		frac = "00"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, ErrNotCents
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, ErrNotCents
	}
	return w*100 + f, nil
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}
