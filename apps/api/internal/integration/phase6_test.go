package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
)

// TestPhase6 shares one Postgres across the subtests. Each subtest starts from
// empty product tables, empty settings, and fresh fakes.
func TestPhase6(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		name string
		run  func(*testing.T, *env)
	}{
		{"route gates", testSchedulingGates},
		{"availability replace", testAvailabilityReplace},
		{"availability keeps bookings", testAvailabilityKeepsBookings},
		{"time off cap and validation", testTimeOff},
		{"busy block bounds", testBusyBlockBounds},
		{"busy block caps", testBusyBlockCaps},
		{"busy block does not cancel bookings", testBusyBlockKeepsBookings},
		{"timezone", testTherapistTimezone},
		{"cancellation policy", testCancellationPolicy},
		{"open slots and recurring", testSlotsAndRecurring},
		{"book rejects a non slot", testBookRejectsNonSlot},
		{"book only the selected therapist", testBookSelectedTherapistOnly},
		{"book charges through the default gateway", testBookDefaultGateway},
		{"gateway routing", testGatewayRouting},
		{"credit order", testCreditOrder},
		{"gift codes", testGiftCodes},
		{"package", testPackageBooking},
		{"intro", testIntro},
		{"cancel late and early", testCancel},
		{"cancel refund failure", testCancelRefundFailure},
		{"cancel frees credit unless late", testCancelCredit},
		{"reschedule", testReschedule},
		{"reads", testBookingReads},
		{"earnings", testEarnings},
		{"concurrent booking", testConcurrentBooking},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e.t = t
			e.fresh()
			tc.run(t, e)
		})
	}
	e.t = t
}

// fresh empties the tables the booking tests write and resets every fake.
func (e *env) fresh() {
	e.t.Helper()
	e.reset()
	if err := e.db.Exec(`DELETE FROM system_settings`).Error; err != nil {
		e.t.Fatal(err)
	}
	e.stripe.Reset()
	e.paypal.Reset()
	e.dev.Reset()
	e.ledger.Reset()
	e.rooms.Reset()
}

func (e *env) setting(key string, value any) {
	e.t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		e.t.Fatal(err)
	}
	err = e.db.Exec(`INSERT INTO system_settings ("key", value_json, updated_at) VALUES (?, ?::jsonb, now())
		ON CONFLICT ("key") DO UPDATE SET value_json = EXCLUDED.value_json`, key, string(raw)).Error
	if err != nil {
		e.t.Fatal(err)
	}
}

// allWeek is one window per weekday covering the whole day, so every hour that
// fits a 50-minute session is a slot and the tests do not depend on the clock.
func allWeek() []map[string]any {
	out := make([]map[string]any, 7)
	for d := range out {
		out[d] = map[string]any{"weekday": d, "startMinute": 0, "endMinute": 1440}
	}
	return out
}

func (e *env) openAllWeek(p person) {
	e.t.Helper()
	e.expectOK(e.do(http.MethodPut, "/api/v1/therapist/availability", p.token, map[string]any{"windows": allWeek()}), "open all week")
}

// world is one approved therapist working every hour in UTC, and a client who
// has chosen that therapist.
type world struct {
	th      person
	profile model.TherapistProfile
	client  person
}

func (e *env) newWorld() world {
	e.t.Helper()
	// Prices come from the central single-session plan, not the therapist row.
	// The booking and payout math below is written for a 4000 session.
	e.setSessionPlanPrice(4000)
	th, profile := e.seedTherapist(therapistSpec{timezone: "UTC", price: 4000})
	e.openAllWeek(th)
	return world{th: th, profile: profile, client: e.selectedClient(profile)}
}

// setSessionPlanPrice sets the active single-session plan, which prices every
// session, package unit, and subscription credit.
func (e *env) setSessionPlanPrice(cents int) {
	e.t.Helper()
	res := e.db.Exec(`UPDATE pricing_plans SET price_cents = ? WHERE key = 'single_session'`, cents)
	if res.Error != nil || res.RowsAffected != 1 {
		e.t.Fatalf("set session plan price: %v (%d rows)", res.Error, res.RowsAffected)
	}
}

// selectedClient is a new client with an intake who selected the therapist.
func (e *env) selectedClient(profile model.TherapistProfile) person {
	e.t.Helper()
	c := e.intakeClient(nil)
	e.expectOK(e.do(http.MethodPost, "/api/v1/matches/selection", c.token, map[string]any{"therapistId": profile.ID.String()}), "select")
	return c
}

