package bookings

import (
	"context"
	"regexp"
	"sort"
	"time"

	"github.com/google/uuid"
	domain "github.com/ronas/api/internal/domain/booking"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/validate"
	"gorm.io/gorm"
)

const (
	maxTimeOffRanges      = 40
	maxBusyBlocks         = 200
	maxBusyBlockDaysAhead = 365
	maxNoteLength         = 80
	maxMinute             = 24 * 60
	maxWindows            = domain.MaxWindowsPerDay * 7
)

var isoDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// Window is one weekly availability window in the therapist's zone.
type Window struct {
	Weekday     int `json:"weekday"`
	StartMinute int `json:"startMinute"`
	EndMinute   int `json:"endMinute"`
}

// TimeOffView is one time-off range as the editor lists it.
type TimeOffView struct {
	ID        string  `json:"id"`
	StartDate string  `json:"startDate"`
	EndDate   string  `json:"endDate"`
	Note      *string `json:"note"`
}

// BusyBlockView is one hand-entered busy block as the editor lists it.
type BusyBlockView struct {
	ID          string  `json:"id"`
	Date        string  `json:"date"`
	StartMinute int     `json:"startMinute"`
	EndMinute   int     `json:"endMinute"`
	Reason      string  `json:"reason"`
	Note        *string `json:"note"`
}

type timeOffRow struct {
	ID        uuid.UUID
	StartDate string
	EndDate   string
	Note      *string
}

type busyBlockFullRow struct {
	ID          uuid.UUID
	Date        string
	StartMinute int
	EndMinute   int
	Reason      string
	Note        *string
}

// AvailabilityView is GET /therapist/availability.
type AvailabilityView struct {
	Timezone                string          `json:"timezone"`
	CancellationWindowHours int32           `json:"cancellationWindowHours"`
	Windows                 []Window        `json:"windows"`
	TimeOff                 []TimeOffView   `json:"timeOff"`
	BusyBlocks              []BusyBlockView `json:"busyBlocks"`
}

// Availability returns the therapist's own windows, time off, and busy blocks.
// Busy blocks are listed from today on in the therapist's zone.
func (s *Service) Availability(ctx context.Context, userID uuid.UUID) (AvailabilityView, error) {
	t, err := s.therapistByUser(ctx, userID)
	if err != nil {
		return AvailabilityView{}, err
	}
	today, err := domain.TodayInZone(t.Timezone, s.now())
	if err != nil {
		return AvailabilityView{}, s.store("availability_zone", err)
	}
	var rules []model.Availability
	if err := s.db.WithContext(ctx).Where("therapist_id = ?", t.ID).
		Order("weekday ASC, start_minute ASC").Find(&rules).Error; err != nil {
		return AvailabilityView{}, s.store("availability_read", err)
	}
	var off []timeOffRow
	if err := s.db.WithContext(ctx).Raw(
		`SELECT id, to_char(start_date, 'YYYY-MM-DD') AS start_date, to_char(end_date, 'YYYY-MM-DD') AS end_date, note
		 FROM time_off WHERE therapist_id = ? ORDER BY start_date ASC, created_at ASC`, t.ID).Scan(&off).Error; err != nil {
		return AvailabilityView{}, s.store("time_off_read", err)
	}
	var blocks []busyBlockFullRow
	if err := s.db.WithContext(ctx).Raw(
		`SELECT id, to_char(date, 'YYYY-MM-DD') AS date, start_minute, end_minute, reason, note
		 FROM busy_blocks WHERE therapist_id = ? AND date >= ?::date ORDER BY date ASC, start_minute ASC`,
		t.ID, today).Scan(&blocks).Error; err != nil {
		return AvailabilityView{}, s.store("busy_blocks_read", err)
	}

	view := AvailabilityView{
		Timezone: t.Timezone, CancellationWindowHours: t.CancellationWindowHours,
		Windows: []Window{}, TimeOff: []TimeOffView{}, BusyBlocks: []BusyBlockView{},
	}
	for _, r := range rules {
		view.Windows = append(view.Windows, Window{Weekday: int(r.Weekday), StartMinute: int(r.StartMinute), EndMinute: int(r.EndMinute)})
	}
	for _, r := range off {
		view.TimeOff = append(view.TimeOff, TimeOffView{ID: r.ID.String(), StartDate: r.StartDate, EndDate: r.EndDate, Note: r.Note})
	}
	for _, b := range blocks {
		view.BusyBlocks = append(view.BusyBlocks, BusyBlockView{
			ID: b.ID.String(), Date: b.Date, StartMinute: b.StartMinute, EndMinute: b.EndMinute, Reason: b.Reason, Note: b.Note,
		})
	}
	return view, nil
}

