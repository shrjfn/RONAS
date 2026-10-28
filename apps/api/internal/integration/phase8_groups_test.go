package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
)

func (e *env) join(token string, groupID uuid.UUID, body any) response {
	return e.do(http.MethodPost, "/api/v1/groups/"+groupID.String()+"/join", token, body)
}

func (e *env) leave(token string, groupID uuid.UUID) response {
	return e.do(http.MethodPost, "/api/v1/groups/"+groupID.String()+"/leave", token, nil)
}

func (e *env) membership(groupID, clientID uuid.UUID) (model.GroupMembership, bool) {
	e.t.Helper()
	var m model.GroupMembership
	err := e.db.Where("group_id = ? AND client_id = ?", groupID, clientID).Take(&m).Error
	if err != nil {
		return m, false
	}
	return m, true
}

func (e *env) seats(groupID uuid.UUID) int64 {
	return e.count("group_memberships", "group_id = ?", groupID)
}

func groupBody(over map[string]any) map[string]any {
	return merge(map[string]any{"track": "anxiety", "title": "Calm in the first year abroad"}, over)
}

func testGroupCreate(t *testing.T, e *env) {
	th, row := e.seedTherapist(therapistSpec{})
	pending, _ := e.seedTherapist(therapistSpec{status: "pending"})
	inReview, _ := e.seedTherapist(therapistSpec{status: "in_review"})
	post := func(token string, body any) response { return e.do(http.MethodPost, "/api/v1/groups", token, body) }

	for name, token := range map[string]string{
		"anonymous": "", "client": e.intakeClient(nil).token, "admin": e.admin().token, "therapist without 2FA": e.therapistNo2FA().token,
		"pending therapist": pending.token, "therapist in review": inReview.token,
	} {
		e.expectError(post(token, groupBody(nil)), http.StatusUnauthorized, "unauthorized", name)
	}
	if n := e.count("therapy_groups", "1 = 1"); n != 0 {
		t.Fatalf("a refused caller created %d groups", n)
	}

	// Defaults: eight seats, free, the therapist's currency, no curriculum.
	res := post(th.token, groupBody(nil))
	e.expectOK(res, "defaults")
	var g model.TherapyGroup
	if err := e.db.Where("id = ?", res.body["groupId"]).Take(&g).Error; err != nil {
		t.Fatal(err)
	}
	if g.Capacity != 8 || g.PriceCents != 0 || g.Currency != row.Currency || !g.IsOpen || g.FacilitatorID != row.ID ||
		g.Title != "Calm in the first year abroad" || g.TitleFa != nil || g.Description != nil || string(g.Curriculum) != "[]" {
		t.Fatalf("defaults: %+v", g)
	}

	for name, over := range map[string]map[string]any{
		"unknown track":         {"track": "family"},
		"missing track":         {"track": missing{}},
		"short title":           {"title": "ab"},
		"long title":            {"title": strings.Repeat("t", 121)},
		"blank title":           {"title": "   "},
		"long Persian title":    {"titleFa": strings.Repeat("\u06cc", 121)},
		"long description":      {"description": strings.Repeat("d", 1001)},
		"long Persian desc":     {"descriptionFa": strings.Repeat("d", 1001)},
		"capacity one":          {"capacity": 1},
		"capacity zero":         {"capacity": 0},
		"capacity thirteen":     {"capacity": 13},
		"capacity fractional":   {"capacity": 2.5},
		"negative price":        {"priceCents": -1},
		"price over cap":        {"priceCents": 50001},
		"fractional price":      {"priceCents": 10.5},
		"seventeen steps":       {"curriculum": steps(17)},
		"an empty step":         {"curriculum": []map[string]any{{"title": "  ", "titleFa": nil}}},
		"a long step":           {"curriculum": []map[string]any{{"title": strings.Repeat("s", 201), "titleFa": nil}}},
		"a long Persian step":   {"curriculum": []map[string]any{{"title": "ok", "titleFa": strings.Repeat("s", 201)}}},
		"a step that is a text": {"curriculum": []string{"week one"}},
		"curriculum not a list": {"curriculum": "weekly"},
	} {
		e.expectError(post(th.token, groupBody(over)), http.StatusBadRequest, "invalid", name)
	}
	e.expectError(post(th.token, "{nope"), http.StatusBadRequest, "invalid", "malformed JSON")
	if n := e.count("therapy_groups", "1 = 1"); n != 1 {
		t.Fatalf("invalid bodies created groups: %d", n)
	}

	// Every boundary is accepted. Empty optional text is stored as null.
	for name, over := range map[string]map[string]any{
		"capacity two": {"capacity": 2}, "capacity twelve": {"capacity": 12}, "top price": {"priceCents": 50000},
		"sixteen steps": {"curriculum": steps(16)}, "short title": {"title": "abc"},
		"every track": {"track": "migration"},
	} {
		e.expectOK(post(th.token, groupBody(over)), name)
	}
	for _, track := range []string{"depression", "relationships"} {
		e.expectOK(post(th.token, groupBody(map[string]any{"track": track})), track)
	}
	res = post(th.token, groupBody(map[string]any{
		"titleFa": "", "description": "  A weekly circle.  ", "descriptionFa": "  ", "capacity": 4, "priceCents": 2500,
		"curriculum": []map[string]any{{"title": " Week one ", "titleFa": ""}, {"title": "Week two", "titleFa": " \u0647\u0641\u062a\u0647 "}},
	}))
	e.expectOK(res, "optional text")
	g = model.TherapyGroup{}
	if err := e.db.Where("id = ?", res.body["groupId"]).Take(&g).Error; err != nil {
		t.Fatal(err)
	}
	var curriculum []map[string]any
	if err := json.Unmarshal(g.Curriculum, &curriculum); err != nil {
		t.Fatal(err)
	}
	if g.TitleFa != nil || g.DescriptionFa != nil || g.Description == nil || *g.Description != "A weekly circle." || g.Capacity != 4 || g.PriceCents != 2500 ||
		len(curriculum) != 2 || curriculum[0]["title"] != "Week one" || curriculum[0]["titleFa"] != nil || curriculum[1]["titleFa"] != "\u0647\u0641\u062a\u0647" {
		t.Fatalf("stored group: %+v %s", g, g.Curriculum)
	}
}

