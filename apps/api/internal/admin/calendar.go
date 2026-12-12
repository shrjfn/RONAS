package admin

import (
	"context"
	"github.com/ronas/api/internal/domain/vetting"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// CalendarEventItem is an aggregated calendar item for the unified admin calendar.
type CalendarEventItem struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"` // "booking", "time_off", "busy_block"
	TherapistID uuid.UUID `json:"therapistId"`
	Title       string    `json:"title"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
	Status      string    `json:"status"`
	ClientName  *string   `json:"clientName,omitempty"`
	// Note is the time-off note, if any (the UI builds a localized title).
	Note *string `json:"note,omitempty"`
}

// Calendar booking filters (audit F-41).
const (
	CalendarActive    = "active"    // pending, confirmed, completed
	CalendarCancelled = "cancelled" // every cancelled_* status
	CalendarAll       = "all"
)

// MaxCalendarRange bounds one calendar query.
const MaxCalendarRange = 366 * 24 * time.Hour

var calendarStatuses = map[string][]string{
	CalendarActive:    {"pending", "confirmed", "completed"},
	CalendarCancelled: {"cancelled_by_client", "cancelled_by_therapist", "cancelled_by_admin"},
}

// CalendarEvents returns all events (bookings, time off, busy blocks) across therapists.
// status is CalendarActive, CalendarCancelled, or CalendarAll. Time off is
// listed with the active and all views, never with only cancellations.
func (s *Service) CalendarEvents(ctx context.Context, start, end time.Time, therapistID *uuid.UUID, status string) ([]CalendarEventItem, error) {
	if !end.After(start) || end.Sub(start) > MaxCalendarRange {
		return nil, ErrInvalid
	}
	if status == "" {
		status = CalendarActive
	}
	if _, ok := calendarStatuses[status]; !ok && status != CalendarAll {
		return nil, ErrInvalid
	}
	events := make([]CalendarEventItem, 0)

	// 1. Bookings
	bq := s.db.WithContext(ctx).Table("bookings AS b").
		Joins(`JOIN client_profiles cp ON cp.id = b.client_id`).
		Joins(`JOIN "user" cu ON cu.id = cp.user_id`).
		Where("b.starts_at >= ? AND b.starts_at < ?", start, end)
	if statuses, ok := calendarStatuses[status]; ok {
		bq = bq.Where("b.status IN ?", statuses)
	}
	if therapistID != nil {
		bq = bq.Where("b.therapist_id = ?", *therapistID)
	}

	type bookingRow struct {
		ID          uuid.UUID
		TherapistID uuid.UUID
		ClientName  string
		StartsAt    time.Time
		DurationMin int32
		Status      string
	}
	var bRows []bookingRow
	if err := bq.Select("b.id, b.therapist_id, cu.name AS client_name, b.starts_at, b.duration_min, b.status").
		Order("b.starts_at").Limit(2000).Scan(&bRows).Error; err != nil {
		return nil, s.store("calendar_bookings", err)
	}
	{
		for _, b := range bRows {
			events = append(events, CalendarEventItem{
				ID:          b.ID.String(),
				Type:        "booking",
				TherapistID: b.TherapistID,
				Title:       "Session: " + b.ClientName,
				StartsAt:    b.StartsAt,
				EndsAt:      b.StartsAt.Add(time.Duration(b.DurationMin) * time.Minute),
				Status:      b.Status,
				ClientName:  &b.ClientName,
			})
		}
	}

	// 2. Time Off
	if status == CalendarCancelled {
		sortEvents(events)
		return events, nil
	}
	tq := s.db.WithContext(ctx).Table("time_off AS toff").
		Where("toff.start_date <= ? AND toff.end_date >= ?", end, start)
	if therapistID != nil {
		tq = tq.Where("toff.therapist_id = ?", *therapistID)
	}
	type timeOffRow struct {
		ID          uuid.UUID
		TherapistID uuid.UUID
		StartDate   time.Time
		EndDate     time.Time
		Note        *string
	}
	var tRows []timeOffRow
	if err := tq.Select("toff.id, toff.therapist_id, toff.start_date, toff.end_date, toff.note").Scan(&tRows).Error; err != nil {
		return nil, s.store("calendar_time_off", err)
	}
	{
		for _, t := range tRows {
			title := "Time Off"
			if t.Note != nil && *t.Note != "" {
				title += ": " + *t.Note
			}
			events = append(events, CalendarEventItem{
				ID:          t.ID.String(),
				Type:        "time_off",
				TherapistID: t.TherapistID,
				Title:       title,
				StartsAt:    t.StartDate,
				EndsAt:      t.EndDate.Add(24 * time.Hour),
				Status:      "blocked",
				Note:        t.Note,
			})
		}
	}

	sortEvents(events)
	return events, nil
}

func sortEvents(events []CalendarEventItem) {
	sort.SliceStable(events, func(i, j int) bool { return events[i].StartsAt.Before(events[j].StartsAt) })
}

// ClientAssignmentItem represents client to therapist pairing.
type ClientAssignmentItem struct {
	ClientID            uuid.UUID  `json:"clientId"`
	UserID              uuid.UUID  `json:"userId"`
	ClientName          string     `json:"clientName"`
	ClientEmail         string     `json:"clientEmail"`
	SelectedTherapistID *uuid.UUID `json:"selectedTherapistId,omitempty"`
	TherapistName       *string    `json:"therapistName,omitempty"`
	TherapistEmail      *string    `json:"therapistEmail,omitempty"`
	TotalSessions       int64      `json:"totalSessions"`
	LastSessionDate     *time.Time `json:"lastSessionDate,omitempty"`
}

// AssignmentFilter filters assignments.
type AssignmentFilter struct {
	Query       string
	TherapistID *uuid.UUID
	Unassigned  bool
	Page        int
	Limit       int
}

// ListAssignments returns client pairings with their assigned therapists.
func (s *Service) ListAssignments(ctx context.Context, f AssignmentFilter) ([]ClientAssignmentItem, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Limit < 1 || f.Limit > 100 {
		f.Limit = 25
	}
	offset := (f.Page - 1) * f.Limit

	q := s.db.WithContext(ctx).Table("client_profiles AS cp").
		Joins(`JOIN "user" cu ON cu.id = cp.user_id`).
		Joins(`LEFT JOIN therapist_profiles tp ON tp.id = cp.selected_therapist_id`).
		Joins(`LEFT JOIN "user" tu ON tu.id = tp.user_id`)

	if f.Unassigned {
		q = q.Where("cp.selected_therapist_id IS NULL")
	} else if f.TherapistID != nil {
		q = q.Where("cp.selected_therapist_id = ?", *f.TherapistID)
	}

	if f.Query != "" {
		pattern := "%" + strings.TrimSpace(f.Query) + "%"
		q = q.Where("cu.name ILIKE ? OR cu.email ILIKE ? OR tu.name ILIKE ?", pattern, pattern, pattern)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, s.store("list_assignments_count", err)
	}

	type rawRow struct {
		ClientID            uuid.UUID
		UserID              uuid.UUID
		ClientName          string
		ClientEmail         string
		SelectedTherapistID *uuid.UUID
		TherapistName       *string
		TherapistEmail      *string
		TotalSessions       int64
		LastSessionDate     *time.Time
	}
	var rows []rawRow

	err := q.Select(`
		cp.id AS client_id, cu.id AS user_id, cu.name AS client_name, cu.email AS client_email,
		cp.selected_therapist_id, tu.name AS therapist_name, tu.email AS therapist_email,
		COALESCE((SELECT COUNT(*) FROM bookings b WHERE b.client_id = cp.id), 0) AS total_sessions,
		(SELECT MAX(starts_at) FROM bookings b WHERE b.client_id = cp.id) AS last_session_date
	`).
		Order("cu.name ASC").
		Limit(f.Limit).
		Offset(offset).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, s.store("list_assignments_scan", err)
	}

	items := make([]ClientAssignmentItem, len(rows))
	for i, r := range rows {
		items[i] = ClientAssignmentItem(r)
	}
	return items, total, nil
}

// AssignClient sets or updates the selected therapist for a client.
func (s *Service) AssignClient(ctx context.Context, clientID, therapistID uuid.UUID) error {
	// Only an approved therapist, and a client's progress sharing does not
	// follow them to someone they did not choose.
	var tp model.TherapistProfile
	if err := s.db.WithContext(ctx).Where("id = ? AND vetting_status = ?", therapistID, vetting.StatusApproved).Take(&tp).Error; err != nil {
		return ErrNotFound
	}

	res := s.db.WithContext(ctx).Model(&model.ClientProfile{}).
		Where("id = ?", clientID).
		Updates(map[string]any{
			"selected_therapist_id": therapistID,
			"share_progress_with_therapist": gorm.Expr(
				"CASE WHEN selected_therapist_id = ? THEN share_progress_with_therapist ELSE false END", therapistID),
			"updated_at": s.now(),
		})
	if res.Error != nil {
		return s.store("assign_client", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// Manage Availability & Blocks
func (s *Service) SetTherapistAvailability(ctx context.Context, therapistID uuid.UUID, windows []model.Availability) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("therapist_id = ?", therapistID).Delete(&model.Availability{}).Error; err != nil {
			return err
		}
		for i := range windows {
			windows[i].ID = uuid.New()
			windows[i].TherapistID = therapistID
			if err := tx.Create(&windows[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
