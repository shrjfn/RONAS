package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ronas/api/internal/consent"
	"github.com/ronas/api/internal/model"
)

// Phase 11: the source review follow-ups that needed no product decision.
func TestPhase11(t *testing.T) {
	e := newPayEnv(t)
	cases := []struct {
		name string
		run  func(*testing.T, *env)
	}{
		{"changing concerns needs consent, a rename does not", testConcernsNeedConsent},
		{"ticking a goal needs consent", testGoalToggleNeedsConsent},
		{"the export covers every record kept about the caller", testExportIsComplete},
		{"a refund that moved money is audited even when it fails", testUnrecordedRefundIsAudited},
		{"settings flag gateways on test credentials", testSettingsFlagTestMode},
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

func (e *env) profileBody(c person, name string, concerns []string) map[string]any {
	e.t.Helper()
	p := e.clientProfile(c.id)
	if concerns == nil {
		if err := json.Unmarshal(p.Concerns, &concerns); err != nil {
			e.t.Fatal(err)
		}
	}
	return map[string]any{"name": name, "phone": "", "concerns": concerns, "preferredDialect": p.PreferredDialect, "budgetTier": p.BudgetTier}
}

func testConcernsNeedConsent(t *testing.T, e *env) {
	c := e.intakeClient(nil)
	if err := e.consents.Record(nil, c.id, []string{consent.HealthData}, "withdrawn"); err != nil {
		t.Fatal(err)
	}
	e.expectOK(e.do(http.MethodPatch, "/api/v1/me/profile", c.token, e.profileBody(c, "New Name", nil)), "rename with the same concerns")
	var stored []string
	if err := json.Unmarshal(e.clientProfile(c.id).Concerns, &stored); err != nil {
		t.Fatal(err)
	}
	reversed := make([]string, len(stored))
	for i, v := range stored {
		reversed[len(stored)-1-i] = v
	}
	e.expectOK(e.do(http.MethodPatch, "/api/v1/me/profile", c.token, e.profileBody(c, "New Name", reversed)), "same concerns in another order")
	other := "anxiety"
	if stored[0] == other {
		other = "depression"
	}
	e.expectError(e.do(http.MethodPatch, "/api/v1/me/profile", c.token, e.profileBody(c, "New Name", []string{other})),
		http.StatusForbidden, "consent_required", "new concerns without consent")
	e.expectError(e.do(http.MethodPatch, "/api/v1/me/profile", c.token, e.profileBody(c, "New Name", []string{stored[0], stored[0]})),
		http.StatusForbidden, "consent_required", "duplicated concerns are a change")

	if err := e.consents.Record(nil, c.id, []string{consent.HealthData}, "granted"); err != nil {
		t.Fatal(err)
	}
	e.expectOK(e.do(http.MethodPatch, "/api/v1/me/profile", c.token, e.profileBody(c, "New Name", []string{other})), "new concerns with consent")
}

func testGoalToggleNeedsConsent(t *testing.T, e *env) {
	c := e.intakeClient(nil)
	e.expectOK(e.do(http.MethodPost, "/api/v1/progress/goals", c.token, map[string]any{"title": "Walk daily"}), "add goal")
	var goal model.Goal
	if err := e.db.Where("client_id = ?", e.clientProfile(c.id).ID).Take(&goal).Error; err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/progress/goals/" + goal.ID.String() + "/toggle"
	e.expectOK(e.do(http.MethodPost, path, c.token, nil), "toggle with consent")
	if err := e.consents.Record(nil, c.id, []string{consent.HealthData}, "withdrawn"); err != nil {
		t.Fatal(err)
	}
	e.expectError(e.do(http.MethodPost, path, c.token, nil), http.StatusForbidden, "consent_required", "toggle after withdrawal")
}

func testExportIsComplete(t *testing.T, e *env) {
	w := e.newWorld()
	now := time.Now().UTC()
	for _, uid := range []uuid.UUID{w.client.id, w.th.id} {
		link := model.CalendarConnection{ID: uuid.New(), UserID: uid, Provider: "google", AccessTokenEncrypted: "v1:secret-access", ExpiresAt: now.Add(time.Hour), CreatedAt: now}
		if err := e.db.Create(&link).Error; err != nil {
			t.Fatal(err)
		}
	}

	res := e.do(http.MethodGet, "/api/v1/me/export", w.client.token, nil)
	e.expectOK(res, "client export")
	export := res.body["export"].(map[string]any)
	client := export["client"].(map[string]any)
	for _, key := range []string{"groups", "packages", "subscriptions", "giftCredit", "vouchers", "sessions", "messages", "mood", "goals"} {
		if _, found := client[key]; !found {
			t.Errorf("client export lacks %s", key)
		}
	}
	calendars := export["calendarConnections"].([]any)
	if len(calendars) != 1 || calendars[0].(map[string]any)["provider"] != "google" {
		t.Fatalf("calendar links: %v", calendars)
	}
	if strings.Contains(res.raw, "secret-access") {
		t.Fatal("the export carries a calendar token")
	}

	res = e.do(http.MethodGet, "/api/v1/me/export", w.th.token, nil)
	e.expectOK(res, "therapist export")
	therapist := res.body["export"].(map[string]any)["therapist"].(map[string]any)
	if hours, _ := therapist["availability"].([]any); len(hours) == 0 {
		t.Fatalf("therapist export lacks the weekly hours: %v", therapist["availability"])
	}
	for _, key := range []string{"timeOff", "documents", "sessions", "profile"} {
		if _, found := therapist[key]; !found {
			t.Errorf("therapist export lacks %s", key)
		}
	}
}

func testUnrecordedRefundIsAudited(t *testing.T, e *env) {
	w := e.newWorld()
	res := e.book(w.client, w, e.slotAfter(e.slots(w.client, w.profile.ID), 30*time.Hour), map[string]any{"gateway": "stripe"})
	e.expectOK(res, "book")
	id := e.bookingID(res)
	raw, headers := stripeEvent(t, stripeHookKey, "evt_p11_paid", "checkout.session.completed", completedSession(id, nil))
	e.expectReceived(e.stripeHook(raw, headers), "paid")
	if b := e.bookingRow(id); b.PaymentStatus != "paid" {
		t.Fatalf("not paid: %s", b.PaymentStatus)
	}

	// The gateway refunds, then the booking update fails.
	for _, stmt := range []string{
		`CREATE OR REPLACE FUNCTION p11_block_refund() RETURNS trigger LANGUAGE plpgsql AS $$
		 BEGIN RAISE EXCEPTION 'blocked by test'; END $$`,
		`CREATE TRIGGER p11_block_refund BEFORE UPDATE ON bookings FOR EACH ROW
		 WHEN (NEW.payment_status = 'refunded') EXECUTE FUNCTION p11_block_refund()`,
	} {
		if err := e.db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		e.db.Exec(`DROP TRIGGER IF EXISTS p11_block_refund ON bookings`)
		e.db.Exec(`DROP FUNCTION IF EXISTS p11_block_refund()`)
	})

	admin := e.admin()
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/sessions/"+id+"/refund", admin.token, map[string]any{"reason": "test"}),
		http.StatusInternalServerError, "refund_unrecorded", "refund whose booking update fails")
	if n := e.fstripe.count(http.MethodPost, "/v1/refunds"); n != 1 {
		t.Fatalf("gateway refunds: %d", n)
	}
	var rows int64
	e.db.Model(&model.AdminAction{}).Where("actor_user_id = ? AND subject_id = ? AND detail = ?",
		admin.id, id, "POST /api/v1/admin/sessions/:id/refund").Count(&rows)
	if rows != 1 {
		t.Fatalf("audit rows for the failed refund: %d", rows)
	}

	// An ordinary failure (nothing moved) still writes no audit row.
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/sessions/"+uuid.NewString()+"/refund", admin.token, map[string]any{}),
		http.StatusNotFound, "not_found", "refund of nothing")
	e.db.Model(&model.AdminAction{}).Where("actor_user_id = ?", admin.id).Count(&rows)
	if rows != 1 {
		t.Fatalf("a failed request was audited: %d rows", rows)
	}
}