func steps(n int) []map[string]any {
	out := make([]map[string]any, n)
	for i := range out {
		out[i] = map[string]any{"title": "Step", "titleFa": nil}
	}
	return out
}

func testGroupSchedule(t *testing.T, e *env) {
	th, row := e.seedTherapist(therapistSpec{})
	other, _ := e.seedTherapist(therapistSpec{})
	pending, pendingRow := e.seedTherapist(therapistSpec{status: "pending"})
	g := e.seedGroup(row, 8, 0, true)
	pendingGroup := e.seedGroup(pendingRow, 8, 0, true)
	path := "/api/v1/groups/" + g.ID.String() + "/sessions"
	at := time.Now().Add(2 * time.Hour).Truncate(time.Second)
	body := func(over map[string]any) map[string]any {
		return merge(map[string]any{"startsAtMs": at.UnixMilli()}, over)
	}

	for name, token := range map[string]string{"anonymous": "", "client": e.intakeClient(nil).token, "therapist without 2FA": e.therapistNo2FA().token} {
		e.expectError(e.do(http.MethodPost, path, token, body(nil)), http.StatusUnauthorized, "unauthorized", name)
	}
	// Only the facilitator, and only while approved. An unknown group is the same answer.
	e.expectError(e.do(http.MethodPost, path, other.token, body(nil)), http.StatusUnauthorized, "unauthorized", "another approved therapist")
	e.expectError(e.do(http.MethodPost, "/api/v1/groups/"+uuid.NewString()+"/sessions", th.token, body(nil)), http.StatusUnauthorized, "unauthorized", "unknown group")
	e.expectError(e.do(http.MethodPost, "/api/v1/groups/"+pendingGroup.ID.String()+"/sessions", pending.token, body(nil)), http.StatusUnauthorized, "unauthorized", "unapproved facilitator")
	e.expectError(e.do(http.MethodPost, "/api/v1/groups/nope/sessions", th.token, body(nil)), http.StatusBadRequest, "invalid", "malformed group id")
	for name, over := range map[string]map[string]any{
		"missing time": {"startsAtMs": missing{}}, "zero": {"startsAtMs": 0}, "negative": {"startsAtMs": -5},
		"in the past": {"startsAtMs": time.Now().Add(-time.Hour).UnixMilli()}, "right now": {"startsAtMs": time.Now().Add(-time.Second).UnixMilli()},
		"a text": {"startsAtMs": "soon"}, "fractional": {"startsAtMs": 1.5},
		"29 minutes": {"durationMin": 29}, "121 minutes": {"durationMin": 121}, "zero minutes": {"durationMin": 0}, "text minutes": {"durationMin": "60"},
	} {
		e.expectError(e.do(http.MethodPost, path, th.token, body(over)), http.StatusBadRequest, "invalid", name)
	}
	if e.count("group_sessions", "1 = 1") != 0 || e.rooms.Count() != 0 {
		t.Fatal("a rejected schedule made a session or a room")
	}

	// A room is made through the provider, and the session stores its URL.
	res := e.do(http.MethodPost, path, th.token, body(nil))
	e.expectOK(res, "schedule")
	if len(res.body) != 1 {
		t.Fatalf("success carries no id: %s", res.raw)
	}
	if e.rooms.Count() != 1 || e.rooms.Calls[0].Format != "group" || e.rooms.Calls[0].DurationMin != 60 || !e.rooms.Calls[0].StartsAt.Equal(at) {
		t.Fatalf("room request: %+v", e.rooms.Calls)
	}
	var s model.GroupSession
	if err := e.db.Where("group_id = ?", g.ID).Take(&s).Error; err != nil {
		t.Fatal(err)
	}
	if s.Status != "scheduled" || s.DurationMin != 60 || !s.StartsAt.Equal(at) || s.VideoRoomURL == nil || *s.VideoRoomURL != "https://video.fake.test/room-1" {
		t.Fatalf("session: %+v", s)
	}
	e.track(*s.VideoRoomURL)
	e.expectOK(e.do(http.MethodPost, path, th.token, body(map[string]any{"durationMin": 30})), "30 minutes")
	e.expectOK(e.do(http.MethodPost, path, th.token, body(map[string]any{"durationMin": 120})), "120 minutes")
	if e.rooms.Calls[1].DurationMin != 30 || e.rooms.Calls[2].DurationMin != 120 {
		t.Fatalf("durations: %+v", e.rooms.Calls)
	}

	// A room that cannot be made still leaves the session, with no URL.
	e.rooms.Err = errBoom
	e.expectOK(e.do(http.MethodPost, path, th.token, body(nil)), "room failure")
	e.rooms.Reset()
	e.rooms.Off = true
	e.expectOK(e.do(http.MethodPost, path, th.token, body(nil)), "no video configured")
	if n := e.count("group_sessions", "group_id = ? AND video_room_url IS NULL", g.ID); n != 2 {
		t.Fatalf("%d sessions have no room, want 2", n)
	}
	if n := e.count("group_sessions", "group_id = ?", g.ID); n != 5 {
		t.Fatalf("%d sessions", n)
	}
}

