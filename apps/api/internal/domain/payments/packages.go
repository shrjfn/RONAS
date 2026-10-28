package payments

import "time"

// SessionsForAutoSubscription is the number of delivered sessions required
// before the monthly plan can take over. It is the package size.
const SessionsForAutoSubscription = PackageSessions

// DeliverableBooking is the slice of a booking the delivery rule reads.
type DeliverableBooking struct {
	StartsAt    time.Time
	DurationMin int
	Status      string
}

// IsDelivered reports whether the session counts as delivered.
// completed counts even in the future. confirmed counts once the whole slot has elapsed.
func IsDelivered(booking DeliverableBooking, now time.Time) bool {
	if booking.Status == "completed" {
		return true
	}
	if booking.Status != "confirmed" {
		return false
	}
	end := booking.StartsAt.Add(time.Duration(booking.DurationMin) * time.Minute)
	return !end.After(now)
}

// CountDeliveredSessions counts bookings that IsDelivered accepts.
func CountDeliveredSessions(bookings []DeliverableBooking, now time.Time) int {
	n := 0
	for _, b := range bookings {
		if IsDelivered(b, now) {
			n++
		}
	}
	return n
}

// PackageCredit is one prepaid package a booking might draw from.
type PackageCredit struct {
	ID                string
	SessionsTotal     int
	Used              int
	Remaining         int
	SessionPriceCents int64
	Currency          string
	ExpiresAt         time.Time
}

// RemainingCredits is sessions still on a package, never negative.
func RemainingCredits(sessionsTotal, used int) int {
	if used >= sessionsTotal {
		return 0
	}
	return sessionsTotal - used
}

// PickPackageForBooking returns the soonest-expiring package that still has a
// credit and has not expired. Equal expiry keeps input order.
func PickPackageForBooking(packages []PackageCredit, now time.Time) *PackageCredit {
	type indexed struct {
		i int
		p PackageCredit
	}
	var live []indexed
	for i, p := range packages {
		if p.Remaining > 0 && p.ExpiresAt.After(now) {
			live = append(live, indexed{i: i, p: p})
		}
	}
	if len(live) == 0 {
		return nil
	}
	best := live[0]
	for _, item := range live[1:] {
		if item.p.ExpiresAt.Before(best.p.ExpiresAt) {
			best = item
		}
	}
	out := best.p
	return &out
}

// AutoSubscriptionInput is the deterministic gate for starting a monthly plan.
type AutoSubscriptionInput struct {
	DeliveredSessions int
	OptedIn           bool
	HasSubscription   bool
	PrepaidRemaining  int
	AlreadyActivated  bool
}

// IsAutoSubscriptionEligible is true only with consent, no existing plan,
// no unspent prepaid credits, no prior activation, and a full package delivered.
func IsAutoSubscriptionEligible(in AutoSubscriptionInput) bool {
	if !in.OptedIn {
		return false
	}
	if in.HasSubscription {
		return false
	}
	if in.AlreadyActivated {
		return false
	}
	if in.PrepaidRemaining > 0 {
		return false
	}
	return in.DeliveredSessions >= SessionsForAutoSubscription
}

// HasCompletedFullPackage is the same threshold without the consent gate.
func HasCompletedFullPackage(deliveredSessions int) bool {
	return deliveredSessions >= SessionsForAutoSubscription
}
