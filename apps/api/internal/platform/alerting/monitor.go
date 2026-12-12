// Package alerting watches the API's own server errors and tells operators
// when they spike (audit F-43). An alert names route patterns, status codes,
// and stable error codes only: never a path with ids, a body, or a user.
package alerting

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
)

// Defaults: ten 5xx answers within five minutes raise one alert, and another
// alert waits at least thirty minutes.
const (
	DefaultWindow    = 5 * time.Minute
	DefaultThreshold = 10
	DefaultCooldown  = 30 * time.Minute
)

// Send delivers one alert. It runs outside the request path.
type Send func(ctx context.Context, subject, text string) error

// Options configures a Monitor. Zero durations and threshold take the defaults.
type Options struct {
	Window    time.Duration
	Threshold int
	Cooldown  time.Duration
	Send      Send
	Log       *slog.Logger
	Now       func() time.Time
}

type event struct {
	at     time.Time
	method string
	route  string
	status int
	code   string
}

// Monitor counts server errors in a sliding window.
type Monitor struct {
	opts Options

	mu        sync.Mutex
	events    []event
	lastAlert time.Time
	wg        sync.WaitGroup
}

// New builds a Monitor.
func New(opts Options) *Monitor {
	if opts.Window <= 0 {
		opts.Window = DefaultWindow
	}
	if opts.Threshold <= 0 {
		opts.Threshold = DefaultThreshold
	}
	if opts.Cooldown <= 0 {
		opts.Cooldown = DefaultCooldown
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Monitor{opts: opts}
}

// Record notes one finished response. Only 5xx answers count. route must be
// the route pattern (e.g. /api/v1/bookings/:id), never the raw path.
func (m *Monitor) Record(method, route string, status int, code string) {
	if m == nil || status < 500 {
		return
	}
	now := m.opts.Now()
	m.mu.Lock()
	m.events = append(m.events, event{at: now, method: method, route: route, status: status, code: code})
	cutoff := now.Add(-m.opts.Window)
	keep := m.events[:0]
	for _, e := range m.events {
		if e.at.After(cutoff) {
			keep = append(keep, e)
		}
	}
	m.events = keep
	if len(m.events) < m.opts.Threshold || (!m.lastAlert.IsZero() && now.Sub(m.lastAlert) < m.opts.Cooldown) {
		m.mu.Unlock()
		return
	}
	m.lastAlert = now
	subject, text := summary(m.events, m.opts.Window)
	count := len(m.events)
	m.mu.Unlock()

	if m.opts.Log != nil {
		m.opts.Log.Error("alert", slog.String("code", "error_rate"), slog.Int("count", count))
	}
	if m.opts.Send == nil {
		return
	}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := m.opts.Send(ctx, subject, text); err != nil && m.opts.Log != nil {
			m.opts.Log.Error("alert", slog.String("code", "alert_send_failed"))
		}
	}()
}

// Wait blocks until alerts being sent have finished (tests and shutdown).
func (m *Monitor) Wait() { m.wg.Wait() }

func summary(events []event, window time.Duration) (string, string) {
	counts := map[string]int{}
	for _, e := range events {
		key := fmt.Sprintf("%s %s -> %d", e.method, e.route, e.status)
		if e.code != "" {
			key += " (" + e.code + ")"
		}
		counts[key]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	var b strings.Builder
	fmt.Fprintf(&b, "The RONAS API answered %d requests with a server error in the last %s.\n\n", len(events), window)
	for i, k := range keys {
		if i == 10 {
			fmt.Fprintf(&b, "...and %d more routes\n", len(keys)-10)
			break
		}
		fmt.Fprintf(&b, "%4d  %s\n", counts[k], k)
	}
	b.WriteString("\nCheck the API logs for these routes; each line carries a request id. ")
	b.WriteString("This alert carries no personal data and waits at least 30 minutes before repeating.\n")
	return fmt.Sprintf("RONAS alert: %d server errors in %s", len(events), window), b.String()
}