func testGroupFreeJoin(t *testing.T, e *env) {
	_, row := e.seedTherapist(therapistSpec{})
	free := e.seedGroup(row, 8, 0, true)
	closed := e.seedGroup(row, 8, 0, false)
	c := e.intakeClient(nil)
	cID := e.clientProfileID(c)

	for name, token := range map[string]string{"anonymous": "", "therapist": e.therapist().token, "admin": e.admin().token} {
		e.expectError(e.join(token, free.ID, nil), http.StatusUnauthorized, "unauthorized", "join as "+name)
		e.expectError(e.leave(token, free.ID), http.StatusUnauthorized, "unauthorized", "leave as "+name)
	}
	e.expectError(e.join(e.client().token, free.ID, nil), http.StatusNotFound, "no_profile", "no profile")
	e.expectError(e.join(c.token, closed.ID, nil), http.StatusBadRequest, "invalid", "closed group")
	e.expectError(e.join(c.token, uuid.New(), nil), http.StatusBadRequest, "invalid", "unknown group")
	e.expectError(e.do(http.MethodPost, "/api/v1/groups/nope/join", c.token, nil), http.StatusBadRequest, "invalid", "malformed id")
	if _, ok := e.membership(closed.ID, cID); ok {
		t.Fatal("a closed group took a member")
	}

	// A price of 0 activates at once and takes no payment from any gateway.
	res := e.join(c.token, free.ID, nil)
	e.expectOK(res, "free join")
	if _, has := res.body["checkoutUrl"]; has || len(res.body) != 1 {
		t.Fatalf("free join body: %s", res.raw)
	}
	m, ok := e.membership(free.ID, cID)
	if !ok || m.Status != "active" || m.PaymentProvider != "none" {
		t.Fatalf("free membership: %+v", m)
	}
	if e.stripe.CheckoutCount() != 0 || e.paypal.CheckoutCount() != 0 || e.dev.CheckoutCount() != 0 {
		t.Fatal("a free group reached a gateway")
	}
	// A body that names a gateway changes nothing for a free group, and joining twice keeps one seat.
	e.expectOK(e.join(c.token, free.ID, map[string]any{"gateway": "paypal"}), "joined again")
	if n := e.seats(free.ID); n != 1 {
		t.Fatalf("%d seats after a repeat join", n)
	}
	if e.paypal.CheckoutCount() != 0 {
		t.Fatal("a free group reached PayPal")
	}
	// An empty object is a fine body; a malformed one is not.
	d := e.intakeClient(nil)
	e.expectOK(e.join(d.token, free.ID, map[string]any{}), "empty object")
	e.expectError(e.join(e.intakeClient(nil).token, free.ID, "{nope"), http.StatusBadRequest, "invalid", "malformed body")
}