// validWindows is the saveAvailability schema: minutes 0 to 1440, start before
// end, at most 4 per weekday and 28 in all, and no two overlapping on a weekday.
// Touching windows (one ends where the next starts) are allowed.
func validWindows(windows []Window) bool {
	if windows == nil || len(windows) > maxWindows {
		return false
	}
	byDay := map[int][]Window{}
	for _, w := range windows {
		if w.Weekday < 0 || w.Weekday > 6 ||
			w.StartMinute < 0 || w.StartMinute > maxMinute ||
			w.EndMinute < 0 || w.EndMinute > maxMinute ||
			w.StartMinute >= w.EndMinute {
			return false
		}
		byDay[w.Weekday] = append(byDay[w.Weekday], w)
	}
	for _, day := range byDay {
		if len(day) > domain.MaxWindowsPerDay {
			return false
		}
		sort.Slice(day, func(i, j int) bool { return day[i].StartMinute < day[j].StartMinute })
		for i := 1; i < len(day); i++ {
			if day[i].StartMinute < day[i-1].EndMinute {
				return false
			}
		}
	}
	return true
}

// SaveAvailability replaces the whole weekly set. Existing bookings are not
// touched: availability only shapes future open slots.
func (s *Service) SaveAvailability(ctx context.Context, userID uuid.UUID, windows []Window) error {
	if !validWindows(windows) {
		return ErrInvalid
	}
	t, err := s.therapistByUser(ctx, userID)
	if err != nil {
		return err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lock(tx, "therapist", t.ID); err != nil {
			return err
		}
		if err := tx.Where("therapist_id = ?", t.ID).Delete(&model.Availability{}).Error; err != nil {
			return err
		}
		if len(windows) == 0 {
			return nil
		}
		rows := make([]model.Availability, len(windows))
		for i, w := range windows {
			rows[i] = model.Availability{
				ID: uuid.New(), TherapistID: t.ID, Weekday: int32(w.Weekday),
				StartMinute: int32(w.StartMinute), EndMinute: int32(w.EndMinute),
			}
		}
		return tx.Create(&rows).Error
	})
	if err != nil {
		return s.store("availability_save", err)
	}
	return nil
}

func parseDate(raw string) (string, bool) {
	if !isoDate.MatchString(raw) {
		return "", false
	}
	if _, err := time.Parse("2006-01-02", raw); err != nil {
		return "", false
	}
	return raw, true
}

func cleanNote(note *string) (*string, bool) {
	if note == nil {
		return nil, true
	}
	trimmed := validate.Trim(*note)
	if !validate.Len(trimmed, 0, maxNoteLength) {
		return nil, false
	}
	if trimmed == "" {
		return nil, true
	}
	return &trimmed, true
}

// AddTimeOff blocks an inclusive range of local calendar dates. Bookings
// already inside the range stay booked. The cap is 40 ranges.
func (s *Service) AddTimeOff(ctx context.Context, userID uuid.UUID, startDate, endDate string, note *string) error {
	start, ok1 := parseDate(startDate)
	end, ok2 := parseDate(endDate)
	clean, ok3 := cleanNote(note)
	if !ok1 || !ok2 || !ok3 || start > end {
		return ErrInvalid
	}
	t, err := s.therapistByUser(ctx, userID)
	if err != nil {
		return err
	}
	var capped bool
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lock(tx, "therapist", t.ID); err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&model.TimeOff{}).Where("therapist_id = ?", t.ID).Count(&n).Error; err != nil {
			return err
		}
		if n >= maxTimeOffRanges {
			capped = true
			return nil
		}
		return tx.Exec(
			`INSERT INTO time_off (id, therapist_id, start_date, end_date, note, created_at)
			 VALUES (?, ?, ?::date, ?::date, ?, ?)`,
			uuid.New(), t.ID, start, end, clean, s.now()).Error
	})
	if err != nil {
		return s.store("time_off_add", err)
	}
	if capped {
		return ErrTooMany
	}
	return nil
}

