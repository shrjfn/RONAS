package video

import (
	"context"
	"errors"
	"time"
)

// JoinBefore and JoinAfter bound when a room opens: from 15 minutes before the
// start until 15 minutes after the scheduled end.
const (
	JoinBefore = 15 * time.Minute
	JoinAfter  = 15 * time.Minute
)

// InJoinWindow reports whether now is inside the join window of a session that
// starts at startsAt and lasts durationMin minutes. Both ends are inclusive.
func InJoinWindow(startsAt time.Time, durationMin int, now time.Time) bool {
	end := startsAt.Add(time.Duration(durationMin) * time.Minute)
	return !now.Before(startsAt.Add(-JoinBefore)) && !now.After(end.Add(JoinAfter))
}

// TokenExpiry is when a token minted for the session stops working: the end of
// the join window.
func TokenExpiry(startsAt time.Time, durationMin int) time.Time {
	return startsAt.Add(time.Duration(durationMin) * time.Minute).Add(JoinAfter)
}

// Join is what a token route hands back.
type Join struct {
	// Token is nil when the provider is unset, minting failed, or the room has no URL.
	Token *string
	// Dev is true when the provider has no credentials, so the UI can say so
	// instead of treating it as an outage.
	Dev bool
}

// Mint asks the provider for a token for the room at roomURL. A missing room
// URL or a provider failure is a nil token, never an error: the page shows
// "video unavailable". Nothing is logged here, so a room URL is never written
// next to a user's details.
func Mint(ctx context.Context, p RoomProvider, roomURL *string, userName string, owner bool, expiresAt time.Time) Join {
	if !p.Configured() {
		return Join{Dev: true}
	}
	if roomURL == nil || *roomURL == "" {
		return Join{}
	}
	token, err := p.MintToken(ctx, TokenRequest{
		RoomName: RoomName(*roomURL), UserName: userName, IsOwner: owner, ExpiresAt: expiresAt,
	})
	switch {
	case errors.Is(err, ErrNotConfigured):
		return Join{Dev: true}
	case err != nil || token == "":
		return Join{}
	}
	return Join{Token: &token}
}
