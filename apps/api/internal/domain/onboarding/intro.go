package onboarding

import "time"

// IntroSessionDurationMin is the free intro session length.
const IntroSessionDurationMin = 15

// IntroState is the client-profile fields that decide the intro offer.
// A nil IntroOfferAnsweredAt means the offer step has not been answered.
type IntroState struct {
	IntroOfferAnsweredAt *time.Time
	IntroSessionOptIn    bool
	Used                 bool
}

// NeedsIntroOffer is true until the offer step has been answered, either way.
func NeedsIntroOffer(state IntroState) bool {
	return state.IntroOfferAnsweredAt == nil
}

// IntroAvailable is true until a live intro booking exists.
func IntroAvailable(state IntroState) bool {
	return !state.Used
}

// IntroBookingMode chooses "intro" or "full".
// override is "" when the client has not picked on the booking page.
// An unavailable intro is always a full session.
func IntroBookingMode(state IntroState, override string) string {
	if !IntroAvailable(state) {
		return "full"
	}
	if override != "" {
		return override
	}
	if state.IntroSessionOptIn {
		return "intro"
	}
	return "full"
}
