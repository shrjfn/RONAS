package ratelimit_test

import (
	"testing"
	"time"

	"github.com/ronas/api/internal/platform/ratelimit"
)

func TestLimiterWindow(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	l := ratelimit.New(3, time.Minute, func() time.Time { return now })
	for i := 0; i < 3; i++ {
		if !l.Allow(" Someone@Example.test ") {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	if l.Allow("someone@example.test") {
		t.Fatal("the fourth attempt in the window was allowed (keys must normalize)")
	}
	if !l.Allow("other@example.test") {
		t.Fatal("another key was limited")
	}
	now = now.Add(61 * time.Second)
	if !l.Allow("someone@example.test") {
		t.Fatal("the window did not slide")
	}
	l.Reset("someone@example.test")
	for i := 0; i < 3; i++ {
		if !l.Allow("someone@example.test") {
			t.Fatal("reset did not clear the key")
		}
	}
	var nilLimiter *ratelimit.Limiter
	if !nilLimiter.Allow("x") {
		t.Fatal("a nil limiter must allow")
	}
}
