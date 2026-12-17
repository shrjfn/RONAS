package bookings

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	domain "github.com/ronas/api/internal/domain/booking"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

type dateRangeRow struct {
	StartDate string
	EndDate   string
}

type busyBlockRow struct {
	Date        string
	StartMinute int
	EndMinute   int
}

// loadScheduling gathers every fact that shapes a therapist's open time:
// weekly windows, active bookings from a day ago, time off, and busy blocks
// from today on. The slot and recurring math both read this one context.
func loadScheduling(ctx context.Context, db *gorm.DB, therapist model.TherapistProfile, now time.Time) (domain.SlotContext, error) {
	today, err := domain.TodayInZone(therapist.Timezone, now)
	if err != nil {
		return domain.SlotContext{}, err
	}
	var rules []model.Availability
	if err := db.WithContext(ctx).Where("therapist_id = ?", therapist.ID).Find(&rules).Error; err != nil {
		return domain.SlotContext{}, err
	}
	var booked []model.Booking
	if err := db.WithContext(ctx).Select("starts_at", "duration_min").
		Where("therapist_id = ? AND status IN ? AND starts_at >= ?", therapist.ID,
			[]string{statusPending, statusConfirmed}, now.Add(-24*time.Hour)).
		Find(&booked).Error; err != nil {
		return domain.SlotContext{}, err
	}
	var off []dateRangeRow
	if err := db.WithContext(ctx).Raw(
		`SELECT to_char(start_date, 'YYYY-MM-DD') AS start_date, to_char(end_date, 'YYYY-MM-DD') AS end_date
		 FROM time_off WHERE therapist_id = ?`, therapist.ID).Scan(&off).Error; err != nil {
		return domain.SlotContext{}, err
	}
	var blocks []busyBlockRow
	if err := db.WithContext(ctx).Raw(
		`SELECT to_char(date, 'YYYY-MM-DD') AS date, start_minute, end_minute
		 FROM busy_blocks WHERE therapist_id = ? AND date >= ?::date`, therapist.ID, today).Scan(&blocks).Error; err != nil {
		return domain.SlotContext{}, err
	}

	out := domain.SlotContext{TherapistTimezone: therapist.Timezone, Now: now}
	for _, r := range rules {
		out.Rules = append(out.Rules, domain.AvailabilityRule{
			Weekday: int(r.Weekday), StartMinute: int(r.StartMinute), EndMinute: int(r.EndMinute),
		})
	}
	for _, b := range booked {
		out.Busy = append(out.Busy, domain.BusyInterval{StartsAt: b.StartsAt, DurationMin: int(b.DurationMin)})
	}
	for _, r := range off {
		out.TimeOff = append(out.TimeOff, domain.TimeOffRange{StartDate: r.StartDate, EndDate: r.EndDate})
	}
	for _, b := range blocks {
		out.BusyBlocks = append(out.BusyBlocks, domain.BusyBlock{Date: b.Date, StartMinute: b.StartMinute, EndMinute: b.EndMinute})
	}
	return out, nil
}

// openSlots is the recomputed set the client's pick must belong to.
func (s *Service) openSlots(ctx context.Context, db *gorm.DB, therapist model.TherapistProfile, now time.Time) ([]time.Time, error) {
	sc, err := loadScheduling(ctx, db, therapist, now)
	if err != nil {
		return nil, s.store("slots_load", err)
	}
	slots, err := domain.ComputeOpenSlots(sc)
	if err != nil {
		return nil, s.store("slots_compute", err)
	}
	return slots, nil
}

// HasOpenTime reports whether a client could book this therapist now: at least
// one open slot in the same window GET /therapists/{id}/slots lists. The
// matches list uses it to offer therapists outside a client's match.
func (s *Service) HasOpenTime(ctx context.Context, therapist model.TherapistProfile) (bool, error) {
	slots, err := s.openSlots(ctx, s.db, therapist, s.now())
	if err != nil {
		return false, err
	}
	return len(slots) > 0, nil
}

func containsInstant(slots []time.Time, ms int64) (time.Time, bool) {
	for _, slot := range slots {
		if slot.UnixMilli() == ms {
			return slot.UTC(), true
		}
	}
	return time.Time{}, false
}

// BookableTherapist is the therapist block on the slots response.
type BookableTherapist struct {
	ID                      string  `json:"id"`
	Name                    string  `json:"name"`
	NameFa                  *string `json:"nameFa"`
	Headline                *string `json:"headline"`
	Timezone                string  `json:"timezone"`
	SessionPriceCents       int32   `json:"sessionPriceCents"`
	Currency                string  `json:"currency"`
	CancellationWindowHours int32   `json:"cancellationWindowHours"`
}

