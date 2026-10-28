// Translated from src/features/onboarding/intro.test.ts
package onboarding_test

import (
	"testing"
	"time"

	"github.com/ronas/api/internal/domain/onboarding"
)

func answeredAt(t *testing.T) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, "2026-07-29T10:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func introState(optIn, used bool, answered *time.Time) onboarding.IntroState {
	return onboarding.IntroState{
		IntroOfferAnsweredAt: answered,
		IntroSessionOptIn:    optIn,
		Used:                 used,
	}
}

func TestIntroSessionDuration(t *testing.T) {
	if onboarding.IntroSessionDurationMin != 15 {
		t.Fatal(onboarding.IntroSessionDurationMin)
	}
}

func TestNeedsIntroOffer(t *testing.T) {
	t.Run("shows the step until it has been answered", func(t *testing.T) {
		if !onboarding.NeedsIntroOffer(onboarding.IntroState{}) {
			t.Fatal("nil")
		}
	})

	t.Run("never asks twice — skipping counts as an answer", func(t *testing.T) {
		at := answeredAt(t)
		if onboarding.NeedsIntroOffer(introState(false, false, &at)) {
			t.Fatal("answered")
		}
	})
}

func TestIntroAvailable(t *testing.T) {
	if !onboarding.IntroAvailable(onboarding.IntroState{Used: false}) {
		t.Fatal("unused")
	}
	if onboarding.IntroAvailable(onboarding.IntroState{Used: true}) {
		t.Fatal("used")
	}
}

func TestIntroBookingMode(t *testing.T) {
	at := answeredAt(t)

	t.Run("defaults to the intro for a client who claimed it", func(t *testing.T) {
		if onboarding.IntroBookingMode(introState(true, false, &at), "") != "intro" {
			t.Fatal("claimed")
		}
	})

	t.Run("defaults to a full session for a client who skipped", func(t *testing.T) {
		if onboarding.IntroBookingMode(introState(false, false, &at), "") != "full" {
			t.Fatal("skipped")
		}
	})

	t.Run("lets a client who skipped still take the intro later", func(t *testing.T) {
		if onboarding.IntroBookingMode(introState(false, false, &at), "intro") != "intro" {
			t.Fatal("override intro")
		}
	})

	t.Run("lets a client who claimed it book a full session instead", func(t *testing.T) {
		if onboarding.IntroBookingMode(introState(true, false, &at), "full") != "full" {
			t.Fatal("override full")
		}
	})

	t.Run("refuses a second free session, whatever the client or the flag asks for", func(t *testing.T) {
		if onboarding.IntroBookingMode(introState(true, true, &at), "") != "full" {
			t.Fatal("used default")
		}
		if onboarding.IntroBookingMode(introState(true, true, &at), "intro") != "full" {
			t.Fatal("used override")
		}
	})

	t.Run("offers the intro before the step is answered", func(t *testing.T) {
		if onboarding.IntroBookingMode(introState(false, false, nil), "intro") != "intro" {
			t.Fatal("unanswered")
		}
	})
}
