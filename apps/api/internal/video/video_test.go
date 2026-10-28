package video

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestJoinWindowBounds(t *testing.T) {
	start := time.Date(2026, 3, 29, 9, 0, 0, 0, time.UTC)
	const dur = 50
	end := start.Add(dur * time.Minute)
	cases := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"an hour early", start.Add(-time.Hour), false},
		{"one second before the window", start.Add(-15*time.Minute - time.Second), false},
		{"exactly 15 minutes early", start.Add(-15 * time.Minute), true},
		{"at the start", start, true},
		{"at the end", end, true},
		{"exactly 15 minutes after the end", end.Add(15 * time.Minute), true},
		{"one second after the window", end.Add(15*time.Minute + time.Second), false},
		{"a day later", end.Add(24 * time.Hour), false},
	}
	for _, tc := range cases {
		if got := InJoinWindow(start, dur, tc.at); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	if got := TokenExpiry(start, dur); !got.Equal(end.Add(15 * time.Minute)) {
		t.Errorf("token expiry %s", got)
	}
}

func TestRoomName(t *testing.T) {
	for url, want := range map[string]string{
		"https://ronas.daily.co/abc-123":  "abc-123",
		"https://ronas.daily.co/abc-123/": "abc-123",
		"https://ronas.daily.co":          "",
		"%%%":                             "",
	} {
		if got := RoomName(url); got != want {
			t.Errorf("RoomName(%q) = %q, want %q", url, got, want)
		}
	}
}

func TestUnconfiguredDailyMakesNoCall(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer srv.Close()
	d := NewDaily("", WithBaseURL(srv.URL))
	if d.Configured() {
		t.Fatal("an empty key is configured")
	}
	room, err := d.CreateRoom(context.Background(), RoomRequest{StartsAt: time.Now(), DurationMin: 50})
	if room != nil || err != nil {
		t.Fatalf("room %v err %v", room, err)
	}
	if _, err := d.MintToken(context.Background(), TokenRequest{RoomName: "r"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err %v", err)
	}
	url := "https://x.daily.co/room"
	got := Mint(context.Background(), d, &url, "A Name", true, time.Now())
	if !got.Dev || got.Token != nil {
		t.Fatalf("join %+v", got)
	}
	if calls.Load() != 0 {
		t.Fatalf("an unconfigured provider made %d calls", calls.Load())
	}
}

func TestDailyRoomAndTokenShape(t *testing.T) {
	type seen struct {
		path, auth string
		body       map[string]any
	}
	var got []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = append(got, seen{r.URL.Path, r.Header.Get("Authorization"), body})
		if r.URL.Path == "/rooms" {
			_, _ = w.Write([]byte(`{"url":"https://x.daily.co/room-1","name":"room-1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"token":"tok-1"}`))
	}))
	defer srv.Close()
	d := NewDaily("key-123", WithBaseURL(srv.URL))
	start := time.Date(2030, 1, 1, 10, 0, 0, 0, time.UTC)

	room, err := d.CreateRoom(context.Background(), RoomRequest{StartsAt: start, DurationMin: 50, Format: "chat"})
	if err != nil || room == nil || room.Name != "room-1" {
		t.Fatalf("room %+v err %v", room, err)
	}
	props := got[0].body["properties"].(map[string]any)
	if got[0].auth != "Bearer key-123" || got[0].body["privacy"] != "private" {
		t.Fatalf("room request %+v", got[0])
	}
	if props["start_video_off"] != true || props["start_audio_off"] != true || props["enable_knocking"] != true || props["enable_screenshare"] != false {
		t.Fatalf("chat room properties %+v", props)
	}
	if int64(props["nbf"].(float64)) != start.Unix()-900 || int64(props["exp"].(float64)) != start.Unix()+80*60 {
		t.Fatalf("room times %+v", props)
	}
	if _, err := d.CreateRoom(context.Background(), RoomRequest{StartsAt: start, DurationMin: 60, Format: FormatGroup}); err != nil {
		t.Fatal(err)
	}
	if _, set := got[1].body["properties"].(map[string]any)["start_video_off"]; set {
		t.Fatal("a group room should not force the camera off")
	}

	url := room.URL
	join := Mint(context.Background(), d, &url, "A Name", true, start.Add(time.Hour))
	if join.Dev || join.Token == nil || *join.Token != "tok-1" {
		t.Fatalf("join %+v", join)
	}
	tok := got[2].body["properties"].(map[string]any)
	if got[2].path != "/meeting-tokens" || tok["room_name"] != "room-1" || tok["is_owner"] != true || tok["user_name"] != "A Name" {
		t.Fatalf("token request %+v", got[2])
	}
}

func TestMintFailureIsANilToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("secret provider detail"))
	}))
	defer srv.Close()
	d := NewDaily("key-123", WithBaseURL(srv.URL))
	url := "https://x.daily.co/room-1"
	join := Mint(context.Background(), d, &url, "A", false, time.Now())
	if join.Dev || join.Token != nil {
		t.Fatalf("join %+v", join)
	}
	_, err := d.MintToken(context.Background(), TokenRequest{RoomName: "room-1"})
	if err == nil || !errors.Is(err, ErrProvider) {
		t.Fatalf("err %v", err)
	}
	if got := err.Error(); got != "video provider failed: status 500" {
		t.Fatalf("error text %q", got)
	}
	if got := Mint(context.Background(), d, nil, "A", false, time.Now()); got.Token != nil || got.Dev {
		t.Fatalf("no room URL: %+v", got)
	}
}
