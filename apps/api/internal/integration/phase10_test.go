package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ronas/api/internal/consent"
	"github.com/ronas/api/internal/model"
)

// Phase 10 source security review: each case is a confirmed finding, written
// as the attack it stops.
func TestPhase10(t *testing.T) {
	e := newPayEnv(t)
	cases := []struct {
		name string
		run  func(*testing.T, *env)
	}{
		{"roles:manage grants only what its holder has", testGrantWithinOwn},
		{"an email change needs roles:manage", testEmailChangeIsAccountControl},
		{"permissions follow the database role", testPermissionsFollowDatabaseRole},
		{"sharing stays with the therapist it was given to", testSharingFollowsChoice},
		{"shared progress stops when consent is withdrawn", testSharedProgressNeedsConsent},
		{"admin assigns only approved therapists", testAssignNeedsApproved},
		{"no rescheduling inside the cancellation window", testRescheduleWindow},
		{"a payment after cancel is refunded, not confirmed", testPaidAfterCancel},
		{"a delayed stripe payment confirms only when it arrives", testStripeDelayedPayment},
		{"a reviewer cannot vet their own profile", testNoSelfReview},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e.t = t
			e.fresh7()
			tc.run(t, e)
		})
	}
	e.t = t
}

func (e *env) systemAdminRoleID() string {
	e.t.Helper()
	var role model.AdminRole
	if err := e.db.Where("name = ? AND is_system = ?", "admin", true).Take(&role).Error; err != nil {
		e.t.Fatal(err)
	}
	return role.ID.String()
}

func testGrantWithinOwn(t *testing.T, e *env) {
	manager := e.narrowAdmin("roles:manage", "users:read", "users:create")

	e.expectError(e.do(http.MethodPost, "/api/v1/admin/roles", manager.token,
		map[string]any{"name": "wider-" + uuid.NewString()[:6], "permissions": []string{"users:read", "audit:read"}}),
		http.StatusForbidden, "beyond_grant", "a role with a key the manager lacks")
	res := e.do(http.MethodPost, "/api/v1/admin/roles", manager.token,
		map[string]any{"name": "narrow-" + uuid.NewString()[:6], "permissions": []string{"users:read"}})
	if res.code != http.StatusCreated {
		t.Fatalf("a role within the grant: %d %s", res.code, res.raw)
	}
	created := res.body["role"].(map[string]any)["id"].(string)

	// Editing the description alone keeps the role's keys.
	e.expectOK(e.do(http.MethodPut, "/api/v1/admin/roles/"+created, manager.token, map[string]any{"description": "support"}), "describe")
	var kept int64
	e.db.Model(&model.AdminRolePermission{}).Where("role_id = ?", created).Count(&kept)
	if kept != 1 {
		t.Fatalf("a description edit changed the keys: %d", kept)
	}
	e.expectError(e.do(http.MethodPut, "/api/v1/admin/roles/"+created, manager.token, map[string]any{"permissions": []string{"audit:read"}}),
		http.StatusForbidden, "beyond_grant", "widen a role")

	system := e.systemAdminRoleID()
	e.expectError(e.do(http.MethodPut, "/api/v1/admin/roles/"+system, manager.token, map[string]any{"description": "x"}),
		http.StatusForbidden, "system_role", "edit the built-in admin role")
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/users/"+manager.id.String()+"/role", manager.token, map[string]any{"roleId": system}),
		http.StatusForbidden, "forbidden", "assign a role to oneself")
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/users", manager.token, map[string]any{
		"name": "New Staff", "email": uuid.NewString()[:8] + "@example.test", "password": "a-long-password-1", "role": "admin",
	}), http.StatusForbidden, "beyond_grant", "create a full admin")

	// A colleague holding more than the manager cannot be re-roled by them,
	// and a client cannot be given a staff role assignment.
	full := e.admin()
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/users/"+full.id.String()+"/role", manager.token, map[string]any{"roleId": created}),
		http.StatusForbidden, "beyond_grant", "re-role a wider colleague")
	client := e.client()
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/users/"+client.id.String()+"/role", manager.token, map[string]any{"roleId": created}),
		http.StatusBadRequest, "invalid", "assign a staff role to a client")
	super := e.superAdmin()
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/users/"+super.id.String()+"/role", manager.token, map[string]any{"roleId": created}),
		http.StatusForbidden, "protected_account", "assign a role to the super admin")

	// The full admin may still do all of it.
	e.expectOK(e.do(http.MethodPost, "/api/v1/admin/users/"+manager.id.String()+"/role", full.token, map[string]any{"roleId": created}), "full admin assigns")
}

