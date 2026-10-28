// Package booking holds timezone-native scheduling rules.
// It does not import Gin, GORM, or Stripe.
//
// Recurring dates advance by local calendar weeks. Never add 7 * 24 * time.Hour.
package booking

import (
	"fmt"
	"sort"
	"time"
	_ "time/tzdata"
)

const (
	// SessionDurationMin is the bookable session length.
	SessionDurationMin = 50
	slotStepMin        = 60
	// MaxWindowsPerDay is the most weekly windows a therapist may set on one weekday.
	MaxWindowsPerDay = 4
	// BookingHorizonDays is how many local days ahead open slots are listed, inclusive of today.
	BookingHorizonDays = 14
	// MinLeadTime is the shortest notice for a new booking.
	MinLeadTime = 2 * time.Hour
	// RecurringWeeks is how many local weeks a monthly plan reserves.
	RecurringWeeks = 4
)

// AvailabilityRule is one weekly window in the therapist's zone.
// Weekday is 0 = Sunday … 6 = Saturday. Minutes are from local midnight.
type AvailabilityRule struct {
	Weekday     int
	StartMinute int
	EndMinute   int
}

// BusyInterval is an existing booking stored as a UTC instant.
type BusyInterval struct {
	StartsAt    time.Time
	DurationMin int
}

// TimeOffRange is an inclusive local date range ("yyyy-MM-dd").
type TimeOffRange struct {
	StartDate string
	EndDate   string
}

// BusyBlock is one local date plus wall-clock minutes the therapist marked taken.
type BusyBlock struct {
	Date        string
	StartMinute int
	EndMinute   int
}

// SlotContext is the input to open-slot and recurring calculations.
// A zero Now means time.Now, matching the TypeScript default.
type SlotContext struct {
	Rules             []AvailabilityRule
	TherapistTimezone string
	Busy              []BusyInterval
	TimeOff           []TimeOffRange
	BusyBlocks        []BusyBlock
	Now               time.Time
}

type localDate struct {
	y int
	m int
	d int
}

func (d localDate) iso() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.y, d.m, d.d)
}

func parseISODate(iso string) (localDate, error) {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return localDate{}, err
	}
	y, m, d := t.Date()
	return localDate{y: y, m: int(m), d: d}, nil
}

func loadZone(timezone string) (*time.Location, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, fmt.Errorf("timezone %q: %w", timezone, err)
	}
	return loc, nil
}

func localToday(now time.Time, loc *time.Location) localDate {
	y, m, d := now.In(loc).Date()
	return localDate{y: y, m: int(m), d: d}
}

// addCalendarDays is pure calendar arithmetic in UTC so month and year
// rollover does not depend on a zone offset.
func addCalendarDays(date localDate, days int) localDate {
	t := time.Date(date.y, time.Month(date.m), date.d+days, 0, 0, 0, 0, time.UTC)
	y, m, d := t.Date()
	return localDate{y: y, m: int(m), d: d}
}

func weekdayOf(date localDate) int {
	return int(time.Date(date.y, time.Month(date.m), date.d, 0, 0, 0, 0, time.UTC).Weekday())
}

func isTimeOff(iso string, ranges []TimeOffRange) bool {
	for _, r := range ranges {
		if iso >= r.StartDate && iso <= r.EndDate {
			return true
		}
	}
	return false
}

// TodayInZone is today's local calendar date ("yyyy-MM-dd") in timezone.
func TodayInZone(timezone string, now time.Time) (string, error) {
	loc, err := loadZone(timezone)
	if err != nil {
		return "", err
	}
	if now.IsZero() {
		now = time.Now()
	}
	return localToday(now, loc).iso(), nil
}

// AddDaysToISODate shifts a "yyyy-MM-dd" calendar date by whole days.
func AddDaysToISODate(iso string, days int) (string, error) {
	date, err := parseISODate(iso)
	if err != nil {
		return "", err
	}
	return addCalendarDays(date, days).iso(), nil
}

// localMinuteToUTC converts wall-clock minutes on a local date to UTC.
// The location resolves the offset for that date, which is what keeps DST stable.
func localMinuteToUTC(date localDate, minute int, loc *time.Location) time.Time {
	hh := minute / 60
	mm := minute % 60
	return time.Date(date.y, time.Month(date.m), date.d, hh, mm, 0, 0, loc).UTC()
}

// BusyBlockToUTCInterval is the UTC span of a hand-entered busy block.
// Slot filtering itself stays in local minutes; this is only for comparing
// the block with bookings stored as instants.
func BusyBlockToUTCInterval(block BusyBlock, timezone string) (start, end time.Time, err error) {
	loc, err := loadZone(timezone)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	date, err := parseISODate(block.Date)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	return localMinuteToUTC(date, block.StartMinute, loc), localMinuteToUTC(date, block.EndMinute, loc), nil
}