func (e *env) slots(c person, therapistID uuid.UUID) []int64 {
	e.t.Helper()
	res := e.do(http.MethodGet, "/api/v1/therapists/"+therapistID.String()+"/slots", c.token, nil)
	e.expectOK(res, "slots")
	items, ok := res.body["startsAtMs"].([]any)
	if !ok {
		e.t.Fatalf("slots body: %s", res.raw)
	}
	out := make([]int64, len(items))
	for i, v := range items {
		out[i] = int64(v.(float64))
	}
	return out
}

// slotAfter is the first open slot at least d from now.
func (e *env) slotAfter(slots []int64, d time.Duration) int64 {
	e.t.Helper()
	min := time.Now().Add(d).UnixMilli()
	for _, ms := range slots {
		if ms >= min {
			return ms
		}
	}
	e.t.Fatalf("no slot at least %s out", d)
	return 0
}

func (e *env) bookBody(w world, ms int64, over map[string]any) map[string]any {
	return merge(map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": ms}, over)
}

func (e *env) bookingRow(id string) model.Booking {
	e.t.Helper()
	var b model.Booking
	if err := e.db.Where("id = ?", id).Take(&b).Error; err != nil {
		e.t.Fatal(err)
	}
	return b
}

func (e *env) bookingCount(clientID uuid.UUID) int64 {
	e.t.Helper()
	var n int64
	if err := e.db.Model(&model.Booking{}).Where("client_id = ?", clientID).Count(&n).Error; err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) clientProfileID(p person) uuid.UUID { return e.clientProfile(p.id).ID }

func (e *env) bookingID(res response) string {
	e.t.Helper()
	id, ok := res.body["bookingId"].(string)
	if !ok {
		e.t.Fatalf("no bookingId: %s", res.raw)
	}
	return id
}

// longNote is 81 characters, one over the cap.
const longNote = "012345678901234567890123456789012345678901234567890123456789012345678901234567890"

func localDate(ms int64) string { return time.UnixMilli(ms).UTC().Format("2006-01-02") }

func testSchedulingGates(t *testing.T, e *env) {
	w := e.newWorld()
	noTwoFactor := e.therapistNo2FA()
	admin := e.admin()
	cases := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/therapist/bookings", nil},
		{http.MethodGet, "/api/v1/therapist/earnings", nil},
		{http.MethodGet, "/api/v1/therapist/availability", nil},
		{http.MethodPut, "/api/v1/therapist/availability", map[string]any{"windows": []any{}}},
		{http.MethodPost, "/api/v1/therapist/time-off", map[string]any{"startDate": "2030-01-01", "endDate": "2030-01-02"}},
		{http.MethodDelete, "/api/v1/therapist/time-off/" + uuid.NewString(), nil},
		{http.MethodPost, "/api/v1/therapist/busy-blocks", map[string]any{"date": "2030-01-01", "startMinute": 60, "endMinute": 120}},
		{http.MethodDelete, "/api/v1/therapist/busy-blocks/" + uuid.NewString(), nil},
		{http.MethodPut, "/api/v1/therapist/timezone", map[string]any{"timezone": "UTC"}},
		{http.MethodPut, "/api/v1/therapist/cancellation-policy", map[string]any{"windowHours": 24}},
	}
	for _, tc := range cases {
		for name, token := range map[string]string{"none": "", "client": w.client.token, "admin": admin.token, "therapist without 2FA": noTwoFactor.token} {
			e.expectError(e.do(tc.method, tc.path, token, tc.body), http.StatusUnauthorized, "unauthorized", tc.method+" "+tc.path+" as "+name)
		}
	}
	clientOnly := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/therapists/" + w.profile.ID.String() + "/slots"},
		{http.MethodGet, "/api/v1/therapists/" + w.profile.ID.String() + "/recurring"},
		{http.MethodGet, "/api/v1/bookings?scope=upcoming"},
		{http.MethodPost, "/api/v1/bookings"},
		{http.MethodPost, "/api/v1/bookings/intro"},
		{http.MethodPost, "/api/v1/bookings/" + uuid.NewString() + "/reschedule"},
	}
	for _, tc := range clientOnly {
		for name, token := range map[string]string{"none": "", "therapist": w.th.token, "admin": admin.token} {
			e.expectError(e.do(tc.method, tc.path, token, map[string]any{}), http.StatusUnauthorized, "unauthorized", tc.method+" "+tc.path+" as "+name)
		}
	}
	for method, path := range map[string]string{http.MethodGet: "/api/v1/bookings/" + uuid.NewString(), http.MethodPost: "/api/v1/bookings/" + uuid.NewString() + "/cancel"} {
		e.expectError(e.do(method, path, "", nil), http.StatusUnauthorized, "unauthorized", "anonymous "+method+" "+path)
	}
}