func testGroupCapacity(t *testing.T, e *env) {
	_, row := e.seedTherapist(therapistSpec{})
	g := e.seedGroup(row, 2, 0, true)
	a, b, c := e.intakeClient(nil), e.intakeClient(nil), e.intakeClient(nil)

	e.expectOK(e.join(a.token, g.ID, nil), "first member")
	e.expectOK(e.join(b.token, g.ID, nil), "second member")
	e.expectError(e.join(c.token, g.ID, nil), http.StatusConflict, "full", "a third member")
	if n := e.seats(g.ID); n != 2 {
		t.Fatalf("%d seats in a group of 2", n)
	}
	if _, ok := e.membership(g.ID, e.clientProfileID(c)); ok {
		t.Fatal("a refused client holds a seat")
	}
	// A member who joins again is not turned away by their own seat.
	e.expectOK(e.join(a.token, g.ID, nil), "a member joining again")

	// Leaving frees a seat.
	e.expectOK(e.leave(a.token, g.ID), "leave")
	e.expectOK(e.join(c.token, g.ID, nil), "joined after a leave")
	e.expectError(e.join(a.token, g.ID, nil), http.StatusConflict, "full", "the one who left is now outside")

	// Parallel joins cannot overfill a group.
	race := e.seedGroup(row, 3, 0, true)
	people := make([]person, 10)
	for i := range people {
		people[i] = e.intakeClient(nil)
	}
	var wg sync.WaitGroup
	codes := make([]int, len(people))
	for i := range people {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.join(people[i].token, race.ID, nil).code
		}()
	}
	wg.Wait()
	joined, full := 0, 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			joined++
		case http.StatusConflict:
			full++
		}
	}
	if joined != 3 || full != 7 || e.seats(race.ID) != 3 {
		t.Fatalf("10 parallel joins on 3 seats: %d joined, %d full, %d rows", joined, full, e.seats(race.ID))
	}
}

