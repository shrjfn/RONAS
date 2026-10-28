// Cancellation policy. A client cancelling inside the therapist's window
// forfeits the payment or subscription credit. Therapist cancellations are
// not decided here.
package booking

import "time"

// MaxCancellationWindowHours is the largest window a therapist may set (one week).
const MaxCancellationWindowHours = 168

// IsLateCancellation reports whether now is strictly inside windowHours of the session start.
// The instant exactly windowHours before the start is still on time.
func IsLateCancellation(startsAt time.Time, windowHours int, now time.Time) bool {
	deadline := startsAt.Add(-time.Duration(windowHours) * time.Hour)
	return now.After(deadline)
}