func testAvailabilityReplace(t *testing.T, e *env) {
	th, _ := e.seedTherapist(therapistSpec{timezone: "UTC"})
	put := func(windows any) response {
		return e.do(http.MethodPut, "/api/v1/therapist/availability", th.token, map[string]any{"windows": windows})
	}
	win := func(day, start, end int) map[string]any {
		return map[string]any{"weekday": day, "startMinute": start, "endMinute": end}
	}

	e.expectOK(put([]any{win(1, 540, 780), win(1, 900, 1080), win(2, 0, 1440)}), "valid set")
	view := e.do(http.MethodGet, "/api/v1/therapist/availability", th.token, nil)
	e.expectOK(view, "availability")
	if view.body["timezone"] != "UTC" || view.body["cancellationWindowHours"] != float64(24) {
		t.Fatalf("zone and policy: %s", view.raw)
	}
	if got := len(view.body["windows"].([]any)); got != 3 {
		t.Fatalf("windows %d", got)
	}
	if len(view.body["timeOff"].([]any)) != 0 || len(view.body["busyBlocks"].([]any)) != 0 {
		t.Fatalf("empty lists are []: %s", view.raw)
	}

	// Windows that touch are not an overlap.
	e.expectOK(put([]any{win(3, 540, 600), win(3, 600, 660)}), "touching windows")

	rejected := map[string]any{
		"overlap":              []any{win(1, 540, 780), win(1, 700, 900)},
		"contained":            []any{win(1, 0, 1000), win(1, 100, 200)},
		"five on one weekday":  []any{win(4, 0, 60), win(4, 120, 180), win(4, 240, 300), win(4, 360, 420), win(4, 480, 540)},
		"start equals end":     []any{win(1, 600, 600)},
		"start after end":      []any{win(1, 700, 600)},
		"weekday out of range": []any{win(7, 0, 60)},
		"negative weekday":     []any{win(-1, 0, 60)},
		"minute above a day":   []any{win(1, 0, 1441)},
		"negative minute":      []any{win(1, -1, 60)},
		"not a list":           "monday",
		"null":                 nil,
		"fractional minute":    []any{map[string]any{"weekday": 1, "startMinute": 0.5, "endMinute": 60}},
	}
	for name, windows := range rejected {
		e.expectError(put(windows), http.StatusBadRequest, "invalid", name)
	}
	// 29 windows (4 on each of six days plus 5 on one) cannot pass; 28 can.
	var many []any
	for d := 0; d < 7; d++ {
		for i := 0; i < 4; i++ {
			many = append(many, win(d, i*100, i*100+50))
		}
	}
	e.expectOK(put(many), "28 windows, four per weekday")
	e.expectError(put(append(many, win(0, 1000, 1100))), http.StatusBadRequest, "invalid", "29 windows")
	e.expectError(e.do(http.MethodPut, "/api/v1/therapist/availability", th.token, map[string]any{}), http.StatusBadRequest, "invalid", "missing windows")

	// A rejected body leaves the stored set alone; an empty list clears it.
	view = e.do(http.MethodGet, "/api/v1/therapist/availability", th.token, nil)
	if got := len(view.body["windows"].([]any)); got != 28 {
		t.Fatalf("rejected writes changed the set: %d", got)
	}
	e.expectOK(put([]any{}), "empty set")
	view = e.do(http.MethodGet, "/api/v1/therapist/availability", th.token, nil)
	if got := len(view.body["windows"].([]any)); got != 0 {
		t.Fatalf("empty set kept %d windows", got)
	}
}

func testAvailabilityKeepsBookings(t *testing.T, e *env) {
	w := e.newWorld()
	ms := e.slotAfter(e.slots(w.client, w.profile.ID), 80*time.Hour)
	e.expectOK(e.do(http.MethodPost, "/api/v1/bookings", w.client.token, e.bookBody(w, ms, map[string]any{"gateway": "manual"})), "book")

	// The therapist closes every window. The booking stays.
	e.expectOK(e.do(http.MethodPut, "/api/v1/therapist/availability", w.th.token, map[string]any{"windows": []any{}}), "clear")
	var b model.Booking
	if err := e.db.Where("client_id = ?", e.clientProfileID(w.client)).Take(&b).Error; err != nil {
		t.Fatal(err)
	}
	if b.Status != "confirmed" || b.StartsAt.UnixMilli() != ms {
		t.Fatalf("availability replace touched a booking: %+v", b)
	}
	if got := e.slots(w.client, w.profile.ID); len(got) != 0 {
		t.Fatalf("no windows means no slots: %d", len(got))
	}
}

