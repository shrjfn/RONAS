package video

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const dailyAPI = "https://api.daily.co/v1"

// roomExtra is how long after the scheduled end a room still exists.
const roomExtra = 30 * time.Minute

// ErrProvider is any Daily failure. It carries the HTTP status at most; never a
// room, a user, or a response body.
var ErrProvider = errors.New("video provider failed")

// Daily is the Daily.co provider. With an empty key it is not configured and
// makes no network call.
type Daily struct {
	key    string
	base   string
	client *http.Client
}

// DailyOption customizes a Daily provider.
type DailyOption func(*Daily)

// WithBaseURL points the provider at another server. Tests use it.
func WithBaseURL(base string) DailyOption {
	return func(d *Daily) { d.base = strings.TrimRight(base, "/") }
}

// WithHTTPClient replaces the HTTP client.
func WithHTTPClient(c *http.Client) DailyOption {
	return func(d *Daily) { d.client = c }
}

// NewDaily builds the provider from DAILY_API_KEY.
func NewDaily(apiKey string, opts ...DailyOption) *Daily {
	d := &Daily{key: strings.TrimSpace(apiKey), base: dailyAPI, client: &http.Client{Timeout: 10 * time.Second}}
	for _, o := range opts {
		o(d)
	}
	return d
}

// Configured is true when a key is set.
func (d *Daily) Configured() bool { return d.key != "" }

// CreateRoom makes a private room that admits token holders only, with
// knocking on, no recording, and no screen share. Audio sessions start with the
// camera off and chat sessions with camera and microphone off. A group room has
// no such default. It returns nil with no error when no key is set.
func (d *Daily) CreateRoom(ctx context.Context, req RoomRequest) (*Room, error) {
	if !d.Configured() {
		return nil, nil
	}
	start := req.StartsAt.Unix()
	props := map[string]any{
		"nbf":                start - int64(JoinBefore/time.Second),
		"exp":                start + int64((time.Duration(req.DurationMin)*time.Minute+roomExtra)/time.Second),
		"enable_prejoin_ui":  true,
		"enable_screenshare": false,
		"enable_chat":        true,
		"enable_knocking":    true,
		"eject_at_room_exp":  true,
	}
	switch req.Format {
	case FormatGroup:
	case "audio":
		props["start_video_off"] = true
		props["start_audio_off"] = false
	case "chat":
		props["start_video_off"] = true
		props["start_audio_off"] = true
	default:
		props["start_video_off"] = false
		props["start_audio_off"] = false
	}
	var out struct {
		URL  string `json:"url"`
		Name string `json:"name"`
	}
	if err := d.post(ctx, "/rooms", map[string]any{"privacy": "private", "properties": props}, &out); err != nil {
		return nil, err
	}
	if out.URL == "" {
		return nil, ErrProvider
	}
	return &Room{URL: out.URL, Name: out.Name}, nil
}

// MintToken makes a short-lived token for one participant. The owner flag lets
// the therapist or facilitator admit people who knock.
func (d *Daily) MintToken(ctx context.Context, req TokenRequest) (string, error) {
	if !d.Configured() {
		return "", ErrNotConfigured
	}
	if req.RoomName == "" {
		return "", ErrProvider
	}
	var out struct {
		Token string `json:"token"`
	}
	err := d.post(ctx, "/meeting-tokens", map[string]any{"properties": map[string]any{
		"room_name": req.RoomName,
		"user_name": req.UserName,
		"is_owner":  req.IsOwner,
		"exp":       req.ExpiresAt.Unix(),
	}}, &out)
	if err != nil {
		return "", err
	}
	if out.Token == "" {
		return "", ErrProvider
	}
	return out.Token, nil
}

func (d *Daily) post(ctx context.Context, path string, body, dst any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return ErrProvider
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.base+path, bytes.NewReader(raw))
	if err != nil {
		return ErrProvider
	}
	req.Header.Set("Authorization", "Bearer "+d.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := d.client.Do(req)
	if err != nil {
		// A transport error can quote the URL; keep only that it failed.
		return ErrProvider
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		return fmt.Errorf("%w: status %d", ErrProvider, res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(dst); err != nil {
		return ErrProvider
	}
	return nil
}