func testGroupPaidSeat(t *testing.T, e *env) {
	th, row := e.seedTherapist(therapistSpec{})
	g := e.seedGroup(row, 2, 3000, true)
	a, b, c := e.intakeClient(nil), e.intakeClient(nil), e.intakeClient(nil)
	aID, bID, cID := e.clientProfileID(a), e.clientProfileID(b), e.clientProfileID(c)

	// A paid seat is held pending and the checkout is the default gateway's.
	res := e.join(a.token, g.ID, map[string]any{"locale": "en"})
	e.expectOK(res, "paid join")
	if res.body["checkoutUrl"] == nil || res.body["gateway"] != "stripe" {
		t.Fatalf("paid join body: %s", res.raw)
	}
	m, ok := e.membership(g.ID, aID)
	if !ok || m.Status != "pending" || m.PaymentProvider != "stripe" || m.StripeCheckoutSessionID == nil || *m.StripeCheckoutSessionID != "fake_stripe_1" {
		t.Fatalf("pending seat: %+v", m)
	}
	co, _ := e.stripe.LastCheckout()
	if co.Kind != "group" || co.GroupMembershipID != m.ID.String() || co.AmountCents != 3000 || co.Currency != "USD" ||
		co.PlatformFeeCents != 750 || co.TherapistPayoutCents != 2250 || co.ClientEmail != a.email || co.BookingID != "" ||
		co.SuccessURL != "https://app.example.test/en/groups/"+g.ID.String()+"?enrolled=1" ||
		co.CancelURL != "https://app.example.test/en/groups" {
		t.Fatalf("checkout: %+v", co)
	}
	if d := time.Until(co.ExpiresAt); d < 29*time.Minute || d > 31*time.Minute {
		t.Fatalf("the hold lasts %s, want 30 minutes", d)
	}
	if strings.Contains(co.Description, a.name) || strings.Contains(co.Description, g.Title) {
		t.Fatalf("the product line carries client or group text: %q", co.Description)
	}

	// A pending seat does not give access.
	e.expectError(e.do(http.MethodGet, "/api/v1/groups/"+g.ID.String(), a.token, nil), http.StatusNotFound, "not_found", "pending seat detail")
	if list := items(t, e.do(http.MethodGet, "/api/v1/groups", a.token, nil).body["open"]); len(list) != 1 || list[0]["isMember"] != false || list[0]["memberCount"].(float64) != 1 {
		t.Fatalf("pending seat in the list: %#v", list)
	}

	// The second seat goes through the gateway the client names.
	e.setting("gateways.paypal.enabled", true)
	res = e.join(b.token, g.ID, map[string]any{"gateway": "paypal"})
	e.expectOK(res, "paypal join")
	if res.body["gateway"] != "paypal" || e.paypal.CheckoutCount() != 1 || e.stripe.CheckoutCount() != 1 {
		t.Fatalf("paypal join: %s (stripe %d, paypal %d)", res.raw, e.stripe.CheckoutCount(), e.paypal.CheckoutCount())
	}
	mb, _ := e.membership(g.ID, bID)
	if mb.Status != "pending" || mb.PaymentProvider != "paypal" || mb.PayPalOrderID == nil || *mb.PayPalOrderID != "fake_paypal_1" || mb.StripeCheckoutSessionID != nil {
		t.Fatalf("paypal seat: %+v", mb)
	}

	// Both pending seats hold their places, so the group is full.
	e.expectError(e.join(c.token, g.ID, nil), http.StatusConflict, "full", "full of pending seats")
	if _, ok := e.membership(g.ID, cID); ok {
		t.Fatal("a refused client holds a seat")
	}
	if e.stripe.CheckoutCount() != 1 {
		t.Fatal("a full group still started a checkout")
	}
	// Leaving releases a pending seat.
	e.expectOK(e.leave(a.token, g.ID), "leave a pending seat")
	if _, ok := e.membership(g.ID, aID); ok {
		t.Fatal("a pending seat survived leave")
	}
	e.expectOK(e.join(c.token, g.ID, nil), "joined after the release")

	// The webhook activation (phase 7) is what turns a pending seat active; a
	// seat that is active counts and gives access.
	if err := e.db.Model(&model.GroupMembership{}).Where("id = ?", mb.ID).Update("status", "active").Error; err != nil {
		t.Fatal(err)
	}
	res = e.do(http.MethodGet, "/api/v1/groups/"+g.ID.String(), b.token, nil)
	e.expectOK(res, "active member detail")
	e.expectOK(e.join(b.token, g.ID, nil), "an active member joining again")
	if e.stripe.CheckoutCount() != 2 || e.paypal.CheckoutCount() != 1 {
		t.Fatal("an active member started another checkout")
	}
	_ = th

	// Gateways that are off, unknown, or failing leave no seat behind.
	g2 := e.seedGroup(row, 5, 1500, true)
	d := e.intakeClient(nil)
	dID := e.clientProfileID(d)
	e.setting("gateways.stripe.enabled", false)
	e.expectError(e.join(d.token, g2.ID, map[string]any{"gateway": "stripe"}), http.StatusBadRequest, "gateway_unavailable", "stripe off")
	e.expectError(e.join(d.token, g2.ID, nil), http.StatusBadRequest, "gateway_unavailable", "the default is off")
	e.expectError(e.join(d.token, g2.ID, map[string]any{"gateway": "venmo"}), http.StatusBadRequest, "gateway_unavailable", "unknown gateway")
	e.expectError(e.join(d.token, g2.ID, map[string]any{"gateway": "dev"}), http.StatusBadRequest, "gateway_unavailable", "dev is not selectable")
	if _, ok := e.membership(g2.ID, dID); ok {
		t.Fatal("an unavailable gateway left a seat")
	}
	e.setting("gateways.stripe.enabled", true)
	e.stripe.CheckoutErr = errBoom
	e.expectError(e.join(d.token, g2.ID, nil), http.StatusBadGateway, "payment_failed", "checkout failure")
	if _, ok := e.membership(g2.ID, dID); ok {
		t.Fatal("a failed checkout left a seat")
	}
	e.stripe.Reset()

	// A gateway that takes no charge activates the seat. An enabled gateway
	// with no credentials falls back to dev outside production.
	e.stripe.Configured = false
	e.expectOK(e.join(d.token, g2.ID, nil), "dev fallback")
	if m, ok := e.membership(g2.ID, dID); !ok || m.Status != "active" || m.PaymentProvider != "none" || e.dev.CheckoutCount() != 1 {
		t.Fatalf("dev seat: %+v", m)
	}
	e.stripe.Reset()
	f := e.intakeClient(nil)
	res = e.join(f.token, g2.ID, map[string]any{"gateway": "manual"})
	e.expectOK(res, "manual")
	if _, has := res.body["checkoutUrl"]; has {
		t.Fatalf("manual body: %s", res.raw)
	}
	if m, _ := e.membership(g2.ID, e.clientProfileID(f)); m.Status != "active" || m.PaymentProvider != "manual" {
		t.Fatalf("manual seat: %+v", m)
	}

	// A pending seat whose hold has run out no longer takes a place.
	g3 := e.seedGroup(row, 1, 1500, true)
	ghost, fresh := e.intakeClient(nil), e.intakeClient(nil)
	e.seedMember(g3.ID, e.clientProfileID(ghost), "pending", time.Now().Add(-2*time.Hour))
	e.expectOK(e.join(fresh.token, g3.ID, nil), "an expired hold frees its place")
	late := e.intakeClient(nil)
	e.expectError(e.join(late.token, g3.ID, nil), http.StatusConflict, "full", "a fresh hold keeps its place")
	// The one whose hold lapsed can come back when there is room, and starts a new hold.
	e.expectOK(e.leave(fresh.token, g3.ID), "fresh leaves")
	e.expectOK(e.join(ghost.token, g3.ID, nil), "retry after a lapsed hold")
	if m, _ := e.membership(g3.ID, e.clientProfileID(ghost)); m.Status != "pending" || time.Since(m.JoinedAt) > time.Minute {
		t.Fatalf("a retried seat should hold afresh: %+v", m)
	}
	if n := e.seats(g3.ID); n != 1 {
		t.Fatalf("%d seats", n)
	}
}