func testTimeOff(t *testing.T, e *env) {
	w := e.newWorld()
	post := func(body map[string]any) response {
		return e.do(http.MethodPost, "/api/v1/therapist/time-off", w.th.token, body)
	}
	day := func(offset int) string { return time.Now().UTC().AddDate(0, 0, offset).Format("2006-01-02") }

	for name, body := range map[string]map[string]any{
		"end before start":  {"startDate": "2031-02-02", "endDate": "2031-02-01"},
		"not a date":        {"startDate": "soon", "endDate": "2031-02-01"},
		"impossible date":   {"startDate": "2031-13-45", "endDate": "2031-13-46"},
		"missing end":       {"startDate": "2031-02-01"},
		"note over 80":      {"startDate": "2031-02-01", "endDate": "2031-02-01", "note": longNote},
		"time with a clock": {"startDate": "2031-02-01T10:00", "endDate": "2031-02-02"},
	} {
		e.expectError(post(body), http.StatusBadRequest, "invalid", name)
	}

	for i := 0; i < 40; i++ {
		e.expectOK(post(map[string]any{"startDate": day(60 + i), "endDate": day(60 + i), "note": "away"}), fmt.Sprintf("range %d", i+1))
	}
	e.expectError(post(map[string]any{"startDate": day(200), "endDate": day(201)}), http.StatusConflict, "too_many", "41st range")

	view := e.do(http.MethodGet, "/api/v1/therapist/availability", w.th.token, nil)
	list := view.body["timeOff"].([]any)
	if len(list) != 40 {
		t.Fatalf("time off %d", len(list))
	}
	first := list[0].(map[string]any)
	if first["startDate"] != day(60) || first["note"] != "away" || first["id"] == "" {
		t.Fatalf("time off row: %v", first)
	}

	// Removing one frees a place. Removing an id that is absent, or someone else's, still succeeds.
	id := first["id"].(string)
	other, _ := e.seedTherapist(therapistSpec{timezone: "UTC"})
	e.expectOK(e.do(http.MethodDelete, "/api/v1/therapist/time-off/"+id, other.token, nil), "another therapist's id")
	if n := len(e.do(http.MethodGet, "/api/v1/therapist/availability", w.th.token, nil).body["timeOff"].([]any)); n != 40 {
		t.Fatalf("a foreign delete removed a row: %d", n)
	}
	e.expectOK(e.do(http.MethodDelete, "/api/v1/therapist/time-off/"+id, w.th.token, nil), "own id")
	e.expectOK(e.do(http.MethodDelete, "/api/v1/therapist/time-off/"+id, w.th.token, nil), "absent id")
	e.expectError(e.do(http.MethodDelete, "/api/v1/therapist/time-off/not-a-uuid", w.th.token, nil), http.StatusBadRequest, "invalid", "bad id")
	e.expectOK(post(map[string]any{"startDate": day(200), "endDate": day(201)}), "after a removal")
}

