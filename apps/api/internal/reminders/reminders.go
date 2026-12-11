// Package reminders is the scheduled job behind GET /api/cron/reminders: the
// 24h and 1h session reminders, then the auto-subscription sweep.
//
// A reminder goes to both people on a confirmed booking: an email, and a text
// to anyone with a phone on file. It carries a time in the recipient's own zone
// and a link, so no name and no health context. Each booking gets each reminder
// at most once. The send is claimed in the database first (the sent-at column is
// set only where it is still empty), so two overlapping runs, or a retry after a
// timeout, cannot send a second copy. If a send then fails the reminder is not
// retried; delivery failures surface in the provider dashboards.
package reminders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/email"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/notify"
	"gorm.io/gorm"
)

// Sweep runs the auto-subscription sweep and reports how many plans it
// activated. main binds it to payments.Service.SweepAutoSubscriptions.
type Sweep func(ctx context.Context, now time.Time) (activated int, err error)

// ErrStore is a database failure. It carries no cause.
var ErrStore = errors.New("reminders store")

// Options wires the service.
type Options struct {
	DB       *gorm.DB
	Notifier notify.Notifier
	// BaseURL is the public web origin for session links.
	BaseURL string
	// Sweep runs after the reminders. Nil skips it and reports 0.
	Sweep Sweep
	Log   *slog.Logger
	// Now is the clock. Nil means the wall clock.
	Now func() time.Time
}

// Service runs the job.
type Service struct {
	db       *gorm.DB
	notifier notify.Notifier
	baseURL  string
	sweep    Sweep
	log      *slog.Logger
	now      func() time.Time
}