func overlaps(aStart time.Time, aMin int, bStart time.Time, bMin int) bool {
	aEnd := aStart.Add(time.Duration(aMin) * time.Minute)
	bEnd := bStart.Add(time.Duration(bMin) * time.Minute)
	return aStart.Before(bEnd) && bStart.Before(aEnd)
}

func slotsOnLocalDate(date localDate, opts SlotContext, earliest time.Time, loc *time.Location) []time.Time {
	iso := date.iso()
	if isTimeOff(iso, opts.TimeOff) {
		return nil
	}
	var blocked []BusyBlock
	for _, b := range opts.BusyBlocks {
		if b.Date == iso {
			blocked = append(blocked, b)
		}
	}
	weekday := weekdayOf(date)
	var slots []time.Time
	for _, rule := range opts.Rules {
		if rule.Weekday != weekday {
			continue
		}
		for minute := rule.StartMinute; minute+SessionDurationMin <= rule.EndMinute; minute += slotStepMin {
			slotEnd := minute + SessionDurationMin
			hit := false
			for _, b := range blocked {
				if minute < b.EndMinute && b.StartMinute < slotEnd {
					hit = true
					break
				}
			}
			if hit {
				continue
			}
			start := localMinuteToUTC(date, minute, loc)
			if start.Before(earliest) {
				continue
			}
			taken := false
			for _, b := range opts.Busy {
				if overlaps(start, SessionDurationMin, b.StartsAt, b.DurationMin) {
					taken = true
					break
				}
			}
			if !taken {
				slots = append(slots, start)
			}
		}
	}
	return slots
}

func resolveNow(now time.Time) time.Time {
	if now.IsZero() {
		return time.Now()
	}
	return now
}

// ComputeOpenSlots expands weekly availability into bookable UTC instants
// over the horizon, excluding time off, busy blocks, existing bookings,
// and slots inside the lead time.
func ComputeOpenSlots(opts SlotContext) ([]time.Time, error) {
	loc, err := loadZone(opts.TherapistTimezone)
	if err != nil {
		return nil, err
	}
	now := resolveNow(opts.Now)
	earliest := now.Add(MinLeadTime)
	today := localToday(now, loc)
	slots := []time.Time{}
	for offset := 0; offset <= BookingHorizonDays; offset++ {
		slots = append(slots, slotsOnLocalDate(addCalendarDays(today, offset), opts, earliest, loc)...)
	}
	sort.Slice(slots, func(i, j int) bool {
		return slots[i].Before(slots[j])
	})
	return slots, nil
}

func localPartsOf(instant time.Time, loc *time.Location) (localDate, int) {
	local := instant.In(loc)
	y, m, d := local.Date()
	hh, mm, _ := local.Clock()
	return localDate{y: y, m: int(m), d: d}, hh*60 + mm
}

// WeeklyOccurrences returns the same local weekday and wall-clock minute as
// firstStartsAt, for weeks consecutive weeks. The step is local calendar
// +7 days, not a fixed 604800000 ms instant offset.
func WeeklyOccurrences(firstStartsAt time.Time, timezone string, weeks int) ([]time.Time, error) {
	loc, err := loadZone(timezone)
	if err != nil {
		return nil, err
	}
	if weeks <= 0 {
		weeks = RecurringWeeks
	}
	date, minute := localPartsOf(firstStartsAt, loc)
	out := make([]time.Time, 0, weeks)
	for week := 0; week < weeks; week++ {
		out = append(out, localMinuteToUTC(addCalendarDays(date, week*7), minute, loc))
	}
	return out, nil
}

// RecurringOccurrence is one weekly instant and whether it is still bookable.
type RecurringOccurrence struct {
	StartsAt  time.Time
	Available bool
}

// ComputeRecurringSeries checks each local week against availability, time off,
// busy blocks, and existing bookings. Weeks that do not hold are reported.
func ComputeRecurringSeries(opts SlotContext, firstStartsAt time.Time, weeks int) ([]RecurringOccurrence, error) {
	loc, err := loadZone(opts.TherapistTimezone)
	if err != nil {
		return nil, err
	}
	now := resolveNow(opts.Now)
	earliest := now.Add(MinLeadTime)
	occurrences, err := WeeklyOccurrences(firstStartsAt, opts.TherapistTimezone, weeks)
	if err != nil {
		return nil, err
	}
	out := make([]RecurringOccurrence, 0, len(occurrences))
	for _, startsAt := range occurrences {
		date, _ := localPartsOf(startsAt, loc)
		open := slotsOnLocalDate(date, opts, earliest, loc)
		available := false
		for _, s := range open {
			if s.Equal(startsAt) {
				available = true
				break
			}
		}
		out = append(out, RecurringOccurrence{StartsAt: startsAt, Available: available})
	}
	return out, nil
}