func testBusyBlockBounds(t *testing.T, e *env) {
	w := e.newWorld()
	post := func(body map[string]any) response {
		return e.do(http.MethodPost, "/api/v1/therapist/busy-blocks", w.th.token, body)
	}
	day := func(offset int) string { return time.Now().UTC().AddDate(0, 0, offset).Format("2006-01-02") }
	block := func(date string, start, end int) map[string]any {
		return map[string]any{"date": date, "startMinute": start, "endMinute": end}
	}

	e.expectError(post(block(day(-2), 600, 660)), http.StatusBadRequest, "past", "two days ago")
	e.expectError(post(block(day(366+1), 600, 660)), http.StatusBadRequest, "too_far", "past the horizon")
	e.expectOK(post(block(day(364), 600, 660)), "inside the horizon")
	for name, body := range map[string]map[string]any{
		"start equals end": block(day(3), 600, 600),
		"start after end":  block(day(3), 700, 600),
		"minute too big":   block(day(3), 0, 1441),
		"negative":         block(day(3), -5, 60),
		"bad date":         block("3 May", 600, 700),
		"bad reason":       merge(block(day(3), 600, 700), map[string]any{"reason": "holiday"}),
		"long note":        merge(block(day(3), 600, 700), map[string]any{"note": longNote}),
	} {
		e.expectError(post(body), http.StatusBadRequest, "invalid", name)
	}

	e.expectOK(post(block(day(5), 600, 720)), "first block")
	e.expectError(post(block(day(5), 700, 800)), http.StatusConflict, "overlap", "overlaps the tail")
	e.expectError(post(block(day(5), 500, 601)), http.StatusConflict, "overlap", "overlaps the head")
	e.expectError(post(block(day(5), 610, 620)), http.StatusConflict, "overlap", "inside")
	e.expectOK(post(block(day(5), 720, 780)), "touching block")
	e.expectOK(post(block(day(6), 600, 720)), "same minutes, another day")
	e.expectOK(post(merge(block(day(7), 600, 720), map[string]any{"reason": "own_client", "note": "  private  "})), "reason and note")

	view := e.do(http.MethodGet, "/api/v1/therapist/availability", w.th.token, nil)
	var found map[string]any
	for _, item := range view.body["busyBlocks"].([]any) {
		m := item.(map[string]any)
		if m["date"] == day(7) {
			found = m
		}
	}
	if found == nil || found["reason"] != "own_client" || found["note"] != "private" || found["startMinute"] != float64(600) {
		t.Fatalf("busy block row: %v", found)
	}

	// A block can be removed, and removing a missing or foreign id still succeeds.
	id := found["id"].(string)
	other, _ := e.seedTherapist(therapistSpec{timezone: "UTC"})
	e.expectOK(e.do(http.MethodDelete, "/api/v1/therapist/busy-blocks/"+id, other.token, nil), "foreign id")
	e.expectOK(e.do(http.MethodDelete, "/api/v1/therapist/busy-blocks/"+id, w.th.token, nil), "own id")
	e.expectOK(e.do(http.MethodDelete, "/api/v1/therapist/busy-blocks/"+id, w.th.token, nil), "absent id")
	e.expectError(e.do(http.MethodDelete, "/api/v1/therapist/busy-blocks/nope", w.th.token, nil), http.StatusBadRequest, "invalid", "bad id")

	// A block in the therapist's own "today" is allowed even when UTC has moved on:
	// the check is in the therapist's zone.
	th, _ := e.seedTherapist(therapistSpec{timezone: "Pacific/Kiritimati"}) // UTC+14
	today, _ := time.LoadLocation("Pacific/Kiritimati")
	local := time.Now().In(today).Format("2006-01-02")
	e.expectOK(e.do(http.MethodPost, "/api/v1/therapist/busy-blocks", th.token, block(local, 600, 660)), "today in the therapist's zone")
	yesterday := time.Now().In(today).AddDate(0, 0, -1).Format("2006-01-02")
	e.expectError(e.do(http.MethodPost, "/api/v1/therapist/busy-blocks", th.token, block(yesterday, 600, 660)), http.StatusBadRequest, "past", "yesterday in that zone")
}

