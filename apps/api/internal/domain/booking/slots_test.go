// Translated from src/features/booking/slots.test.ts
package booking_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ronas/api/internal/domain/booking"
)

func mustTime(t *testing.T, iso string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func formatJS(ts time.Time) string {
	return ts.UTC().Format("2006-01-02T15:04:05.000Z")
}

func tueMorning() []booking.AvailabilityRule {
	return []booking.AvailabilityRule{{Weekday: 2, StartMinute: 540, EndMinute: 720}}
}

func slotsInZone(t *testing.T, tz string, now time.Time, rules []booking.AvailabilityRule, busy []booking.BusyInterval) []time.Time {
	t.Helper()
	if rules == nil {
		rules = tueMorning()
	}
	slots, err := booking.ComputeOpenSlots(booking.SlotContext{
		Rules:             rules,
		TherapistTimezone: tz,
		Busy:              busy,
		Now:               now,
	})
	if err != nil {
		t.Fatal(err)
	}
	return slots
}

func hasInstant(slots []time.Time, want time.Time) bool {
	for _, s := range slots {
		if s.Equal(want) {
			return true
		}
	}
	return false
}

func isosOnDay(slots []time.Time, day string) []string {
	var out []string
	for _, s := range slots {
		iso := formatJS(s)
		if strings.HasPrefix(iso, day) {
			out = append(out, iso)
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSchedulingConstants(t *testing.T) {
	// slots.ts constants named in CURRENT_STATE.md section 7.
	if booking.SessionDurationMin != 50 || booking.MaxWindowsPerDay != 4 || booking.BookingHorizonDays != 14 {
		t.Fatalf("duration %d windows %d horizon %d", booking.SessionDurationMin, booking.MaxWindowsPerDay, booking.BookingHorizonDays)
	}
	if booking.MinLeadTime != 2*time.Hour || booking.RecurringWeeks != 4 {
		t.Fatalf("lead %s weeks %d", booking.MinLeadTime, booking.RecurringWeeks)
	}
}

func TestComputeOpenSlotsDST(t *testing.T) {
	t.Run("keeps therapist wall-clock time across the US spring-forward transition", func(t *testing.T) {
		now := mustTime(t, "2026-03-02T00:00:00Z")
		slots := slotsInZone(t, "America/Los_Angeles", now, nil, nil)
		if !hasInstant(slots, mustTime(t, "2026-03-03T17:00:00Z")) {
			t.Fatal("missing PST 9:00")
		}
		if !hasInstant(slots, mustTime(t, "2026-03-10T16:00:00Z")) {
			t.Fatal("missing PDT 9:00")
		}
	})

	t.Run("keeps therapist wall-clock time across the EU fall-back transition", func(t *testing.T) {
		now := mustTime(t, "2026-10-19T00:00:00Z")
		slots := slotsInZone(t, "Europe/London", now, nil, nil)
		if !hasInstant(slots, mustTime(t, "2026-10-20T08:00:00Z")) {
			t.Fatal("missing BST 9:00")
		}
		if !hasInstant(slots, mustTime(t, "2026-10-27T09:00:00Z")) {
			t.Fatal("missing GMT 9:00")
		}
	})

	t.Run("handles zones without DST (Asia/Dubai) and non-hour offsets (Asia/Tehran)", func(t *testing.T) {
		now := mustTime(t, "2026-03-02T00:00:00Z")
		dubai := slotsInZone(t, "Asia/Dubai", now, nil, nil)
		if !hasInstant(dubai, mustTime(t, "2026-03-03T05:00:00Z")) {
			t.Fatal("missing Dubai 9:00")
		}
		tehran := slotsInZone(t, "Asia/Tehran", now, nil, nil)
		if !hasInstant(tehran, mustTime(t, "2026-03-03T05:30:00Z")) {
			t.Fatal("missing Tehran 9:00")
		}
	})
}

func TestComputeOpenSlotsRules(t *testing.T) {
	now := mustTime(t, "2026-03-02T00:00:00Z")

	t.Run("fits 50-minute sessions on a 60-minute grid within the window", func(t *testing.T) {
		slots := slotsInZone(t, "UTC", now, nil, nil)
		got := isosOnDay(slots, "2026-03-03")
		want := []string{
			"2026-03-03T09:00:00.000Z",
			"2026-03-03T10:00:00.000Z",
			"2026-03-03T11:00:00.000Z",
		}
		if !equalStrings(got, want) {
			t.Fatalf("%v", got)
		}
	})

	t.Run("excludes slots that overlap existing bookings", func(t *testing.T) {
		busy := []booking.BusyInterval{{StartsAt: mustTime(t, "2026-03-03T10:00:00Z"), DurationMin: 50}}
		slots := slotsInZone(t, "UTC", now, tueMorning(), busy)
		if hasInstant(slots, mustTime(t, "2026-03-03T10:00:00Z")) {
			t.Fatal("10:00 should be busy")
		}
		if !hasInstant(slots, mustTime(t, "2026-03-03T09:00:00Z")) || !hasInstant(slots, mustTime(t, "2026-03-03T11:00:00Z")) {
			t.Fatal("neighbors should remain")
		}
	})

	t.Run("enforces the minimum lead time", func(t *testing.T) {
		lateNow := mustTime(t, "2026-03-03T08:30:00Z")
		slots := slotsInZone(t, "UTC", lateNow, nil, nil)
		if hasInstant(slots, mustTime(t, "2026-03-03T09:00:00Z")) || hasInstant(slots, mustTime(t, "2026-03-03T10:00:00Z")) {
			t.Fatal("under 2h notice")
		}
		if !hasInstant(slots, mustTime(t, "2026-03-03T11:00:00Z")) {
			t.Fatal("11:00 should remain")
		}
	})

	t.Run("returns slots sorted ascending", func(t *testing.T) {
		slots := slotsInZone(t, "Europe/Berlin", now, nil, nil)
		for i := 1; i < len(slots); i++ {
			if slots[i].Before(slots[i-1]) {
				t.Fatal("not sorted")
			}
		}
	})

	t.Run("offers both windows when a weekday is split around a break", func(t *testing.T) {
		split := []booking.AvailabilityRule{
			{Weekday: 2, StartMinute: 540, EndMinute: 720},
			{Weekday: 2, StartMinute: 840, EndMinute: 1020},
		}
		slots, err := booking.ComputeOpenSlots(booking.SlotContext{
			Rules: split, TherapistTimezone: "UTC", Busy: nil, Now: now,
		})
		if err != nil {
			t.Fatal(err)
		}
		got := isosOnDay(slots, "2026-03-03")
		want := []string{
			"2026-03-03T09:00:00.000Z",
			"2026-03-03T10:00:00.000Z",
			"2026-03-03T11:00:00.000Z",
			"2026-03-03T14:00:00.000Z",
			"2026-03-03T15:00:00.000Z",
			"2026-03-03T16:00:00.000Z",
		}
		if !equalStrings(got, want) {
			t.Fatalf("%v", got)
		}
		for _, absent := range []string{"2026-03-03T12:00:00.000Z", "2026-03-03T13:00:00.000Z"} {
			for _, iso := range got {
				if iso == absent {
					t.Fatalf("break slot %s", absent)
				}
			}
		}
	})
}

func TestComputeOpenSlotsTimeOff(t *testing.T) {
	now := mustTime(t, "2026-03-02T00:00:00Z")

	t.Run("blocks every slot on a single day off", func(t *testing.T) {
		slots, err := booking.ComputeOpenSlots(booking.SlotContext{
			Rules: tueMorning(), TherapistTimezone: "UTC", Now: now,
			TimeOff: []booking.TimeOffRange{{StartDate: "2026-03-03", EndDate: "2026-03-03"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(isosOnDay(slots, "2026-03-03")) != 0 {
			t.Fatal("Mar 3 should be empty")
		}
		if !hasInstant(slots, mustTime(t, "2026-03-10T09:00:00Z")) {
			t.Fatal("following Tuesday should remain")
		}
	})

	t.Run("blocks an inclusive multi-day range and nothing outside it", func(t *testing.T) {
		slots, err := booking.ComputeOpenSlots(booking.SlotContext{
			Rules: tueMorning(), TherapistTimezone: "UTC", Now: now,
			TimeOff: []booking.TimeOffRange{{StartDate: "2026-03-03", EndDate: "2026-03-10"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(slots) != 0 {
			t.Fatalf("got %d slots", len(slots))
		}
	})

	t.Run("applies the range in the therapist's zone, not UTC", func(t *testing.T) {
		slots, err := booking.ComputeOpenSlots(booking.SlotContext{
			Rules: tueMorning(), TherapistTimezone: "Asia/Tehran", Now: now,
			TimeOff: []booking.TimeOffRange{{StartDate: "2026-03-03", EndDate: "2026-03-03"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if hasInstant(slots, mustTime(t, "2026-03-03T05:30:00Z")) {
			t.Fatal("Tehran Mar 3 should be off")
		}
	})

	t.Run("leaves slots untouched when no time off is set", func(t *testing.T) {
		withEmpty, err := booking.ComputeOpenSlots(booking.SlotContext{
			Rules: tueMorning(), TherapistTimezone: "UTC", Now: now,
			TimeOff: []booking.TimeOffRange{},
		})
		if err != nil {
			t.Fatal(err)
		}
		plain := slotsInZone(t, "UTC", now, nil, nil)
		if len(withEmpty) != len(plain) {
			t.Fatalf("%d vs %d", len(withEmpty), len(plain))
		}
		for i := range withEmpty {
			if !withEmpty[i].Equal(plain[i]) {
				t.Fatalf("index %d", i)
			}
		}
	})
}

func TestComputeOpenSlotsBusyBlocks(t *testing.T) {
	now := mustTime(t, "2026-03-02T00:00:00Z")
	withBlocks := func(t *testing.T, tz string, blocks []booking.BusyBlock) []time.Time {
		t.Helper()
		slots, err := booking.ComputeOpenSlots(booking.SlotContext{
			Rules: tueMorning(), TherapistTimezone: tz, Now: now, BusyBlocks: blocks,
		})
		if err != nil {
			t.Fatal(err)
		}
		return slots
	}

	t.Run("removes only the slots a partial-day block covers", func(t *testing.T) {
		slots := withBlocks(t, "UTC", []booking.BusyBlock{{Date: "2026-03-03", StartMinute: 600, EndMinute: 660}})
		got := isosOnDay(slots, "2026-03-03")
		want := []string{"2026-03-03T09:00:00.000Z", "2026-03-03T11:00:00.000Z"}
		if !equalStrings(got, want) {
			t.Fatalf("%v", got)
		}
	})

	t.Run("removes a slot the block only partly overlaps", func(t *testing.T) {
		slots := withBlocks(t, "UTC", []booking.BusyBlock{{Date: "2026-03-03", StartMinute: 570, EndMinute: 615}})
		got := isosOnDay(slots, "2026-03-03")
		if !equalStrings(got, []string{"2026-03-03T11:00:00.000Z"}) {
			t.Fatalf("%v", got)
		}
	})

	t.Run("leaves a block that ends exactly when a session starts alone", func(t *testing.T) {
		slots := withBlocks(t, "UTC", []booking.BusyBlock{{Date: "2026-03-03", StartMinute: 480, EndMinute: 540}})
		if !hasInstant(slots, mustTime(t, "2026-03-03T09:00:00Z")) {
			t.Fatal("abutting block removed the session")
		}
	})

	t.Run("applies to that date only, leaving the same weekday next week open", func(t *testing.T) {
		slots := withBlocks(t, "UTC", []booking.BusyBlock{{Date: "2026-03-03", StartMinute: 0, EndMinute: 24 * 60}})
		if len(isosOnDay(slots, "2026-03-03")) != 0 {
			t.Fatal("Mar 3 should be blocked")
		}
		if !hasInstant(slots, mustTime(t, "2026-03-10T09:00:00Z")) {
			t.Fatal("next week should remain")
		}
	})

	t.Run("blocks the therapist's wall-clock hours, not the UTC ones (Asia/Tehran)", func(t *testing.T) {
		slots := withBlocks(t, "Asia/Tehran", []booking.BusyBlock{{Date: "2026-03-03", StartMinute: 600, EndMinute: 660}})
		if hasInstant(slots, mustTime(t, "2026-03-03T06:30:00Z")) {
			t.Fatal("10:00 Tehran should be blocked")
		}
		if !hasInstant(slots, mustTime(t, "2026-03-03T05:30:00Z")) || !hasInstant(slots, mustTime(t, "2026-03-03T07:30:00Z")) {
			t.Fatal("neighboring Tehran hours should remain")
		}
	})

	t.Run("keeps blocking the same local hours across a DST transition", func(t *testing.T) {
		slots, err := booking.ComputeOpenSlots(booking.SlotContext{
			Rules: tueMorning(), TherapistTimezone: "America/Los_Angeles", Now: now,
			BusyBlocks: []booking.BusyBlock{
				{Date: "2026-03-03", StartMinute: 540, EndMinute: 600},
				{Date: "2026-03-10", StartMinute: 540, EndMinute: 600},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if hasInstant(slots, mustTime(t, "2026-03-03T17:00:00Z")) || hasInstant(slots, mustTime(t, "2026-03-10T16:00:00Z")) {
			t.Fatal("9:00 local should be blocked on both sides of the transition")
		}
		if !hasInstant(slots, mustTime(t, "2026-03-03T18:00:00Z")) || !hasInstant(slots, mustTime(t, "2026-03-10T17:00:00Z")) {
			t.Fatal("10:00 local should remain")
		}
	})

	t.Run("combines with existing bookings and time off", func(t *testing.T) {
		slots, err := booking.ComputeOpenSlots(booking.SlotContext{
			Rules: tueMorning(), TherapistTimezone: "Europe/London", Now: now,
			Busy:       []booking.BusyInterval{{StartsAt: mustTime(t, "2026-03-03T09:00:00Z"), DurationMin: 50}},
			BusyBlocks: []booking.BusyBlock{{Date: "2026-03-03", StartMinute: 600, EndMinute: 660}},
			TimeOff:    []booking.TimeOffRange{{StartDate: "2026-03-10", EndDate: "2026-03-10"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, len(slots))
		for i, s := range slots {
			got[i] = formatJS(s)
		}
		if !equalStrings(got, []string{"2026-03-03T11:00:00.000Z"}) {
			t.Fatalf("%v", got)
		}
	})

	t.Run("leaves slots untouched when no blocks are set", func(t *testing.T) {
		got := withBlocks(t, "UTC", nil)
		plain := slotsInZone(t, "UTC", now, nil, nil)
		if len(got) != len(plain) {
			t.Fatalf("%d vs %d", len(got), len(plain))
		}
		for i := range got {
			if !got[i].Equal(plain[i]) {
				t.Fatalf("index %d", i)
			}
		}
	})
}

func TestBusyBlockToUTCInterval(t *testing.T) {
	t.Run("resolves the block's local hours against the zone's offset for that date", func(t *testing.T) {
		start, end, err := booking.BusyBlockToUTCInterval(booking.BusyBlock{
			Date: "2026-03-10", StartMinute: 540, EndMinute: 660,
		}, "America/Los_Angeles")
		if err != nil {
			t.Fatal(err)
		}
		if formatJS(start) != "2026-03-10T16:00:00.000Z" || formatJS(end) != "2026-03-10T18:00:00.000Z" {
			t.Fatalf("%s %s", formatJS(start), formatJS(end))
		}
	})

	t.Run("uses the pre-transition offset for a date before the switch", func(t *testing.T) {
		start, _, err := booking.BusyBlockToUTCInterval(booking.BusyBlock{
			Date: "2026-03-03", StartMinute: 540, EndMinute: 660,
		}, "America/Los_Angeles")
		if err != nil {
			t.Fatal(err)
		}
		if formatJS(start) != "2026-03-03T17:00:00.000Z" {
			t.Fatal(formatJS(start))
		}
	})
}

func TestAddDaysToISODate(t *testing.T) {
	t.Run("rolls over months and years", func(t *testing.T) {
		got, err := booking.AddDaysToISODate("2026-03-03", 7)
		if err != nil || got != "2026-03-10" {
			t.Fatal(got, err)
		}
		got, err = booking.AddDaysToISODate("2026-12-30", 3)
		if err != nil || got != "2027-01-02" {
			t.Fatal(got, err)
		}
		got, err = booking.AddDaysToISODate("2028-02-28", 1)
		if err != nil || got != "2028-02-29" {
			t.Fatal(got, err)
		}
	})
}

func TestWeeklyOccurrences(t *testing.T) {
	t.Run("keeps the therapist's wall-clock time across the US spring-forward", func(t *testing.T) {
		series, err := booking.WeeklyOccurrences(mustTime(t, "2026-03-03T17:00:00Z"), "America/Los_Angeles", 0)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{
			"2026-03-03T17:00:00.000Z",
			"2026-03-10T16:00:00.000Z",
			"2026-03-17T16:00:00.000Z",
			"2026-03-24T16:00:00.000Z",
		}
		got := make([]string, len(series))
		for i, s := range series {
			got[i] = formatJS(s)
		}
		if !equalStrings(got, want) {
			t.Fatalf("%v", got)
		}
	})

	t.Run("keeps the therapist's wall-clock time across the UK fall-back", func(t *testing.T) {
		series, err := booking.WeeklyOccurrences(mustTime(t, "2026-10-20T08:00:00Z"), "Europe/London", 0)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{
			"2026-10-20T08:00:00.000Z",
			"2026-10-27T09:00:00.000Z",
			"2026-11-03T09:00:00.000Z",
			"2026-11-10T09:00:00.000Z",
		}
		got := make([]string, len(series))
		for i, s := range series {
			got[i] = formatJS(s)
		}
		if !equalStrings(got, want) {
			t.Fatalf("%v", got)
		}
	})

	t.Run("holds steady in zones without DST, including half-hour offsets", func(t *testing.T) {
		dubai, err := booking.WeeklyOccurrences(mustTime(t, "2026-03-03T05:00:00Z"), "Asia/Dubai", 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range dubai {
			if formatJS(d)[11:] != "05:00:00.000Z" {
				t.Fatal(formatJS(d))
			}
		}
		tehran, err := booking.WeeklyOccurrences(mustTime(t, "2026-03-03T05:30:00Z"), "Asia/Tehran", 0)
		if err != nil {
			t.Fatal(err)
		}
		var dates []string
		for _, d := range tehran {
			iso := formatJS(d)
			if iso[11:] != "05:30:00.000Z" {
				t.Fatal(iso)
			}
			dates = append(dates, iso[:10])
		}
		want := []string{"2026-03-03", "2026-03-10", "2026-03-17", "2026-03-24"}
		if !equalStrings(dates, want) {
			t.Fatalf("%v", dates)
		}
	})

	t.Run("crosses month and year boundaries", func(t *testing.T) {
		series, err := booking.WeeklyOccurrences(mustTime(t, "2026-12-22T09:00:00Z"), "UTC", 0)
		if err != nil {
			t.Fatal(err)
		}
		var dates []string
		for _, d := range series {
			dates = append(dates, formatJS(d)[:10])
		}
		want := []string{"2026-12-22", "2026-12-29", "2027-01-05", "2027-01-12"}
		if !equalStrings(dates, want) {
			t.Fatalf("%v", dates)
		}
	})
}

func TestComputeRecurringSeries(t *testing.T) {
	now := mustTime(t, "2026-03-02T00:00:00Z")
	first := mustTime(t, "2026-03-03T17:00:00Z")

	series := func(t *testing.T, over booking.SlotContext) []booking.RecurringOccurrence {
		t.Helper()
		if over.Rules == nil {
			over.Rules = tueMorning()
		}
		if over.TherapistTimezone == "" {
			over.TherapistTimezone = "America/Los_Angeles"
		}
		if over.Now.IsZero() {
			over.Now = now
		}
		got, err := booking.ComputeRecurringSeries(over, first, 0)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	flags := func(occ []booking.RecurringOccurrence) []bool {
		out := make([]bool, len(occ))
		for i, o := range occ {
			out[i] = o.Available
		}
		return out
	}

	t.Run("reserves four weeks, reaching past the 14-day browsing horizon", func(t *testing.T) {
		result := series(t, booking.SlotContext{})
		if len(result) != 4 {
			t.Fatalf("len %d", len(result))
		}
		for _, o := range result {
			if !o.Available {
				t.Fatal("expected every week available")
			}
		}
		horizon, err := booking.ComputeOpenSlots(booking.SlotContext{
			Rules: tueMorning(), TherapistTimezone: "America/Los_Angeles", Now: now,
		})
		if err != nil {
			t.Fatal(err)
		}
		if hasInstant(horizon, result[3].StartsAt) {
			t.Fatal("week 4 should be outside the browsing horizon")
		}
	})

	t.Run("marks a week the therapist has taken off, without dropping it", func(t *testing.T) {
		result := series(t, booking.SlotContext{
			TimeOff: []booking.TimeOffRange{{StartDate: "2026-03-17", EndDate: "2026-03-17"}},
		})
		want := []bool{true, true, false, true}
		got := flags(result)
		if len(got) != 4 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
			t.Fatalf("%v", got)
		}
		if formatJS(result[2].StartsAt) != "2026-03-17T16:00:00.000Z" {
			t.Fatal(formatJS(result[2].StartsAt))
		}
	})

	t.Run("marks a week already booked by someone else", func(t *testing.T) {
		result := series(t, booking.SlotContext{
			Busy: []booking.BusyInterval{{StartsAt: mustTime(t, "2026-03-10T16:00:00Z"), DurationMin: 50}},
		})
		got := flags(result)
		if len(got) != 4 || !got[0] || got[1] || !got[2] || !got[3] {
			t.Fatalf("%v", got)
		}
	})

	t.Run("marks a week blocked by a hand-entered busy block", func(t *testing.T) {
		result := series(t, booking.SlotContext{
			BusyBlocks: []booking.BusyBlock{{Date: "2026-03-24", StartMinute: 540, EndMinute: 600}},
		})
		got := flags(result)
		if len(got) != 4 || !got[0] || !got[1] || !got[2] || got[3] {
			t.Fatalf("%v", got)
		}
	})

	t.Run("marks the whole series unavailable when the weekday is no longer offered", func(t *testing.T) {
		result := series(t, booking.SlotContext{
			Rules: []booking.AvailabilityRule{{Weekday: 3, StartMinute: 540, EndMinute: 720}},
		})
		for _, o := range result {
			if o.Available {
				t.Fatal("wednesday-only rules should not cover tuesday")
			}
		}
	})
}