func testEmailChangeIsAccountControl(t *testing.T, e *env) {
	support := e.narrowAdmin("users:update", "users:read")
	client := e.client()
	newEmail := uuid.NewString()[:8] + "@example.test"
	e.track(newEmail)
	e.expectError(e.do(http.MethodPatch, "/api/v1/admin/users/"+client.id.String(), support.token, map[string]any{"email": newEmail, "emailVerified": true}),
		http.StatusForbidden, "forbidden", "users:update changes a sign-in address")
	e.expectOK(e.do(http.MethodPatch, "/api/v1/admin/users/"+client.id.String(), support.token, map[string]any{"name": "Renamed"}), "a rename is fine")

	now := time.Now().UTC()
	token := model.RefreshToken{ID: uuid.New(), UserID: client.id, JTIHash: uuid.NewString(), FamilyID: uuid.New(), ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	if err := e.db.Create(&token).Error; err != nil {
		t.Fatal(err)
	}
	full := e.admin()
	e.expectOK(e.do(http.MethodPatch, "/api/v1/admin/users/"+client.id.String(), full.token, map[string]any{"email": newEmail}), "full admin changes it")
	var open int64
	e.db.Model(&model.RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", client.id).Count(&open)
	if open != 0 {
		t.Fatalf("sessions of the old address survived: %d", open)
	}

	// The detail names its fields: no calendar hash, no ciphertext.
	res := e.do(http.MethodGet, "/api/v1/admin/users/"+client.id.String(), full.token, nil)
	e.expectOK(res, "detail")
	user := res.body["detail"].(map[string]any)["user"].(map[string]any)
	for _, key := range []string{"CalendarTokenHash", "calendarTokenHash", "CalendarToken"} {
		if _, found := user[key]; found {
			t.Fatalf("detail exposes %s", key)
		}
	}
}

func testPermissionsFollowDatabaseRole(t *testing.T, e *env) {
	demoted := e.admin()
	e.expectOK(e.do(http.MethodGet, "/api/v1/admin/users", demoted.token, nil), "before")
	if err := e.db.Model(&model.User{}).Where("id = ?", demoted.id).Update("role", "client").Error; err != nil {
		t.Fatal(err)
	}
	// The token still says admin; the database no longer does.
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/users", demoted.token, nil), http.StatusForbidden, "forbidden", "demoted admin")
}

func testSharingFollowsChoice(t *testing.T, e *env) {
	w := e.newWorld()
	_, other := e.seedTherapist(therapistSpec{timezone: "UTC", price: 4000})
	e.expectOK(e.do(http.MethodPut, "/api/v1/progress/sharing", w.client.token, map[string]any{"share": true}), "share")
	if !e.clientProfile(w.client.id).ShareProgressWithTherapist {
		t.Fatal("sharing did not turn on")
	}
	e.expectOK(e.do(http.MethodPost, "/api/v1/matches/selection", w.client.token, map[string]any{"therapistId": w.profile.ID.String()}), "same therapist again")
	if !e.clientProfile(w.client.id).ShareProgressWithTherapist {
		t.Fatal("re-selecting the same therapist turned sharing off")
	}
	e.expectOK(e.do(http.MethodPost, "/api/v1/matches/selection", w.client.token, map[string]any{"therapistId": other.ID.String()}), "another therapist")
	if e.clientProfile(w.client.id).ShareProgressWithTherapist {
		t.Fatal("sharing followed the client to a therapist they never shared with")
	}
}

func testSharedProgressNeedsConsent(t *testing.T, e *env) {
	w := e.newWorld()
	e.expectOK(e.do(http.MethodPut, "/api/v1/progress/sharing", w.client.token, map[string]any{"share": true}), "share")
	path := "/api/v1/therapist/clients/" + e.clientProfile(w.client.id).ID.String() + "/progress"
	e.expectOK(e.do(http.MethodGet, path, w.th.token, nil), "therapist reads shared progress")

	if err := e.consents.Record(nil, w.client.id, []string{consent.HealthData}, "withdrawn"); err != nil {
		t.Fatal(err)
	}
	e.expectError(e.do(http.MethodGet, path, w.th.token, nil), http.StatusNotFound, "not_found", "read after withdrawal")
	e.expectError(e.do(http.MethodPut, "/api/v1/progress/sharing", w.client.token, map[string]any{"share": true}),
		http.StatusForbidden, "consent_required", "turn sharing on without consent")
	e.expectOK(e.do(http.MethodPut, "/api/v1/progress/sharing", w.client.token, map[string]any{"share": false}), "turning it off needs no consent")
}

func testAssignNeedsApproved(t *testing.T, e *env) {
	admin := e.admin()
	client := e.intakeClient(nil)
	_, pending := e.seedTherapist(therapistSpec{status: "pending"})
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/assignments", admin.token, map[string]any{
		"clientId": e.clientProfile(client.id).ID.String(), "therapistId": pending.ID.String(),
	}), http.StatusNotFound, "not_found", "assign a pending therapist")
}