func testBusyBlockCaps(t *testing.T, e *env) {
	w := e.newWorld()
	// 200 future blocks, inserted directly: the cap counts blocks from today on.
	rows := make([]model.BusyBlock, 0, 200)
	for i := 0; i < 200; i++ {
		rows = append(rows, model.BusyBlock{
			ID: uuid.New(), TherapistID: w.profile.ID, Date: time.Now().UTC().AddDate(0, 0, 10+i).Truncate(24 * time.Hour),
			StartMinute: 60, EndMinute: 120, Reason: "other", CreatedAt: time.Now().UTC(),
		})
	}
	if err := e.db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	day := time.Now().UTC().AddDate(0, 0, 300).Format("2006-01-02")
	e.expectError(e.do(http.MethodPost, "/api/v1/therapist/busy-blocks", w.th.token,
		map[string]any{"date": day, "startMinute": 600, "endMinute": 660}), http.StatusConflict, "too_many", "201st block")

	// Past blocks do not count toward the cap.
	if err := e.db.Exec(`UPDATE busy_blocks SET date = date - 400 WHERE id = ?`, rows[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	e.expectOK(e.do(http.MethodPost, "/api/v1/therapist/busy-blocks", w.th.token,
		map[string]any{"date": day, "startMinute": 600, "endMinute": 660}), "after one block aged out")
}

func testBusyBlockKeepsBookings(t *testing.T, e *env) {
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	ms := e.slotAfter(slots, 80*time.Hour)
	e.expectOK(e.do(http.MethodPost, "/api/v1/bookings", w.client.token, e.bookBody(w, ms, map[string]any{"gateway": "manual"})), "confirmed booking")
	// A pending one on another day, inside the same block's neighbour.
	other := e.selectedClient(w.profile)
	ms2 := e.slotAfter(slots, 30*time.Hour)
	pending := e.do(http.MethodPost, "/api/v1/bookings", other.token, e.bookBody(w, ms2, nil))
	e.expectOK(pending, "pending booking")

	start := time.UnixMilli(ms).UTC()
	minute := start.Hour()*60 + start.Minute()
	from := minute - 30
	if from < 0 {
		from = 0
	}
	res := e.do(http.MethodPost, "/api/v1/therapist/busy-blocks", w.th.token, map[string]any{
		"date": localDate(ms), "startMinute": from, "endMinute": minute + 20, "reason": "other_clinic",
	})
	e.expectOK(res, "block over the booking")
	if res.body["bookedInside"] != float64(1) {
		t.Fatalf("bookedInside: %s", res.raw)
	}
	b := e.bookingRow(e.bookingIDFor(w.client))
	if b.Status != "confirmed" || b.PaymentStatus != "unpaid" {
		t.Fatalf("a busy block cancelled or changed a booking: %+v", b)
	}
	// The block removes the slot from what clients are offered.
	for _, s := range e.slots(w.client, w.profile.ID) {
		if s == ms {
			t.Fatal("a blocked slot is still open")
		}
	}

	// A block that ends exactly where the session starts does not touch it.
	start2 := time.UnixMilli(ms2).UTC()
	minute2 := start2.Hour()*60 + start2.Minute()
	if minute2 >= 60 {
		touching := e.do(http.MethodPost, "/api/v1/therapist/busy-blocks", w.th.token, map[string]any{
			"date": localDate(ms2), "startMinute": minute2 - 60, "endMinute": minute2,
		})
		e.expectOK(touching, "block that ends at the start")
		if touching.body["bookedInside"] != float64(0) {
			t.Fatalf("a block ending at the start counted the session: %s", touching.raw)
		}
	}
	// A block over the pending hold counts it too, and cancels nothing.
	over := e.do(http.MethodPost, "/api/v1/therapist/busy-blocks", w.th.token, map[string]any{
		"date": localDate(ms2), "startMinute": minute2, "endMinute": minute2 + 30,
	})
	e.expectOK(over, "block over the pending booking")
	if over.body["bookedInside"] != float64(1) {
		t.Fatalf("pending booking not counted: %s", over.raw)
	}
	if got := e.bookingRow(e.bookingID(pending)); got.Status != "pending" {
		t.Fatalf("pending booking changed: %s", got.Status)
	}
}

// bookingIDFor is the only booking of a client.
func (e *env) bookingIDFor(c person) string {
	e.t.Helper()
	var b model.Booking
	if err := e.db.Where("client_id = ?", e.clientProfileID(c)).Order("created_at ASC").Take(&b).Error; err != nil {
		e.t.Fatal(err)
	}
	return b.ID.String()
}

func testTherapistTimezone(t *testing.T, e *env) {
	w := e.newWorld()
	put := func(zone any) response {
		return e.do(http.MethodPut, "/api/v1/therapist/timezone", w.th.token, map[string]any{"timezone": zone})
	}
	e.expectError(put("Mars/Olympus"), http.StatusBadRequest, "invalid", "unknown zone")
	e.expectError(put("Local"), http.StatusBadRequest, "invalid", "Local")
	e.expectError(put(""), http.StatusBadRequest, "invalid", "empty")
	e.expectError(put(nil), http.StatusBadRequest, "invalid", "null")

	slots := e.slots(w.client, w.profile.ID)
	ms := e.slotAfter(slots, 80*time.Hour)
	book := e.do(http.MethodPost, "/api/v1/bookings", w.client.token, e.bookBody(w, ms, map[string]any{"gateway": "manual"}))
	e.expectOK(book, "book")

	e.expectOK(put("Asia/Tehran"), "Tehran")
	if got := e.therapistProfile(w.th.id).Timezone; got != "Asia/Tehran" {
		t.Fatalf("zone %q", got)
	}
	// Windows are wall-clock, so the offered instants moved with the zone, while the booked instant did not.
	if got := e.bookingRow(e.bookingID(book)).StartsAt.UnixMilli(); got != ms {
		t.Fatalf("a zone change moved a booked instant: %d vs %d", got, ms)
	}
	after := e.slots(w.client, w.profile.ID)
	tehran, _ := time.LoadLocation("Asia/Tehran")
	for _, s := range after {
		local := time.UnixMilli(s).In(tehran)
		if local.Minute() != 0 {
			t.Fatalf("slot %s is not on a Tehran hour", local)
		}
	}
	// The booked instant stays blocked after the move.
	for _, s := range after {
		if s == ms {
			t.Fatal("the booked instant came back as a slot")
		}
	}
}

func testCancellationPolicy(t *testing.T, e *env) {
	w := e.newWorld()
	put := func(hours any) response {
		return e.do(http.MethodPut, "/api/v1/therapist/cancellation-policy", w.th.token, map[string]any{"windowHours": hours})
	}
	for name, v := range map[string]any{"negative": -1, "above a week": 169, "fraction": 1.5, "string": "24", "null": nil} {
		e.expectError(put(v), http.StatusBadRequest, "invalid", name)
	}
	e.expectError(e.do(http.MethodPut, "/api/v1/therapist/cancellation-policy", w.th.token, map[string]any{}), http.StatusBadRequest, "invalid", "missing")
	for _, h := range []int{0, 168, 48} {
		e.expectOK(put(h), fmt.Sprintf("%d hours", h))
		if got := e.therapistProfile(w.th.id).CancellationWindowHours; got != int32(h) {
			t.Fatalf("window %d, want %d", got, h)
		}
	}
}

func testSlotsAndRecurring(t *testing.T, e *env) {
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	if len(slots) == 0 {
		t.Fatal("an all-week therapist has slots")
	}
	now := time.Now()
	for i, ms := range slots {
		at := time.UnixMilli(ms)
		if at.Before(now.Add(2*time.Hour - time.Second)) {
			t.Fatalf("slot %s is inside the 2 hour lead time", at)
		}
		if at.UTC().Minute() != 0 {
			t.Fatalf("slot %s is off the hour", at)
		}
		if i > 0 && ms <= slots[i-1] {
			t.Fatal("slots are not strictly ascending")
		}
		if at.After(now.AddDate(0, 0, 16)) {
			t.Fatalf("slot %s is past the 14 day horizon", at)
		}
	}

	res := e.do(http.MethodGet, "/api/v1/therapists/"+w.profile.ID.String()+"/slots", w.client.token, nil)
	th := res.body["therapist"].(map[string]any)
	for _, key := range []string{"id", "name", "nameFa", "headline", "timezone", "sessionPriceCents", "currency", "cancellationWindowHours"} {
		if _, ok := th[key]; !ok {
			t.Errorf("therapist block is missing %q", key)
		}
	}
	if th["id"] != w.profile.ID.String() || th["timezone"] != "UTC" || th["sessionPriceCents"] != float64(4000) || th["cancellationWindowHours"] != float64(24) {
		t.Fatalf("therapist block: %v", th)
	}

	// Only approved therapists can be viewed.
	pending, pendingRow := e.seedTherapist(therapistSpec{status: "pending", timezone: "UTC"})
	_ = pending
	e.expectError(e.do(http.MethodGet, "/api/v1/therapists/"+pendingRow.ID.String()+"/slots", w.client.token, nil), http.StatusNotFound, "not_found", "pending therapist")
	e.expectError(e.do(http.MethodGet, "/api/v1/therapists/"+uuid.NewString()+"/slots", w.client.token, nil), http.StatusNotFound, "not_found", "unknown therapist")
	e.expectError(e.do(http.MethodGet, "/api/v1/therapists/nope/slots", w.client.token, nil), http.StatusNotFound, "not_found", "bad id")

	// Time off removes every slot on its dates.
	target := localDate(slots[len(slots)-1])
	e.expectOK(e.do(http.MethodPost, "/api/v1/therapist/time-off", w.th.token, map[string]any{"startDate": target, "endDate": target}), "time off")
	for _, ms := range e.slots(w.client, w.profile.ID) {
		if localDate(ms) == target {
			t.Fatalf("slot %d on a time-off date", ms)
		}
	}

	// A booked slot leaves the list for the next client too.
	slots = e.slots(w.client, w.profile.ID)
	ms := e.slotAfter(slots, 5*time.Hour)
	e.expectOK(e.do(http.MethodPost, "/api/v1/bookings", w.client.token, e.bookBody(w, ms, nil)), "book")
	for _, s := range e.slots(w.client, w.profile.ID) {
		if s == ms {
			t.Fatal("a booked slot is still offered")
		}
	}

	// Recurring: one entry per current open slot, four weekly occurrences each.
	open := e.slots(w.client, w.profile.ID)
	rec := e.do(http.MethodGet, "/api/v1/therapists/"+w.profile.ID.String()+"/recurring", w.client.token, nil)
	e.expectOK(rec, "recurring map")
	bySlot := rec.body["seriesBySlot"].(map[string]any)
	if len(bySlot) != len(open) {
		t.Fatalf("series for %d slots, want %d", len(bySlot), len(open))
	}
	first := open[0]
	series := bySlot[fmt.Sprint(first)].([]any)
	if len(series) != 4 || series[0].(map[string]any)["startsAtMs"] != float64(first) || series[0].(map[string]any)["available"] != true {
		t.Fatalf("series: %v", series)
	}
	// The weekly step is local +7 days. In UTC that is exactly a week.
	for i, item := range series {
		if got := int64(item.(map[string]any)["startsAtMs"].(float64)); got != first+int64(i)*7*24*3600*1000 {
			t.Fatalf("occurrence %d at %d", i, got)
		}
	}

	one := e.do(http.MethodGet, fmt.Sprintf("/api/v1/therapists/%s/recurring?startsAtMs=%d", w.profile.ID, ms), w.client.token, nil)
	e.expectOK(one, "recurring anchor")
	occ := one.body["occurrences"].([]any)
	if len(occ) != 4 || occ[0].(map[string]any)["available"] != false {
		t.Fatalf("the booked anchor is not available: %v", occ)
	}
	if occ[1].(map[string]any)["available"] != true {
		t.Fatalf("the following weeks are free: %v", occ)
	}
	for _, bad := range []string{"0", "-5", "abc", "1.5", ""} {
		e.expectError(e.do(http.MethodGet, "/api/v1/therapists/"+w.profile.ID.String()+"/recurring?startsAtMs="+bad, w.client.token, nil),
			http.StatusBadRequest, "invalid", "startsAtMs="+bad)
	}
	e.expectError(e.do(http.MethodGet, "/api/v1/therapists/"+uuid.NewString()+"/recurring", w.client.token, nil), http.StatusNotFound, "not_found", "unknown therapist")
}

func testConcurrentBooking(t *testing.T, e *env) {
	w := e.newWorld()
	ms := e.slotAfter(e.slots(w.client, w.profile.ID), 80*time.Hour)
	const racers = 6
	clients := make([]person, racers)
	for i := range clients {
		clients[i] = e.selectedClient(w.profile)
	}
	results := make([]response, racers)
	var wg sync.WaitGroup
	for i := range clients {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = e.call(routerNoKey, http.MethodPost, "/api/v1/bookings", clients[i].token,
				map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": ms, "gateway": "manual"})
		}(i)
	}
	wg.Wait()
	won, lost := 0, 0
	for _, r := range results {
		switch {
		case r.code == http.StatusOK && r.body["ok"] == true:
			won++
		case r.code == http.StatusConflict && r.body["error"] == "slot_taken":
			lost++
		default:
			t.Fatalf("unexpected result: %d %s", r.code, r.raw)
		}
	}
	if won != 1 || lost != racers-1 {
		t.Fatalf("%d won and %d lost, want exactly one winner", won, lost)
	}
	var n int64
	if err := e.db.Model(&model.Booking{}).Where("therapist_id = ? AND starts_at = ?", w.profile.ID, time.UnixMilli(ms).UTC()).Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("%d bookings hold the slot (err %v)", n, err)
	}

	// One client racing two intro bookings keeps one intro.
	c := e.selectedClient(w.profile)
	open := e.slots(c, w.profile.ID)
	a, b := e.slotAfter(open, 6*time.Hour), e.slotAfter(open, 30*time.Hour)
	var introResults [2]response
	for i, at := range []int64{a, b} {
		wg.Add(1)
		go func(i int, at int64) {
			defer wg.Done()
			introResults[i] = e.call(routerNoKey, http.MethodPost, "/api/v1/bookings/intro", c.token,
				map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": at})
		}(i, at)
	}
	wg.Wait()
	okCount := 0
	for _, r := range introResults {
		if r.code == http.StatusOK {
			okCount++
		} else if r.code != http.StatusConflict || r.body["error"] != "intro_used" {
			t.Fatalf("unexpected intro result: %d %s", r.code, r.raw)
		}
	}
	if okCount != 1 {
		t.Fatalf("%d intros succeeded, want 1", okCount)
	}
}
