// Translated from src/features/payments/packages.test.ts
// (delivery, credits, and auto-subscription; package prices are in pricing_test.go).
package payments_test

import (
	"testing"
	"time"

	"github.com/ronas/api/internal/domain/payments"
)

func pkgNow(t *testing.T) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, "2026-03-15T12:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func bookingAt(starts string, duration int, status string) payments.DeliverableBooking {
	ts, _ := time.Parse(time.RFC3339, starts)
	return payments.DeliverableBooking{StartsAt: ts, DurationMin: duration, Status: status}
}

func TestIsDelivered(t *testing.T) {
	now := pkgNow(t)

	t.Run("counts a confirmed session only once the whole slot has elapsed", func(t *testing.T) {
		if !payments.IsDelivered(bookingAt("2026-03-15T10:00:00Z", 50, "confirmed"), now) {
			t.Fatal("10:00 should be delivered by 12:00")
		}
		if payments.IsDelivered(bookingAt("2026-03-15T11:30:00Z", 50, "confirmed"), now) {
			t.Fatal("11:30 should still be in progress")
		}
		if !payments.IsDelivered(bookingAt("2026-03-15T11:10:00Z", 50, "confirmed"), now) {
			t.Fatal("exactly at the end instant counts")
		}
	})

	t.Run("honours an explicit completion regardless of the clock", func(t *testing.T) {
		if !payments.IsDelivered(bookingAt("2026-04-01T10:00:00Z", 50, "completed"), now) {
			t.Fatal("future completion")
		}
	})

	t.Run("never counts cancelled or unpaid-pending sessions", func(t *testing.T) {
		for _, status := range []string{"cancelled_by_client", "cancelled_by_therapist", "pending"} {
			if payments.IsDelivered(bookingAt("2026-03-15T10:00:00Z", 50, status), now) {
				t.Fatal(status)
			}
		}
	})

	t.Run("counts across a mixed history", func(t *testing.T) {
		n := payments.CountDeliveredSessions([]payments.DeliverableBooking{
			bookingAt("2026-03-15T10:00:00Z", 50, "confirmed"),
			bookingAt("2026-03-15T10:00:00Z", 50, "completed"),
			bookingAt("2026-03-15T10:00:00Z", 50, "cancelled_by_client"),
			bookingAt("2026-03-20T10:00:00Z", 50, "confirmed"),
		}, now)
		if n != 2 {
			t.Fatal(n)
		}
	})
}

func TestPackageCredits(t *testing.T) {
	now := pkgNow(t)
	pkg := func(over payments.PackageCredit) payments.PackageCredit {
		base := payments.PackageCredit{
			ID: "p1", SessionsTotal: 4, Used: 0, Remaining: 4,
			SessionPriceCents: 4500, Currency: "USD",
			ExpiresAt: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		}
		if over.ID != "" {
			base.ID = over.ID
		}
		if over.Used != 0 {
			base.Used = over.Used
		}
		if over.Remaining != 0 || over.ID == "spent" {
			base.Remaining = over.Remaining
		}
		if !over.ExpiresAt.IsZero() {
			base.ExpiresAt = over.ExpiresAt
		}
		return base
	}

	t.Run("never reports negative remaining credits", func(t *testing.T) {
		if payments.RemainingCredits(4, 5) != 0 || payments.RemainingCredits(4, 1) != 3 {
			t.Fatal("remaining")
		}
	})

	t.Run("spends the soonest-expiring package first", func(t *testing.T) {
		soon := pkg(payments.PackageCredit{ID: "soon", ExpiresAt: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)})
		later := pkg(payments.PackageCredit{ID: "later", ExpiresAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)})
		got := payments.PickPackageForBooking([]payments.PackageCredit{later, soon}, now)
		if got == nil || got.ID != "soon" {
			t.Fatalf("%v", got)
		}
	})

	t.Run("skips exhausted and expired packages", func(t *testing.T) {
		spent := pkg(payments.PackageCredit{ID: "spent", Used: 4, Remaining: 0})
		expired := pkg(payments.PackageCredit{ID: "expired", ExpiresAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
		if payments.PickPackageForBooking([]payments.PackageCredit{spent, expired}, now) != nil {
			t.Fatal("expected nil")
		}
		got := payments.PickPackageForBooking([]payments.PackageCredit{spent, expired, pkg(payments.PackageCredit{})}, now)
		if got == nil || got.ID != "p1" {
			t.Fatalf("%v", got)
		}
	})
}

func TestIsAutoSubscriptionEligible(t *testing.T) {
	base := payments.AutoSubscriptionInput{
		DeliveredSessions: 4,
		OptedIn:           true,
		HasSubscription:   false,
		PrepaidRemaining:  0,
		AlreadyActivated:  false,
	}

	t.Run("activates after a full package has been delivered", func(t *testing.T) {
		if !payments.IsAutoSubscriptionEligible(base) {
			t.Fatal("base")
		}
		more := base
		more.DeliveredSessions = 9
		if !payments.IsAutoSubscriptionEligible(more) {
			t.Fatal("9")
		}
	})

	t.Run("waits until the fourth session is delivered", func(t *testing.T) {
		for _, n := range []int{0, 1, 3} {
			in := base
			in.DeliveredSessions = n
			if payments.IsAutoSubscriptionEligible(in) {
				t.Fatal(n)
			}
		}
	})

	t.Run("never starts a recurring charge without consent", func(t *testing.T) {
		in := base
		in.OptedIn = false
		if payments.IsAutoSubscriptionEligible(in) {
			t.Fatal("no consent")
		}
	})

	t.Run("does not bill over an existing plan or unspent prepaid credits", func(t *testing.T) {
		sub := base
		sub.HasSubscription = true
		if payments.IsAutoSubscriptionEligible(sub) {
			t.Fatal("subscription")
		}
		prepaid := base
		prepaid.PrepaidRemaining = 1
		if payments.IsAutoSubscriptionEligible(prepaid) {
			t.Fatal("prepaid")
		}
	})

	t.Run("activates at most once", func(t *testing.T) {
		in := base
		in.AlreadyActivated = true
		if payments.IsAutoSubscriptionEligible(in) {
			t.Fatal("already")
		}
	})
}

func TestHasCompletedFullPackage(t *testing.T) {
	if payments.HasCompletedFullPackage(3) {
		t.Fatal("3")
	}
	if !payments.HasCompletedFullPackage(4) {
		t.Fatal("4")
	}
}