func testGroupLeave(t *testing.T, e *env) {
	_, row := e.seedTherapist(therapistSpec{})
	g := e.seedGroup(row, 4, 0, true)
	member, bystander := e.intakeClient(nil), e.intakeClient(nil)
	e.expectOK(e.join(member.token, g.ID, nil), "join")
	e.expectOK(e.join(bystander.token, g.ID, nil), "join")

	e.expectOK(e.leave(member.token, g.ID), "leave")
	if _, ok := e.membership(g.ID, e.clientProfileID(member)); ok {
		t.Fatal("leave did not delete the seat")
	}
	if _, ok := e.membership(g.ID, e.clientProfileID(bystander)); !ok {
		t.Fatal("leave deleted someone else's seat")
	}
	// No seat, an unknown group, and a closed one all succeed with no effect.
	e.expectOK(e.leave(member.token, g.ID), "leave again")
	e.expectOK(e.leave(member.token, uuid.New()), "leave an unknown group")
	e.expectError(e.do(http.MethodPost, "/api/v1/groups/nope/leave", member.token, nil), http.StatusBadRequest, "invalid", "malformed id")
	e.expectError(e.leave(e.client().token, g.ID), http.StatusNotFound, "no_profile", "no profile")
	// A seat gone from the group no longer gives access to its sessions.
	e.expectError(e.do(http.MethodGet, "/api/v1/groups/"+g.ID.String(), member.token, nil), http.StatusNotFound, "not_found", "detail after leaving")
}