func testRescheduleWindow(t *testing.T, e *env) {
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	res := e.book(w.client, w, e.slotAfter(slots, 30*time.Hour), map[string]any{"gateway": "stripe"})
	e.expectOK(res, "book")
	id := e.bookingID(res)
	// Confirmed, two hours away, inside the therapist's 24-hour window.
	if err := e.db.Model(&model.Booking{}).Where("id = ?", id).
		Updates(map[string]any{"status": "confirmed", "payment_status": "paid", "starts_at": time.Now().UTC().Add(2 * time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	e.expectError(e.do(http.MethodPost, "/api/v1/bookings/"+id+"/reschedule", w.client.token,
		map[string]any{"startsAtMs": e.slotAfter(slots, 72*time.Hour)}), http.StatusConflict, "too_late", "move out of the window")
}

func testPaidAfterCancel(t *testing.T, e *env) {
	w := e.newWorld()
	res := e.book(w.client, w, e.slotAfter(e.slots(w.client, w.profile.ID), 30*time.Hour), map[string]any{"gateway": "stripe"})
	e.expectOK(res, "book")
	id := e.bookingID(res)
	e.expectOK(e.do(http.MethodPost, "/api/v1/bookings/"+id+"/cancel", w.client.token, map[string]any{}), "cancel while checkout is open")

	raw, headers := stripeEvent(t, stripeHookKey, "evt_p10_late", "checkout.session.completed", completedSession(id, nil))
	e.expectReceived(e.stripeHook(raw, headers), "late payment")
	b := e.bookingRow(id)
	if b.Status != "cancelled_by_client" || b.PaymentStatus != "refunded" {
		t.Fatalf("late payment: status %s payment %s", b.Status, b.PaymentStatus)
	}
	if e.fstripe.count(http.MethodPost, "/v1/refunds") != 1 || e.rooms.Count() != 0 {
		t.Fatalf("refunds %d rooms %d", e.fstripe.count(http.MethodPost, "/v1/refunds"), e.rooms.Count())
	}
}

func testStripeDelayedPayment(t *testing.T, e *env) {
	w := e.newWorld()
	res := e.book(w.client, w, e.slotAfter(e.slots(w.client, w.profile.ID), 30*time.Hour), map[string]any{"gateway": "stripe"})
	e.expectOK(res, "book")
	id := e.bookingID(res)

	raw, headers := stripeEvent(t, stripeHookKey, "evt_p10_unpaid", "checkout.session.completed",
		completedSession(id, map[string]any{"payment_status": "unpaid"}))
	e.expectReceived(e.stripeHook(raw, headers), "completed, money not yet arrived")
	if b := e.bookingRow(id); b.Status != "pending" || b.PaymentStatus != "unpaid" {
		t.Fatalf("an unpaid completion confirmed the booking: %s %s", b.Status, b.PaymentStatus)
	}
	raw, headers = stripeEvent(t, stripeHookKey, "evt_p10_async", "checkout.session.async_payment_succeeded",
		completedSession(id, map[string]any{"payment_status": "paid"}))
	e.expectReceived(e.stripeHook(raw, headers), "money arrived")
	if b := e.bookingRow(id); b.Status != "confirmed" || b.PaymentStatus != "paid" {
		t.Fatalf("the paid event did not confirm: %s %s", b.Status, b.PaymentStatus)
	}
}

func testNoSelfReview(t *testing.T, e *env) {
	reviewer, profile := e.seedTherapist(therapistSpec{status: "pending"})
	// A therapist account switched to staff keeps its profile.
	if err := e.db.Model(&model.User{}).Where("id = ?", reviewer.id).Update("role", "admin").Error; err != nil {
		t.Fatal(err)
	}
	token, err := e.issuer.SignAccess(reviewer.id, "admin", true, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	e.track(token)
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/therapists/"+profile.ID.String()+"/vetting", token,
		map[string]any{"step": "culturalReview", "outcome": "passed"}), http.StatusForbidden, "self_review", "review own profile")
}