// RemoveTimeOff deletes one of the therapist's own ranges. An id that is
// absent or belongs to someone else is a no-op that still succeeds.
func (s *Service) RemoveTimeOff(ctx context.Context, userID uuid.UUID, id string) error {
	rowID, err := uuid.Parse(id)
	if err != nil {
		return ErrInvalid
	}
	t, err := s.therapistByUser(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Where("id = ? AND therapist_id = ?", rowID, t.ID).
		Delete(&model.TimeOff{}).Error; err != nil {
		return s.store("time_off_remove", err)
	}
	return nil
}

// BusyBlockInput is POST /therapist/busy-blocks.
type BusyBlockInput struct {
	Date        string
	StartMinute int
	EndMinute   int
	Reason      string
	Note        *string
}

var busyReasons = []string{"own_client", "other_clinic", "other"}

// AddBusyBlock marks a stretch of one local day as taken. It returns how many
// pending or confirmed sessions overlap the block. Those sessions are not
// cancelled: the therapist does that deliberately.
func (s *Service) AddBusyBlock(ctx context.Context, userID uuid.UUID, in BusyBlockInput) (int, error) {
	date, ok := parseDate(in.Date)
	note, okNote := cleanNote(in.Note)
	if in.Reason == "" {
		in.Reason = "other"
	}
	if !ok || !okNote || !validate.OneOf(in.Reason, busyReasons) ||
		in.StartMinute < 0 || in.StartMinute > maxMinute ||
		in.EndMinute < 0 || in.EndMinute > maxMinute || in.StartMinute >= in.EndMinute {
		return 0, ErrInvalid
	}
	t, err := s.therapistByUser(ctx, userID)
	if err != nil {
		return 0, err
	}
	// Bounds are judged in the therapist's own zone: "today" for someone in
	// Tehran is not "today" on the server. ISO dates order lexicographically.
	today, err := domain.TodayInZone(t.Timezone, s.now())
	if err != nil {
		return 0, s.store("busy_zone", err)
	}
	if date < today {
		return 0, ErrPast
	}
	horizon, err := domain.AddDaysToISODate(today, maxBusyBlockDaysAhead)
	if err != nil {
		return 0, s.store("busy_horizon", err)
	}
	if date > horizon {
		return 0, ErrTooFar
	}

	var verdict error
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lock(tx, "therapist", t.ID); err != nil {
			return err
		}
		var existing []busyBlockRow
		if err := tx.Raw(
			`SELECT to_char(date, 'YYYY-MM-DD') AS date, start_minute, end_minute
			 FROM busy_blocks WHERE therapist_id = ? AND date >= ?::date`, t.ID, today).Scan(&existing).Error; err != nil {
			return err
		}
		if len(existing) >= maxBusyBlocks {
			verdict = ErrTooMany
			return nil
		}
		for _, b := range existing {
			if b.Date == date && in.StartMinute < b.EndMinute && b.StartMinute < in.EndMinute {
				verdict = ErrOverlap
				return nil
			}
		}
		return tx.Exec(
			`INSERT INTO busy_blocks (id, therapist_id, date, start_minute, end_minute, reason, note, created_at)
			 VALUES (?, ?, ?::date, ?, ?, ?, ?, ?)`,
			uuid.New(), t.ID, date, in.StartMinute, in.EndMinute, in.Reason, note, s.now()).Error
	})
	if err != nil {
		return 0, s.store("busy_add", err)
	}
	if verdict != nil {
		return 0, verdict
	}

	start, end, err := domain.BusyBlockToUTCInterval(
		domain.BusyBlock{Date: date, StartMinute: in.StartMinute, EndMinute: in.EndMinute}, t.Timezone)
	if err != nil {
		return 0, s.store("busy_interval", err)
	}
	// A session can start up to a day before the block and still run into it.
	var nearby []model.Booking
	if err := s.db.WithContext(ctx).Select("starts_at", "duration_min").
		Where("therapist_id = ? AND status IN ? AND starts_at >= ? AND starts_at < ?", t.ID,
			[]string{statusPending, statusConfirmed}, start.Add(-24*time.Hour), end).
		Find(&nearby).Error; err != nil {
		return 0, s.store("busy_overlap_count", err)
	}
	inside := 0
	for _, b := range nearby {
		if b.StartsAt.Add(time.Duration(b.DurationMin) * time.Minute).After(start) {
			inside++
		}
	}
	return inside, nil
}

// RemoveBusyBlock deletes one of the therapist's own blocks. An absent or
// foreign id is a no-op that still succeeds.
func (s *Service) RemoveBusyBlock(ctx context.Context, userID uuid.UUID, id string) error {
	rowID, err := uuid.Parse(id)
	if err != nil {
		return ErrInvalid
	}
	t, err := s.therapistByUser(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Where("id = ? AND therapist_id = ?", rowID, t.ID).
		Delete(&model.BusyBlock{}).Error; err != nil {
		return s.store("busy_remove", err)
	}
	return nil
}

// SaveTimezone changes the zone the weekly windows are read in. The windows
// are wall-clock, so they follow the new zone; booked instants do not move.
func (s *Service) SaveTimezone(ctx context.Context, userID uuid.UUID, timezone string) error {
	if !validate.Timezone(timezone) {
		return ErrInvalid
	}
	t, err := s.therapistByUser(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Model(&model.TherapistProfile{}).Where("id = ?", t.ID).
		Updates(map[string]any{"timezone": timezone, "updated_at": s.now()}).Error; err != nil {
		return s.store("timezone_save", err)
	}
	return nil
}

// SaveCancellationPolicy sets the late-cancel window, 0 to 168 hours.
func (s *Service) SaveCancellationPolicy(ctx context.Context, userID uuid.UUID, windowHours int) error {
	if windowHours < 0 || windowHours > domain.MaxCancellationWindowHours {
		return ErrInvalid
	}
	t, err := s.therapistByUser(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Model(&model.TherapistProfile{}).Where("id = ?", t.ID).
		Updates(map[string]any{"cancellation_window_hours": windowHours, "updated_at": s.now()}).Error; err != nil {
		return s.store("policy_save", err)
	}
	return nil
}
