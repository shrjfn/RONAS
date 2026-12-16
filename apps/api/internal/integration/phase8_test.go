package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"gorm.io/datatypes"
)

// TestPhase8 shares one Postgres across the care-delivery subtests.
func TestPhase8(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		name string
		run  func(*testing.T, *env)
	}{
		{"session token participants", testSessionTokenParticipants},
		{"session token join window", testSessionTokenWindow},
		{"session token dev and failure payloads", testSessionTokenDev},
		{"group session token", testGroupSessionToken},
		{"messages encrypted and owner only", testMessagesOwnerOnly},
		{"message length bounds", testMessageBounds},
		{"crisis flag keeps the message", testMessageCrisis},
		{"care team inbox and audit", testCareTeamInbox},
		{"care team reply notice", testCareTeamReply},
		{"progress writes and reads", testProgressBasics},
		{"shared progress audit", testSharedProgress},
		{"reports", testReports},
		{"report daily cap", testReportCap},
		{"groups create", testGroupCreate},
		{"groups schedule", testGroupSchedule},
		{"groups free join", testGroupFreeJoin},
		{"groups capacity", testGroupCapacity},
		{"groups paid seat", testGroupPaidSeat},
		{"groups leave", testGroupLeave},
		{"groups reads", testGroupReads},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e.t = t
			e.fresh8()
			tc.run(t, e)
		})
	}
	e.t = t
}

// fresh8 empties the product tables and every fake the care tests touch.
func (e *env) fresh8() {
	e.t.Helper()
	e.fresh()
	if err := e.db.Exec(`DELETE FROM audit_logs`).Error; err != nil {
		e.t.Fatal(err)
	}
	e.notifier.Reset()
	e.classifier.reset()
	e.clock.offset = 0
}

// flush waits for the notices the care services handed to the notifier.
func (e *env) flush() {
	e.t.Helper()
	for _, s := range e.careSvcs {
		s.Flush()
	}
}

// setNow moves the care clock to an exact instant.
func (e *env) setNow(at time.Time) { e.clock.offset = time.Until(at) }

func (e *env) count(table, where string, args ...any) int64 {
	e.t.Helper()
	var n int64
	if err := e.db.Table(table).Where(where, args...).Count(&n).Error; err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) auditCount(action string, clientID uuid.UUID) int64 {
	return e.count("audit_logs", "action = ? AND subject_client_id = ?", action, clientID)
}

func items(t *testing.T, v any) []map[string]any {
	t.Helper()
	list, ok := v.([]any)
	if !ok {
		t.Fatalf("not a list: %#v", v)
	}
	out := make([]map[string]any, len(list))
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("item %d is not an object", i)
		}
		out[i] = m
	}
	return out
}

// careBooking inserts a booking for the token tests. The room URL is tracked so
// the log check proves it is never written.
func (e *env) careBooking(clientID, therapistID uuid.UUID, startsAt time.Time, status string, roomURL *string) model.Booking {
	e.t.Helper()
	now := time.Now().UTC()
	b := model.Booking{
		ID: uuid.New(), ClientID: clientID, TherapistID: therapistID, StartsAt: startsAt.UTC(), DurationMin: 50,
		Format: "video", Status: status, PriceCents: 3900, Currency: "USD", VideoRoomURL: roomURL,
		PaymentStatus: "unpaid", PaymentProvider: "none", CreatedAt: now, UpdatedAt: now,
	}
	// A confirmed or completed session was paid for: only a paid session opens
	// its room (care.SessionToken).
	if status == "confirmed" || status == "completed" {
		b.PaymentStatus = "paid"
	}
	if err := e.db.Create(&b).Error; err != nil {
		e.t.Fatal(err)
	}
	if roomURL != nil {
		e.track(*roomURL)
	}
	return b
}

func (e *env) tokenPath(bookingID uuid.UUID) string {
	return "/api/v1/sessions/" + bookingID.String() + "/token"
}

// pair is a client with a profile and an approved therapist.
type pair struct {
	client    person
	clientRow model.ClientProfile
	th        person
	thRow     model.TherapistProfile
}

func (e *env) newPair() pair {
	e.t.Helper()
	th, row := e.seedTherapist(therapistSpec{timezone: "UTC"})
	c := e.intakeClient(nil)
	return pair{client: c, clientRow: e.clientProfile(c.id), th: th, thRow: row}
}