func testGroupReads(t *testing.T, e *env) {
	th, row := e.seedTherapist(therapistSpec{})
	otherTh, otherRow := e.seedTherapist(therapistSpec{})
	pendingTh, _ := e.seedTherapist(therapistSpec{status: "pending"})
	g := e.seedGroup(row, 5, 2000, true)
	closed := e.seedGroup(row, 5, 0, false)
	foreign := e.seedGroup(otherRow, 3, 0, true)
	member, outsider := e.intakeClient(nil), e.intakeClient(nil)
	e.seedMember(g.ID, e.clientProfileID(member), "active", time.Now())
	e.seedMember(g.ID, e.clientProfileID(e.intakeClient(nil)), "active", time.Now())
	e.seedMember(g.ID, e.clientProfileID(e.intakeClient(nil)), "pending", time.Now())
	e.seedMember(g.ID, e.clientProfileID(e.intakeClient(nil)), "pending", time.Now().Add(-3*time.Hour)) // lapsed hold

	next := time.Now().Add(26 * time.Hour).Truncate(time.Second)
	room := "https://video.fake.test/room-reads"
	e.seedGroupSession(g.ID, next, "scheduled", &room)
	e.seedGroupSession(g.ID, next.Add(48*time.Hour), "scheduled", nil)
	e.seedGroupSession(g.ID, time.Now().Add(-30*time.Minute), "scheduled", nil) // started half an hour ago
	e.seedGroupSession(g.ID, time.Now().Add(-3*time.Hour), "scheduled", nil)    // too old
	e.seedGroupSession(g.ID, next.Add(time.Hour), "cancelled", nil)

	// The list.
	list := e.do(http.MethodGet, "/api/v1/groups", member.token, nil)
	e.expectOK(list, "client list")
	open := items(t, list.body["open"])
	if len(items(t, list.body["facilitated"])) != 0 || len(open) != 2 {
		t.Fatalf("client list: %s", list.raw)
	}
	byID := map[string]map[string]any{}
	for _, o := range open {
		byID[o["id"].(string)] = o
	}
	mine := byID[g.ID.String()]
	if mine == nil || byID[closed.ID.String()] != nil || byID[foreign.ID.String()] == nil {
		t.Fatalf("open groups: %s", list.raw)
	}
	if mine["isMember"] != true || mine["memberCount"].(float64) != 3 || mine["capacity"].(float64) != 5 || mine["priceCents"].(float64) != 2000 ||
		mine["facilitatorName"] != th.name || mine["nextSessionAt"] == nil || mine["track"] != "anxiety" || mine["currency"] != "USD" {
		t.Fatalf("group row: %#v", mine)
	}
	// The next session is the first one still to come, not one that already started.
	if at, err := time.Parse(time.RFC3339, mine["nextSessionAt"].(string)); err != nil || !at.Equal(next) {
		t.Fatalf("nextSessionAt: %v %v", mine["nextSessionAt"], err)
	}
	if curriculum, ok := mine["curriculum"].([]any); !ok || len(curriculum) != 0 {
		t.Fatalf("curriculum: %#v", mine["curriculum"])
	}
	if f := byID[foreign.ID.String()]; f["isMember"] != false || f["memberCount"].(float64) != 0 || f["nextSessionAt"] != nil {
		t.Fatalf("foreign row: %#v", f)
	}

	// A therapist sees the open list with nothing joined, and their own groups, closed ones too.
	res := e.do(http.MethodGet, "/api/v1/groups", th.token, nil)
	e.expectOK(res, "therapist list")
	for _, o := range items(t, res.body["open"]) {
		if o["isMember"] != false {
			t.Fatalf("a therapist is never a member: %#v", o)
		}
	}
	facilitated := items(t, res.body["facilitated"])
	if len(facilitated) != 2 || facilitated[0]["isOpen"] == nil {
		t.Fatalf("facilitated: %s", res.raw)
	}
	ids := map[string]bool{facilitated[0]["id"].(string): true, facilitated[1]["id"].(string): true}
	if !ids[g.ID.String()] || !ids[closed.ID.String()] || ids[foreign.ID.String()] {
		t.Fatalf("facilitated ids: %s", res.raw)
	}
	e.expectOK(e.do(http.MethodGet, "/api/v1/groups", pendingTh.token, nil), "an unapproved therapist still lists")
	e.expectError(e.do(http.MethodGet, "/api/v1/groups", e.client().token, nil), http.StatusNotFound, "no_profile", "client with no profile")
	e.expectError(e.do(http.MethodGet, "/api/v1/groups", e.admin().token, nil), http.StatusUnauthorized, "unauthorized", "admin")
	e.expectError(e.do(http.MethodGet, "/api/v1/groups", "", nil), http.StatusUnauthorized, "unauthorized", "anonymous")

	// The detail is for an active member or the facilitator, and nobody else.
	path := "/api/v1/groups/" + g.ID.String()
	for who, token := range map[string]string{"member": member.token, "facilitator": th.token} {
		res := e.do(http.MethodGet, path, token, nil)
		e.expectOK(res, who+" detail")
		grp := res.body["group"].(map[string]any)
		if grp["id"] != g.ID.String() || grp["isOpen"] != true || grp["createdAt"] == nil || res.body["isMember"] != (who == "member") || res.body["isFacilitator"] != (who == "facilitator") {
			t.Fatalf("%s detail: %s", who, res.raw)
		}
		sessions := items(t, res.body["sessions"])
		if len(sessions) != 3 {
			t.Fatalf("%s sees %d sessions, want 3 (one started 30 minutes ago, two to come): %s", who, len(sessions), res.raw)
		}
		if sessions[1]["videoRoomUrl"] != room || sessions[1]["status"] != "scheduled" || sessions[1]["startsAtMs"].(float64) != float64(next.UnixMilli()) ||
			sessions[1]["durationMin"].(float64) != 60 || sessions[0]["videoRoomUrl"] != nil {
			t.Fatalf("sessions: %s", res.raw)
		}
	}
	for name, token := range map[string]string{"outsider": outsider.token, "another therapist": otherTh.token, "admin": e.admin().token, "client with no profile": e.client().token} {
		e.expectError(e.do(http.MethodGet, path, token, nil), http.StatusNotFound, "not_found", name)
	}
	e.expectError(e.do(http.MethodGet, path, "", nil), http.StatusUnauthorized, "unauthorized", "anonymous")
	e.expectError(e.do(http.MethodGet, "/api/v1/groups/nope", member.token, nil), http.StatusNotFound, "not_found", "malformed id")
	e.expectError(e.do(http.MethodGet, "/api/v1/groups/"+uuid.NewString(), member.token, nil), http.StatusNotFound, "not_found", "unknown id")
	// A closed group is still the facilitator's to see.
	e.expectOK(e.do(http.MethodGet, "/api/v1/groups/"+closed.ID.String(), th.token, nil), "closed group, facilitator")
}