// SlotsResult is GET /therapists/{id}/slots.
type SlotsResult struct {
	StartsAtMs []int64
	Therapist  BookableTherapist
}

func (s *Service) bookable(ctx context.Context, id string) (model.TherapistProfile, BookableTherapist, error) {
	tid, err := uuid.Parse(id)
	if err != nil {
		return model.TherapistProfile{}, BookableTherapist{}, ErrNotFound
	}
	t, err := s.approvedTherapist(ctx, tid)
	if err != nil {
		return model.TherapistProfile{}, BookableTherapist{}, err
	}
	var user model.User
	if err := s.db.WithContext(ctx).Select("name").Where("id = ?", t.UserID).Take(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.TherapistProfile{}, BookableTherapist{}, ErrNotFound
		}
		return model.TherapistProfile{}, BookableTherapist{}, s.store("bookable_user", err)
	}
	sessionPrice := t.SessionPriceCents
	var singlePlan model.PricingPlan
	if err := s.db.WithContext(ctx).Where("type = ? AND active = ?", "session", true).Order("created_at desc").Take(&singlePlan).Error; err == nil && singlePlan.PriceCents > 0 {
		sessionPrice = singlePlan.PriceCents
	} else if sessionPrice <= 0 {
		sessionPrice = int32(payments.ListSessionPriceCents)
	}
	return t, BookableTherapist{
		ID: t.ID.String(), Name: user.Name, NameFa: t.NameFa, Headline: t.Headline, Timezone: t.Timezone,
		SessionPriceCents: sessionPrice, Currency: t.Currency, CancellationWindowHours: t.CancellationWindowHours,
	}, nil
}

// OpenSlots lists the instants a client may book with an approved therapist.
func (s *Service) OpenSlots(ctx context.Context, therapistID string) (SlotsResult, error) {
	t, view, err := s.bookable(ctx, therapistID)
	if err != nil {
		return SlotsResult{}, err
	}
	slots, err := s.openSlots(ctx, s.db, t, s.now())
	if err != nil {
		return SlotsResult{}, err
	}
	ms := make([]int64, len(slots))
	for i, slot := range slots {
		ms[i] = slot.UnixMilli()
	}
	return SlotsResult{StartsAtMs: ms, Therapist: view}, nil
}

// Occurrence is one weekly instant of a recurring series.
type Occurrence struct {
	StartsAtMs int64 `json:"startsAtMs"`
	Available  bool  `json:"available"`
}

// RecurringBySlot is the series every current open slot would reserve, keyed by
// the slot's epoch milliseconds. Facts are loaded once; each series is pure.
func (s *Service) RecurringBySlot(ctx context.Context, therapistID string) (map[string][]Occurrence, error) {
	t, _, err := s.bookable(ctx, therapistID)
	if err != nil {
		return nil, err
	}
	sc, err := loadScheduling(ctx, s.db, t, s.now())
	if err != nil {
		return nil, s.store("recurring_load", err)
	}
	slots, err := domain.ComputeOpenSlots(sc)
	if err != nil {
		return nil, s.store("recurring_slots", err)
	}
	out := make(map[string][]Occurrence, len(slots))
	for _, slot := range slots {
		series, err := domain.ComputeRecurringSeries(sc, slot, domain.RecurringWeeks)
		if err != nil {
			return nil, s.store("recurring_series", err)
		}
		out[strconv.FormatInt(slot.UnixMilli(), 10)] = occurrences(series)
	}
	return out, nil
}

// RecurringSeries is the series anchored at one instant.
func (s *Service) RecurringSeries(ctx context.Context, therapistID string, startsAtMs int64) ([]Occurrence, error) {
	if startsAtMs <= 0 {
		return nil, ErrInvalid
	}
	t, _, err := s.bookable(ctx, therapistID)
	if err != nil {
		return nil, err
	}
	sc, err := loadScheduling(ctx, s.db, t, s.now())
	if err != nil {
		return nil, s.store("recurring_load", err)
	}
	series, err := domain.ComputeRecurringSeries(sc, time.UnixMilli(startsAtMs).UTC(), domain.RecurringWeeks)
	if err != nil {
		return nil, s.store("recurring_series", err)
	}
	return occurrences(series), nil
}

func occurrences(series []domain.RecurringOccurrence) []Occurrence {
	out := make([]Occurrence, len(series))
	for i, o := range series {
		out[i] = Occurrence{StartsAtMs: o.StartsAt.UnixMilli(), Available: o.Available}
	}
	return out
}
