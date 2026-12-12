package integration

import (
	"net/http"
	"net/url"
	"testing"
	"time"
)

// The admin calendar reaches the past, filters by booking status, refuses a
// bad range, and returns events in time order (audit F-41).
func TestAdminCalendarRangeAndStatus(t *testing.T) {
	e := newEnv(t)
	w := e.newWorld()
	cp := e.clientProfileID(w.client)
	admin := e.admin()
	now := time.Now().UTC().Truncate(time.Hour)

	past := e.insertBooking(w, cp, bookingSpec{status: "completed", payment: "paid", starts: now.AddDate(0, 0, -40), price: 5000, payout: 3750})
	cancelled := e.insertBooking(w, cp, bookingSpec{status: "cancelled_by_client", payment: "refunded", starts: now.AddDate(0, 0, -20), price: 5000, payout: 3750})
	later := e.insertBooking(w, cp, bookingSpec{status: "confirmed", payment: "paid", starts: now.AddDate(0, 0, 9), price: 5000, payout: 3750})
	sooner := e.insertBooking(w, cp, bookingSpec{status: "pending", payment: "unpaid", starts: now.AddDate(0, 0, 3), price: 5000, payout: 3750})

	ids := func(q url.Values) []string {
		t.Helper()
		q.Set("therapistId", w.profile.ID.String())
		res := e.do(http.MethodGet, "/api/v1/admin/calendar/events?"+q.Encode(), admin.token, nil)
		e.expectOK(res, "calendar "+q.Encode())
		out := []string{}
		for _, ev := range res.body["events"].([]any) {
			m := ev.(map[string]any)
			if m["type"] == "booking" {
				out = append(out, m["id"].(string))
			}
		}
		return out
	}
	rng := func(from, to time.Time, status string) url.Values {
		q := url.Values{"start": {from.Format(time.RFC3339)}, "end": {to.Format(time.RFC3339)}}
		if status != "" {
			q.Set("status", status)
		}
		return q
	}
	same := func(name string, got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: got %v, want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: got %v, want %v", name, got, want)
			}
		}
	}

	// Default window and status: the coming bookings, soonest first.
	same("default", ids(url.Values{}), sooner.ID.String(), later.ID.String())
	// The past 90 days, active statuses: the completed one only.
	same("past active", ids(rng(now.AddDate(0, 0, -90), now, "")), past.ID.String())
	same("past cancelled", ids(rng(now.AddDate(0, 0, -90), now, "cancelled")), cancelled.ID.String())
	same("past all", ids(rng(now.AddDate(0, 0, -90), now, "all")), past.ID.String(), cancelled.ID.String())

	for name, q := range map[string]url.Values{
		"bad start":      {"start": {"yesterday"}},
		"bad end":        {"end": {"2026-13-01"}},
		"end before":     rng(now, now.AddDate(0, 0, -1), ""),
		"over a year":    rng(now.AddDate(-2, 0, 0), now, ""),
		"unknown status": rng(now.AddDate(0, 0, -1), now, "deleted"),
	} {
		e.expectError(e.do(http.MethodGet, "/api/v1/admin/calendar/events?"+q.Encode(), admin.token, nil), http.StatusBadRequest, "invalid", name)
	}
}