// New binds the collaborators.
func New(opts Options) (*Service, error) {
	if opts.DB == nil {
		return nil, errors.New("reminders needs a database")
	}
	s := &Service{db: opts.DB, notifier: opts.Notifier, sweep: opts.Sweep, log: opts.Log, now: opts.Now}
	if s.notifier == nil {
		s.notifier = notify.Noop{}
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if s.now == nil {
		s.now = func() time.Time { return time.Now().UTC() }
	}
	s.baseURL = strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if s.baseURL == "" {
		s.baseURL = "http://localhost:3000"
	}
	return s, nil
}

// window is one reminder: how far ahead it fires and which column records it.
type window struct {
	column  string
	horizon time.Duration
	label   string
}

var windows = []window{
	{column: "reminder_24h_sent_at", horizon: 24 * time.Hour, label: email.Horizon24h},
	{column: "reminder_1h_sent_at", horizon: time.Hour, label: email.Horizon1h},
}

// Result is what one run did.
type Result struct {
	// Processed is how many reminders were claimed: a booking counts once per window.
	Processed int
	// AutoSubscriptions is how many plans the sweep activated.
	AutoSubscriptions int
	// Completed is how many elapsed sessions moved from confirmed to completed.
	Completed int
}

// CompleteAfter is how long after a session's scheduled end a confirmed
// booking becomes completed (audit F-16). It is well past the video join
// window, which closes 15 minutes after the end.
const CompleteAfter = 2 * time.Hour

type recipient struct {
	Email    string
	Phone    *string
	Timezone string
	Locale   string
}

// Run sends the reminders that are due, then runs the sweep. A sweep error is
// returned after the reminders have gone out; the caller can retry safely.
func (s *Service) Run(ctx context.Context) (Result, error) {
	now := s.now()
	var out Result
	for _, w := range windows {
		var due []model.Booking
		err := s.db.WithContext(ctx).
			Select("id", "starts_at", "client_id", "therapist_id").
			Where("status = ? AND "+w.column+" IS NULL AND starts_at > ? AND starts_at <= ?", "confirmed", now, now.Add(w.horizon)).
			Order("starts_at, id").Find(&due).Error
		if err != nil {
			s.log.Error("reminders", slog.String("code", "due_lookup_failed"))
			return out, ErrStore
		}
		for _, b := range due {
			claimed, err := s.claim(ctx, b.ID, w, now)
			if err != nil {
				return out, err
			}
			if !claimed {
				continue
			}
			s.send(ctx, b, w)
			out.Processed++
		}
	}
	completed, err := s.completeElapsed(ctx, now)
	if err != nil {
		return out, err
	}
	out.Completed = completed
	if s.sweep != nil {
		activated, err := s.sweep(ctx, now)
		if err != nil {
			s.log.Error("reminders", slog.String("code", "sweep_failed"))
			return out, err
		}
		out.AutoSubscriptions = activated
	}
	return out, nil
}

// completeElapsed marks every confirmed booking whose scheduled end is at least
// CompleteAfter ago as completed. It is one idempotent statement, so a second
// run or a concurrent one changes nothing.
func (s *Service) completeElapsed(ctx context.Context, now time.Time) (int, error) {
	res := s.db.WithContext(ctx).Model(&model.Booking{}).
		Where("status = ? AND starts_at + duration_min * interval '1 minute' <= ?", "confirmed", now.Add(-CompleteAfter)).
		Updates(map[string]any{"status": "completed", "updated_at": now})
	if res.Error != nil {
		s.log.Error("reminders", slog.String("code", "complete_failed"))
		return 0, ErrStore
	}
	return int(res.RowsAffected), nil
}

// claim sets the sent-at column where it is still empty. It reports whether
// this run won the booking.
func (s *Service) claim(ctx context.Context, id uuid.UUID, w window, now time.Time) (bool, error) {
	res := s.db.WithContext(ctx).Model(&model.Booking{}).
		Where("id = ? AND status = ? AND "+w.column+" IS NULL", id, "confirmed").
		Updates(map[string]any{w.column: now, "updated_at": now})
	if res.Error != nil {
		s.log.Error("reminders", slog.String("code", "claim_failed"))
		return false, ErrStore
	}
	return res.RowsAffected == 1, nil
}

func (s *Service) send(ctx context.Context, b model.Booking, w window) {
	var client, therapist recipient
	var haveClient, haveTherapist bool
	var err error
	if haveClient, err = s.recipient(ctx, `SELECT u.email AS email, u.phone AS phone, p.timezone AS timezone, p.preferred_locale AS locale
		FROM client_profiles p JOIN "user" u ON u.id = p.user_id WHERE p.id = ?`, b.ClientID, &client); err != nil {
		s.log.Warn("reminders", slog.String("code", "recipient_lookup_failed"))
	}
	if haveTherapist, err = s.recipient(ctx, `SELECT u.email AS email, u.phone AS phone, p.timezone AS timezone, 'en' AS locale
		FROM therapist_profiles p JOIN "user" u ON u.id = p.user_id WHERE p.id = ?`, b.TherapistID, &therapist); err != nil {
		s.log.Warn("reminders", slog.String("code", "recipient_lookup_failed"))
	}
	for _, r := range []struct {
		have bool
		who  recipient
	}{{haveClient, client}, {haveTherapist, therapist}} {
		if !r.have {
			continue
		}
		l := email.ParseLocale(r.who.Locale)
		n := notify.SessionReminder{
			Email: r.who.Email, Locale: string(l), StartsAt: b.StartsAt, Timezone: r.who.Timezone, Horizon: w.label,
			SessionURL: fmt.Sprintf("%s/%s/sessions/%s", s.baseURL, l, url.PathEscape(b.ID.String())),
		}
		if r.who.Phone != nil {
			n.Phone = *r.who.Phone
		}
		// A failed send is counted, never described: the error can name the address.
		if err := s.notifier.NotifySessionReminder(ctx, n); err != nil {
			s.log.Warn("reminders", slog.String("code", "send_failed"))
		}
	}
}

func (s *Service) recipient(ctx context.Context, query string, id uuid.UUID, into *recipient) (bool, error) {
	res := s.db.WithContext(ctx).Raw(query, id).Scan(into)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0 && into.Email != "", nil
}
