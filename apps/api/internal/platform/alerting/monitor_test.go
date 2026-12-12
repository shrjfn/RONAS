package alerting

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

type inbox struct {
	mu    sync.Mutex
	sent  []string
	texts []string
}

func (i *inbox) send(_ context.Context, subject, text string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.sent = append(i.sent, subject)
	i.texts = append(i.texts, text)
	return nil
}

func (i *inbox) count() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return len(i.sent)
}

func TestMonitorAlertsOncePerCooldown(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
	box := &inbox{}
	m := New(Options{Threshold: 3, Window: time.Minute, Cooldown: 10 * time.Minute, Send: box.send, Now: c.now})

	m.Record("GET", "/api/v1/matches", 404, "not_found") // 4xx never counts
	m.Record("POST", "/api/v1/bookings", 500, "store")
	m.Record("POST", "/api/v1/bookings", 500, "store")
	m.Wait()
	if box.count() != 0 {
		t.Fatal("alerted below the threshold")
	}
	m.Record("GET", "/api/v1/me", 503, "")
	m.Wait()
	if box.count() != 1 {
		t.Fatalf("want one alert, got %d", box.count())
	}
	text := box.texts[0]
	if !strings.Contains(text, "POST /api/v1/bookings -> 500 (store)") || !strings.Contains(box.sent[0], "3 server errors") {
		t.Fatalf("summary: %q / %q", box.sent[0], text)
	}

	// Within the cooldown: no second alert, even past the threshold again.
	for i := 0; i < 5; i++ {
		c.t = c.t.Add(time.Second)
		m.Record("GET", "/api/v1/me", 500, "")
	}
	m.Wait()
	if box.count() != 1 {
		t.Fatal("alerted again inside the cooldown")
	}

	// After the cooldown, a fresh burst alerts again.
	c.t = c.t.Add(11 * time.Minute)
	for i := 0; i < 3; i++ {
		m.Record("GET", "/api/v1/me", 500, "")
	}
	m.Wait()
	if box.count() != 2 {
		t.Fatalf("want a second alert after the cooldown, got %d", box.count())
	}
}

func TestMonitorForgetsErrorsOutsideTheWindow(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
	box := &inbox{}
	m := New(Options{Threshold: 3, Window: time.Minute, Send: box.send, Now: c.now})
	for i := 0; i < 5; i++ {
		m.Record("GET", "/x", 500, "")
		c.t = c.t.Add(40 * time.Second) // never three inside one minute
	}
	m.Wait()
	if box.count() != 0 {
		t.Fatal("old errors counted")
	}
}

func TestNilMonitorAndNoSender(t *testing.T) {
	var m *Monitor
	m.Record("GET", "/x", 500, "") // no panic
	n := New(Options{Threshold: 1})
	n.Record("GET", "/x", 500, "")
	n.Wait()
}
