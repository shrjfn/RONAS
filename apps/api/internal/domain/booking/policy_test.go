// Translated from src/features/booking/policy.test.ts
package booking_test

import (
	"testing"
	"time"

	"github.com/ronas/api/internal/domain/booking"
)

func TestIsLateCancellation(t *testing.T) {
	if booking.MaxCancellationWindowHours != 168 {
		t.Fatalf("max window %d", booking.MaxCancellationWindowHours)
	}
	startsAt := mustTime(t, "2026-07-10T12:00:00Z")
	hour := time.Hour

	t.Run("is on time outside the window", func(t *testing.T) {
		if booking.IsLateCancellation(startsAt, 24, startsAt.Add(-25*hour)) {
			t.Fatal("25h early")
		}
		if booking.IsLateCancellation(startsAt, 24, startsAt.Add(-24*hour)) {
			t.Fatal("exactly 24h should be on time")
		}
	})

	t.Run("is late inside the window", func(t *testing.T) {
		if !booking.IsLateCancellation(startsAt, 24, startsAt.Add(-23*hour)) {
			t.Fatal("23h")
		}
		if !booking.IsLateCancellation(startsAt, 24, startsAt.Add(-1*hour)) {
			t.Fatal("1h")
		}
	})

	t.Run("a zero-hour window never marks late before start", func(t *testing.T) {
		if booking.IsLateCancellation(startsAt, 0, startsAt.Add(-time.Millisecond)) {
			t.Fatal("1ms before a zero window")
		}
	})
}