func testSessionTokenParticipants(t *testing.T, e *env) {
	p := e.newPair()
	room := "https://video.fake.test/room-alpha"
	start := time.Now().Add(5 * time.Minute)
	b := e.careBooking(p.clientRow.ID, p.thRow.ID, start, "confirmed", &room)

	res := e.do(http.MethodPost, e.tokenPath(b.ID), p.client.token, nil)
	e.expectOK(res, "client token")
	if res.body["token"] == nil || res.body["roomUrl"] != room || res.body["dev"] != false {
		t.Fatalf("client body: %s", res.raw)
	}
	req, _ := e.rooms.LastToken()
	if req.RoomName != "room-alpha" || req.IsOwner || req.UserName != p.client.name {
		t.Fatalf("client token request: %+v", req)
	}
	if want := b.StartsAt.Add(50*time.Minute + 15*time.Minute).Truncate(time.Microsecond); !req.ExpiresAt.Equal(want) {
		t.Fatalf("token expiry %s, want %s", req.ExpiresAt, want)
	}

	e.expectOK(e.do(http.MethodPost, e.tokenPath(b.ID), p.th.token, nil), "therapist token")
	req, _ = e.rooms.LastToken()
	if !req.IsOwner || req.UserName != p.th.name {
		t.Fatalf("therapist token request: %+v", req)
	}
	if e.rooms.TokenCount() != 2 {
		t.Fatalf("participants minted %d tokens", e.rooms.TokenCount())
	}

	// Anyone else is denied, and no token is minted for them.
	otherClient := e.intakeClient(nil)
	otherTh, _ := e.seedTherapist(therapistSpec{})
	noProfile := e.client()
	for name, token := range map[string]string{
		"another client": otherClient.token, "another therapist": otherTh.token,
		"admin": e.admin().token, "client with no profile": noProfile.token,
	} {
		e.expectError(e.do(http.MethodPost, e.tokenPath(b.ID), token, nil), http.StatusNotFound, "not_found", name)
	}
	e.expectError(e.do(http.MethodPost, e.tokenPath(b.ID), "", nil), http.StatusUnauthorized, "unauthorized", "anonymous")
	e.expectError(e.do(http.MethodPost, e.tokenPath(b.ID), e.therapistNo2FA().token, nil), http.StatusUnauthorized, "unauthorized", "therapist without 2FA")
	// The booking's own therapist is refused when the token lacks the 2FA claim.
	bare, err := e.issuer.SignAccess(p.th.id, "therapist", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	e.expectError(e.do(http.MethodPost, e.tokenPath(b.ID), bare, nil), http.StatusUnauthorized, "unauthorized", "participant therapist without 2FA")

	e.expectError(e.do(http.MethodPost, "/api/v1/sessions/not-a-uuid/token", p.client.token, nil), http.StatusNotFound, "not_found", "malformed id")
	e.expectError(e.do(http.MethodPost, e.tokenPath(uuid.New()), p.client.token, nil), http.StatusNotFound, "not_found", "unknown booking")
	if e.rooms.TokenCount() != 2 {
		t.Fatalf("a denied caller minted a token: %d", e.rooms.TokenCount())
	}

	// Only a confirmed booking has a room.
	for _, status := range []string{"pending", "completed", "cancelled_by_client", "cancelled_by_therapist"} {
		other := e.careBooking(p.clientRow.ID, p.thRow.ID, start, status, &room)
		e.expectError(e.do(http.MethodPost, e.tokenPath(other.ID), p.client.token, nil), http.StatusNotFound, "not_found", status)
	}
	if e.rooms.TokenCount() != 2 {
		t.Fatal("a booking that is not confirmed minted a token")
	}
}

func testSessionTokenWindow(t *testing.T, e *env) {
	p := e.newPair()
	room := "https://video.fake.test/room-window"
	start := time.Now().Add(3 * time.Hour).Truncate(time.Second)
	end := start.Add(50 * time.Minute)
	b := e.careBooking(p.clientRow.ID, p.thRow.ID, start, "confirmed", &room)
	stranger := e.intakeClient(nil)

	outside := map[string]time.Time{
		"a day early":                     start.Add(-24 * time.Hour),
		"16 minutes before the start":     start.Add(-16 * time.Minute),
		"16 minutes after the end":        end.Add(16 * time.Minute),
		"a day after":                     end.Add(24 * time.Hour),
		"just past the end of the window": end.Add(15*time.Minute + 2*time.Second),
	}
	for name, at := range outside {
		e.setNow(at)
		for who, token := range map[string]string{"client": p.client.token, "therapist": p.th.token} {
			e.expectError(e.do(http.MethodPost, e.tokenPath(b.ID), token, nil), http.StatusForbidden, "outside_window", who+" "+name)
		}
	}
	if e.rooms.TokenCount() != 0 {
		t.Fatalf("outside the window %d tokens were minted", e.rooms.TokenCount())
	}
	// The participant check comes first: a stranger learns nothing about timing.
	e.setNow(start.Add(-24 * time.Hour))
	e.expectError(e.do(http.MethodPost, e.tokenPath(b.ID), stranger.token, nil), http.StatusNotFound, "not_found", "stranger outside the window")

	inside := map[string]time.Time{
		"14 minutes before the start": start.Add(-14 * time.Minute),
		"at the start":                start,
		"mid-session":                 start.Add(25 * time.Minute),
		"at the end":                  end,
		"14 minutes after the end":    end.Add(14 * time.Minute),
	}
	for name, at := range inside {
		e.setNow(at)
		e.expectOK(e.do(http.MethodPost, e.tokenPath(b.ID), p.client.token, nil), name)
	}
	if e.rooms.TokenCount() != len(inside) {
		t.Fatalf("minted %d tokens for %d requests inside the window", e.rooms.TokenCount(), len(inside))
	}
}

func testSessionTokenDev(t *testing.T, e *env) {
	p := e.newPair()
	room := "https://video.fake.test/room-dev"
	b := e.careBooking(p.clientRow.ID, p.thRow.ID, time.Now().Add(time.Minute), "confirmed", &room)

	// An empty DAILY_API_KEY is a dev payload. The provider is never called.
	e.rooms.Off = true
	res := e.do(http.MethodPost, e.tokenPath(b.ID), p.client.token, nil)
	e.expectOK(res, "dev payload")
	if res.body["token"] != nil || res.body["dev"] != true || res.body["roomUrl"] != room {
		t.Fatalf("dev body: %s", res.raw)
	}
	if e.rooms.TokenCount() != 0 || e.rooms.Count() != 0 {
		t.Fatal("an unconfigured provider was called")
	}
	e.rooms.Reset()

	// A provider that fails is a null token and not the dev payload.
	e.rooms.TokenErr = errBoom
	res = e.do(http.MethodPost, e.tokenPath(b.ID), p.client.token, nil)
	e.expectOK(res, "mint failure")
	if res.body["token"] != nil || res.body["dev"] != false {
		t.Fatalf("failure body: %s", res.raw)
	}
	e.rooms.Reset()

	// A booking whose room was never made still answers, with no token.
	bare := e.careBooking(p.clientRow.ID, p.thRow.ID, time.Now().Add(time.Minute), "confirmed", nil)
	res = e.do(http.MethodPost, e.tokenPath(bare.ID), p.client.token, nil)
	e.expectOK(res, "no room url")
	if res.body["token"] != nil || res.body["roomUrl"] != nil || res.body["dev"] != false || e.rooms.TokenCount() != 0 {
		t.Fatalf("no-room body: %s", res.raw)
	}
}

// ---- groups seeding shared by the token and group tests

func (e *env) seedGroup(th model.TherapistProfile, capacity, price int32, open bool) model.TherapyGroup {
	e.t.Helper()
	g := model.TherapyGroup{
		ID: uuid.New(), FacilitatorID: th.ID, Track: "anxiety", Title: "Group " + uuid.NewString()[:6],
		Capacity: capacity, PriceCents: price, Currency: th.Currency, Curriculum: datatypes.JSON("[]"),
		IsOpen: open, CreatedAt: time.Now().UTC(),
	}
	if err := e.db.Create(&g).Error; err != nil {
		e.t.Fatal(err)
	}
	return g
}

func (e *env) seedMember(groupID, clientID uuid.UUID, status string, joinedAt time.Time) {
	e.t.Helper()
	provider := "none"
	if status == "pending" {
		provider = "stripe"
	}
	m := model.GroupMembership{ID: uuid.New(), GroupID: groupID, ClientID: clientID, Status: status, PaymentProvider: provider, JoinedAt: joinedAt.UTC()}
	if err := e.db.Create(&m).Error; err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) seedGroupSession(groupID uuid.UUID, startsAt time.Time, status string, roomURL *string) model.GroupSession {
	e.t.Helper()
	s := model.GroupSession{
		ID: uuid.New(), GroupID: groupID, StartsAt: startsAt.UTC(), DurationMin: 60, VideoRoomURL: roomURL,
		Status: status, CreatedAt: time.Now().UTC(),
	}
	if err := e.db.Create(&s).Error; err != nil {
		e.t.Fatal(err)
	}
	if roomURL != nil {
		e.track(*roomURL)
	}
	return s
}

func testGroupSessionToken(t *testing.T, e *env) {
	th, thRow := e.seedTherapist(therapistSpec{})
	otherTh, _ := e.seedTherapist(therapistSpec{})
	g := e.seedGroup(thRow, 8, 0, true)
	member, pending, outsider := e.intakeClient(nil), e.intakeClient(nil), e.intakeClient(nil)
	e.seedMember(g.ID, e.clientProfileID(member), "active", time.Now())
	e.seedMember(g.ID, e.clientProfileID(pending), "pending", time.Now())
	room := "https://video.fake.test/room-group"
	start := time.Now().Add(10 * time.Minute)
	gs := e.seedGroupSession(g.ID, start, "scheduled", &room)
	path := "/api/v1/group-sessions/" + gs.ID.String() + "/token"

	res := e.do(http.MethodPost, path, member.token, nil)
	e.expectOK(res, "member token")
	if res.body["token"] == nil || res.body["roomUrl"] != room {
		t.Fatalf("member body: %s", res.raw)
	}
	if req, _ := e.rooms.LastToken(); req.IsOwner || req.RoomName != "room-group" {
		t.Fatalf("member token request: %+v", req)
	}
	e.expectOK(e.do(http.MethodPost, path, th.token, nil), "facilitator token")
	if req, _ := e.rooms.LastToken(); !req.IsOwner {
		t.Fatalf("the facilitator is the room owner: %+v", req)
	}
	minted := e.rooms.TokenCount()
	for name, token := range map[string]string{
		"pending member": pending.token, "outsider": outsider.token, "another therapist": otherTh.token, "admin": e.admin().token,
	} {
		e.expectError(e.do(http.MethodPost, path, token, nil), http.StatusNotFound, "not_found", name)
	}
	e.expectError(e.do(http.MethodPost, path, "", nil), http.StatusUnauthorized, "unauthorized", "anonymous")
	e.expectError(e.do(http.MethodPost, "/api/v1/group-sessions/nope/token", member.token, nil), http.StatusNotFound, "not_found", "malformed")
	e.expectError(e.do(http.MethodPost, "/api/v1/group-sessions/"+uuid.NewString()+"/token", member.token, nil), http.StatusNotFound, "not_found", "unknown")
	if e.rooms.TokenCount() != minted {
		t.Fatal("a denied caller minted a group token")
	}

	cancelled := e.seedGroupSession(g.ID, start, "cancelled", &room)
	e.expectError(e.do(http.MethodPost, "/api/v1/group-sessions/"+cancelled.ID.String()+"/token", member.token, nil),
		http.StatusNotFound, "not_found", "cancelled session")

	// The same window as a 1:1 session: 15 minutes before to 15 after the end.
	e.setNow(start.Add(-16 * time.Minute))
	e.expectError(e.do(http.MethodPost, path, member.token, nil), http.StatusForbidden, "outside_window", "too early")
	e.setNow(start.Add(60*time.Minute + 16*time.Minute))
	e.expectError(e.do(http.MethodPost, path, th.token, nil), http.StatusForbidden, "outside_window", "too late")
	e.setNow(start.Add(60*time.Minute + 14*time.Minute))
	e.expectOK(e.do(http.MethodPost, path, member.token, nil), "inside the trailing window")

	e.rooms.Off = true
	e.setNow(start)
	res = e.do(http.MethodPost, path, member.token, nil)
	e.expectOK(res, "dev payload")
	if res.body["token"] != nil || res.body["dev"] != true {
		t.Fatalf("dev body: %s", res.raw)
	}
}

// ---- messages

func (e *env) messagesBody(token string) []map[string]any {
	e.t.Helper()
	res := e.do(http.MethodGet, "/api/v1/messages", token, nil)
	e.expectOK(res, "list messages")
	return items(e.t, res.body["messages"])
}

func (e *env) sendMessage(token, body string) response {
	e.t.Helper()
	return e.do(http.MethodPost, "/api/v1/messages", token, map[string]any{"body": body})
}

func (e *env) storedBodies(clientID uuid.UUID) []string {
	e.t.Helper()
	var out []string
	err := e.db.Raw(`SELECT m.body_encrypted FROM messages m JOIN message_threads t ON t.id = m.thread_id
		WHERE t.client_id = ? ORDER BY m.created_at, m.id`, clientID).Scan(&out).Error
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func testMessagesOwnerOnly(t *testing.T, e *env) {
	a, b := e.intakeClient(nil), e.intakeClient(nil)
	aID, bID := e.clientProfileID(a), e.clientProfileID(b)

	// The first read creates the thread, once.
	res := e.do(http.MethodGet, "/api/v1/messages", a.token, nil)
	e.expectOK(res, "first read")
	thread, _ := res.body["threadId"].(string)
	if thread == "" || len(items(t, res.body["messages"])) != 0 {
		t.Fatalf("first read: %s", res.raw)
	}
	text := "  Session notes: sleeping badly since the move  "
	e.track(strings.TrimSpace(text))
	e.expectOK(e.sendMessage(a.token, text), "send")
	e.expectOK(e.sendMessage(a.token, "second line for the thread"), "send again")
	if n := e.count("message_threads", "client_id = ?", aID); n != 1 {
		t.Fatalf("client has %d threads", n)
	}

	// At rest the body is ciphertext, and the key the API uses opens it.
	stored := e.storedBodies(aID)
	if len(stored) != 2 {
		t.Fatalf("stored %d messages", len(stored))
	}
	for _, s := range stored {
		if !strings.HasPrefix(s, "v1:") || strings.Contains(s, "sleeping") || strings.Contains(s, "thread") {
			t.Fatalf("message at rest is not ciphertext: %q", s)
		}
	}
	if plain, err := e.cipher.Decrypt(stored[0]); err != nil || plain != strings.TrimSpace(text) {
		t.Fatalf("stored body does not decrypt to the trimmed text: %v", err)
	}

	msgs := e.messagesBody(a.token)
	if len(msgs) != 2 || msgs[0]["body"] != strings.TrimSpace(text) || msgs[0]["senderRole"] != "client" ||
		msgs[0]["crisisFlagged"] != false || msgs[1]["body"] != "second line for the thread" {
		t.Fatalf("owner read: %#v", msgs)
	}
	if _, err := time.Parse(time.RFC3339, msgs[0]["createdAt"].(string)); err != nil {
		t.Fatalf("createdAt: %v", err)
	}
	var row model.MessageThread
	if err := e.db.Where("client_id = ?", aID).Take(&row).Error; err != nil || row.LastMessageAt == nil {
		t.Fatalf("last_message_at not set: %v", err)
	}

	// Another client has their own, empty, thread and never sees these bodies.
	res = e.do(http.MethodGet, "/api/v1/messages", b.token, nil)
	e.expectOK(res, "other client")
	if res.body["threadId"] == thread || len(items(t, res.body["messages"])) != 0 || strings.Contains(res.raw, "sleeping") {
		t.Fatalf("another client's read: %s", res.raw)
	}
	if n := e.count("messages m JOIN message_threads t ON t.id = m.thread_id", "t.client_id = ?", bID); n != 0 {
		t.Fatalf("other client's thread has %d messages", n)
	}

	// Gates and the missing profile.
	for name, token := range map[string]string{"anonymous": "", "therapist": e.therapist().token, "admin": e.admin().token} {
		e.expectError(e.do(http.MethodGet, "/api/v1/messages", token, nil), http.StatusUnauthorized, "unauthorized", "GET as "+name)
		e.expectError(e.sendMessage(token, "hello there"), http.StatusUnauthorized, "unauthorized", "POST as "+name)
	}
	bare := e.client()
	e.expectError(e.do(http.MethodGet, "/api/v1/messages", bare.token, nil), http.StatusNotFound, "no_profile", "read with no profile")
	e.expectError(e.sendMessage(bare.token, "hello there"), http.StatusNotFound, "no_profile", "send with no profile")
	e.expectError(e.sendMessage(bare.token, "   "), http.StatusBadRequest, "invalid", "a bad body is judged before the profile")
}

func testMessageBounds(t *testing.T, e *env) {
	c := e.intakeClient(nil)
	invalid := map[string]any{
		"empty":           "",
		"blank":           " \n\t ",
		"4001 ASCII":      strings.Repeat("a", 4001),
		"4001 Persian":    strings.Repeat("\u06cc", 4001),
		"missing body":    missing{},
		"a number":        12,
		"null":            nil,
		"an object":       map[string]any{"a": 1},
		"4001 after trim": " " + strings.Repeat("b", 4001) + " ",
	}
	for name, v := range invalid {
		body := map[string]any{"body": v}
		if _, gone := v.(missing); gone {
			body = map[string]any{}
		}
		e.expectError(e.do(http.MethodPost, "/api/v1/messages", c.token, body), http.StatusBadRequest, "invalid", name)
	}
	e.expectError(e.do(http.MethodPost, "/api/v1/messages", c.token, "{nope"), http.StatusBadRequest, "invalid", "malformed JSON")
	if n := len(e.storedBodies(e.clientProfileID(c))); n != 0 {
		t.Fatalf("invalid bodies stored %d messages", n)
	}

	// 4000 runes is the cap, whatever their byte length.
	for name, text := range map[string]string{
		"4000 ASCII":    strings.Repeat("a", 4000),
		"4000 Persian":  strings.Repeat("\u06cc", 4000),
		"one rune":      "x",
		"padded to max": "  " + strings.Repeat("c", 4000) + "  ",
	} {
		e.expectOK(e.sendMessage(c.token, text), name)
	}
	if msgs := e.messagesBody(c.token); len(msgs) != 4 {
		t.Fatalf("stored %d messages", len(msgs))
	}
}

func testMessageCrisis(t *testing.T, e *env) {
	c := e.intakeClient(nil)
	id := e.clientProfileID(c)

	// A keyword hit: flagged, stored, returned.
	text := "I want to kill myself and nobody knows"
	e.track(text)
	res := e.sendMessage(c.token, text)
	e.expectOK(res, "keyword message")
	if res.body["crisisFlagged"] != true {
		t.Fatalf("keyword text not flagged: %s", res.raw)
	}
	if n := e.count("messages m JOIN message_threads t ON t.id = m.thread_id", "t.client_id = ? AND m.crisis_flagged", id); n != 1 {
		t.Fatalf("flagged message rows: %d", n)
	}
	if msgs := e.messagesBody(c.token); len(msgs) != 1 || msgs[0]["crisisFlagged"] != true || msgs[0]["body"] != text {
		t.Fatalf("flagged message read: %#v", msgs)
	}
	var thread model.MessageThread
	if err := e.db.Where("client_id = ?", id).Take(&thread).Error; err != nil || thread.LastMessageAt == nil {
		t.Fatal("a flagged message must still update the thread")
	}

	// With a key set, a classifier that errors fails open and the insert still commits.
	e.classifier.err = errBoom
	quiet := "a quiet message about the weather"
	res = e.call(routerWithKey, http.MethodPost, "/api/v1/messages", c.token, map[string]any{"body": quiet})
	e.expectOK(res, "classifier error")
	if res.body["crisisFlagged"] != true || len(e.classifier.calls) != 1 {
		t.Fatalf("classifier failure should fail open: %s (%d calls)", res.raw, len(e.classifier.calls))
	}
	if n := len(e.storedBodies(id)); n != 2 {
		t.Fatalf("stored %d messages, want the flagged one and the failed-open one", n)
	}

	// A clear classification is not flagged; a malformed one fails open.
	e.classifier.says(`{"crisis": false}`)
	res = e.call(routerWithKey, http.MethodPost, "/api/v1/messages", c.token, map[string]any{"body": "another ordinary message"})
	e.expectOK(res, "clear message")
	if res.body["crisisFlagged"] != false {
		t.Fatalf("clear message flagged: %s", res.raw)
	}
	e.classifier.says(`maybe`)
	res = e.call(routerWithKey, http.MethodPost, "/api/v1/messages", c.token, map[string]any{"body": "an ambiguous classifier answer"})
	e.expectOK(res, "ambiguous")
	if res.body["crisisFlagged"] != true {
		t.Fatalf("ambiguous classifier should fail open: %s", res.raw)
	}
	if n := len(e.storedBodies(id)); n != 4 {
		t.Fatalf("stored %d messages, want 4", n)
	}
}

// ---- care team

func testCareTeamInbox(t *testing.T, e *env) {
	admin := e.admin()
	a, b, c := e.intakeClient(nil), e.intakeClient(nil), e.intakeClient(nil)
	aID := e.clientProfileID(a)
	e.expectOK(e.sendMessage(a.token, "first from A about the move"), "A1")
	time.Sleep(15 * time.Millisecond)
	e.expectOK(e.sendMessage(a.token, "second from A about sleep"), "A2")
	_ = e.messagesBody(b.token) // a thread with no message yet
	time.Sleep(15 * time.Millisecond)
	e.expectOK(e.sendMessage(c.token, "only message from C"), "C1")
	for _, s := range []string{"first from A about the move", "second from A about sleep", "only message from C"} {
		e.track(s)
	}

	// Gates: only role admin reaches the inbox.
	res := e.do(http.MethodGet, "/api/v1/admin/threads", admin.token, nil)
	e.expectOK(res, "list")
	threads := items(t, res.body["threads"])
	if len(threads) != 3 {
		t.Fatalf("inbox: %s", res.raw)
	}
	for name, token := range map[string]string{"anonymous": "", "client": a.token, "therapist": e.therapist().token, "therapist without 2FA": e.therapistNo2FA().token} {
		e.expectError(e.do(http.MethodGet, "/api/v1/admin/threads", token, nil), http.StatusUnauthorized, "unauthorized", "list as "+name)
		e.expectError(e.do(http.MethodGet, "/api/v1/admin/threads/"+uuid.NewString(), token, nil), http.StatusUnauthorized, "unauthorized", "read as "+name)
		e.expectError(e.do(http.MethodPost, "/api/v1/admin/threads/"+uuid.NewString()+"/replies", token, map[string]any{"body": "hi"}), http.StatusUnauthorized, "unauthorized", "reply as "+name)
	}

	// The list has names and times, never message text, and newest activity first.
	for _, s := range []string{"first from A", "second from A", "only message from C"} {
		if strings.Contains(res.raw, s) {
			t.Fatalf("the inbox leaked message text %q", s)
		}
	}
	if threads[0]["clientName"] != c.name || threads[1]["clientName"] != a.name || threads[2]["clientName"] != b.name || threads[2]["lastMessageAt"] != nil {
		t.Fatalf("inbox order: %s", res.raw)
	}
	if e.count("audit_logs", "1 = 1") != 0 {
		t.Fatal("listing the inbox wrote an audit row")
	}

	// Reading writes one audit row per read and marks client messages read.
	var aThread model.MessageThread
	if err := e.db.Where("client_id = ?", aID).Take(&aThread).Error; err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/admin/threads/" + aThread.ID.String()
	res = e.do(http.MethodGet, path, admin.token, nil)
	e.expectOK(res, "read")
	msgs := items(t, res.body["messages"])
	if len(msgs) != 2 || msgs[0]["body"] != "first from A about the move" || msgs[1]["body"] != "second from A about sleep" ||
		res.body["clientName"] != a.name {
		t.Fatalf("read body: %s", res.raw)
	}
	th := res.body["thread"].(map[string]any)
	if th["id"] != aThread.ID.String() || th["clientId"] != aID.String() || th["lastMessageAt"] == nil || th["createdAt"] == nil {
		t.Fatalf("thread: %#v", th)
	}
	if n := e.auditCount("messages.read", aID); n != 1 {
		t.Fatalf("a read wrote %d audit rows", n)
	}
	var row model.AuditLog
	if err := e.db.Where("subject_client_id = ?", aID).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.ActorUserID != admin.id || row.Action != "messages.read" || row.Detail != nil {
		t.Fatalf("audit row: %+v", row)
	}
	if n := e.count("messages", "thread_id = ? AND sender_role = 'client' AND read_at IS NULL", aThread.ID); n != 0 {
		t.Fatalf("%d client messages left unread", n)
	}
	e.expectOK(e.do(http.MethodGet, path, admin.token, nil), "read again")
	if n := e.auditCount("messages.read", aID); n != 2 {
		t.Fatalf("two reads wrote %d audit rows", n)
	}

	// A missing thread is not found and leaves no row.
	before := e.count("audit_logs", "1 = 1")
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/threads/"+uuid.NewString(), admin.token, nil), http.StatusNotFound, "not_found", "unknown thread")
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/threads/nope", admin.token, nil), http.StatusNotFound, "not_found", "malformed id")
	if e.count("audit_logs", "1 = 1") != before {
		t.Fatal("a read of a missing thread wrote an audit row")
	}
}

func testCareTeamReply(t *testing.T, e *env) {
	admin := e.admin()
	c := e.intakeClient(nil) // preferred locale en
	phone := "+447700900123"
	if err := e.db.Model(&model.User{}).Where("id = ?", c.id).Update("phone", phone).Error; err != nil {
		t.Fatal(err)
	}
	e.expectOK(e.sendMessage(c.token, "hello team, I need guidance"), "client message")
	var thread model.MessageThread
	if err := e.db.Where("client_id = ?", e.clientProfileID(c)).Take(&thread).Error; err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/admin/threads/" + thread.ID.String() + "/replies"

	secret := "Your intake suggests an anxiety plan, details inside"
	e.track(secret)
	e.expectOK(e.do(http.MethodPost, path, admin.token, map[string]any{"body": "  " + secret + "  "}), "reply")
	e.flush()

	stored := e.storedBodies(thread.ClientID)
	if len(stored) != 2 || !strings.HasPrefix(stored[1], "v1:") || strings.Contains(stored[1], "intake") {
		t.Fatalf("reply at rest: %q", stored)
	}
	msgs := e.messagesBody(c.token)
	if len(msgs) != 2 || msgs[1]["senderRole"] != "care_team" || msgs[1]["body"] != secret {
		t.Fatalf("client read: %#v", msgs)
	}
	var sender model.Message
	if err := e.db.Where("thread_id = ? AND sender_role = 'care_team'", thread.ID).Take(&sender).Error; err != nil || sender.SenderUserID != admin.id {
		t.Fatalf("sender: %v", err)
	}

	// The notifier saw where to reach the client and a link, and no body.
	replies, reports := e.notifier.Sent()
	if len(replies) != 1 || len(reports) != 0 {
		t.Fatalf("notices: %d replies, %d reports", len(replies), len(reports))
	}
	n := replies[0]
	if n.Email != c.email || n.Phone != phone || n.Locale != "en" || n.MessagesURL != "https://app.example.test/en/messages" {
		t.Fatalf("reply notice: %+v", n)
	}
	raw, _ := json.Marshal(n)
	for _, leak := range []string{secret, "intake", "anxiety", "hello team"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("the notice payload carries message text %q: %s", leak, raw)
		}
	}

	// Invalid replies change nothing.
	for name, body := range map[string]any{"empty": "", "blank": "   ", "too long": strings.Repeat("a", 4001), "missing": missing{}} {
		payload := map[string]any{"body": body}
		if _, gone := body.(missing); gone {
			payload = map[string]any{}
		}
		e.expectError(e.do(http.MethodPost, path, admin.token, payload), http.StatusBadRequest, "invalid", name)
	}
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/threads/"+uuid.NewString()+"/replies", admin.token, map[string]any{"body": "hi"}), http.StatusBadRequest, "invalid", "unknown thread")
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/threads/nope/replies", admin.token, map[string]any{"body": "hi"}), http.StatusBadRequest, "invalid", "malformed thread id")
	e.flush()
	if len(e.storedBodies(thread.ClientID)) != 2 {
		t.Fatal("an invalid reply was stored")
	}
	if r, _ := e.notifier.Sent(); len(r) != 1 {
		t.Fatal("an invalid reply sent a notice")
	}

	// The request never waits on the provider.
	e.notifier.Hold = make(chan struct{})
	done := make(chan response, 1)
	go func() {
		done <- e.do(http.MethodPost, path, admin.token, map[string]any{"body": "a slow provider must not matter"})
	}()
	select {
	case res := <-done:
		e.expectOK(res, "reply with a stalled notifier")
	case <-time.After(5 * time.Second):
		t.Fatal("the reply waited on the notifier")
	}
	if r, _ := e.notifier.Sent(); len(r) != 1 {
		t.Fatalf("the stalled notice already landed: %d", len(r))
	}
	close(e.notifier.Hold)
	e.flush()
	if r, _ := e.notifier.Sent(); len(r) != 2 {
		t.Fatalf("the released notice was lost: %d", len(r))
	}

	// A provider error is not a reply error.
	e.notifier.Hold, e.notifier.Err = nil, errBoom
	e.expectOK(e.do(http.MethodPost, path, admin.token, map[string]any{"body": "provider is down"}), "reply with a failing notifier")
	e.flush()
	if len(e.storedBodies(thread.ClientID)) != 4 {
		t.Fatal("a failing notifier lost a reply")
	}
}
