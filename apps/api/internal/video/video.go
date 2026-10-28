// Package video is the seam to the room provider. Rooms are private, unrecorded,
// and made on the server only. Daily is the real provider; None and the test
// fake stand in for it.
package video

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
)

// ErrNotConfigured means the provider has no credentials. A caller treats it as
// a dev environment, not a failure, and the provider makes no network call.
var ErrNotConfigured = errors.New("video not configured")

// FormatGroup is the room shape for a facilitated group session.
const FormatGroup = "group"

// RoomRequest describes the session a room is for.
type RoomRequest struct {
	StartsAt    time.Time
	DurationMin int
	// Format is video, audio, chat, or group.
	Format string
}

// Room is a created room. Only the URL is stored.
type Room struct {
	URL  string
	Name string
}

// TokenRequest asks for a short-lived token for one participant of a room.
type TokenRequest struct {
	// RoomName is the last path segment of the room URL.
	RoomName string
	// UserName is shown to the other participants.
	UserName string
	// IsOwner admits knockers. It is true for the therapist or the facilitator.
	IsOwner   bool
	ExpiresAt time.Time
}

// RoomProvider creates private rooms and mints tokens for them.
type RoomProvider interface {
	// Configured is false when there are no credentials. Nothing is called then.
	Configured() bool
	// CreateRoom returns a nil room and a nil error when video is not configured.
	CreateRoom(ctx context.Context, req RoomRequest) (*Room, error)
	// MintToken returns ErrNotConfigured when video is not configured. Any
	// other error is a provider failure. Errors never carry the room or user.
	MintToken(ctx context.Context, req TokenRequest) (string, error)
}

// None is the provider when Daily is not configured.
type None struct{}

// Configured is false.
func (None) Configured() bool { return false }

// CreateRoom reports that video is not configured.
func (None) CreateRoom(context.Context, RoomRequest) (*Room, error) { return nil, nil }

// MintToken reports that video is not configured.
func (None) MintToken(context.Context, TokenRequest) (string, error) {
	return "", ErrNotConfigured
}

// RoomName is the last path segment of a room URL, or "" when it has none.
func RoomName(roomURL string) string {
	u, err := url.Parse(roomURL)
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	return parts[len(parts)-1]
}