func testSettingsFlagTestMode(t *testing.T, e *env) {
	admin := e.admin()
	e.setting("gateways.stripe.enabled", true)
	e.setting("gateways.paypal.enabled", false)
	res := e.do(http.MethodGet, "/api/v1/admin/settings", admin.token, nil)
	e.expectOK(res, "settings")
	modes, _ := res.body["testMode"].([]any)
	if len(modes) != 1 || modes[0] != "stripe" {
		t.Fatalf("a sk_test_ key on an enabled Stripe: %v", res.body["testMode"])
	}
	e.setting("gateways.paypal.enabled", true)
	e.setting("gateways.paypal.env", "sandbox")
	res = e.do(http.MethodGet, "/api/v1/admin/settings", admin.token, nil)
	if modes, _ := res.body["testMode"].([]any); len(modes) != 2 {
		t.Fatalf("PayPal sandbox is test mode too: %v", res.body["testMode"])
	}
	e.setting("gateways.stripe.enabled", false)
	e.setting("gateways.paypal.env", "live")
	res = e.do(http.MethodGet, "/api/v1/admin/settings", admin.token, nil)
	if modes, _ := res.body["testMode"].([]any); len(modes) != 0 {
		t.Fatalf("live PayPal and Stripe off: %v", res.body["testMode"])
	}
}
