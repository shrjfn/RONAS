package integration

import (
	"net/http"
	"testing"

	"github.com/ronas/api/internal/model"
)

// A client without health-data consent stores no health content: the intake,
// messages, mood, goals, and reports answer consent_required. Giving consent
// opens them; withdrawing closes them again, and the history keeps both.
func TestHealthDataConsent(t *testing.T) {
	e := newEnv(t)
	c := e.intakeClient(nil)
	withdraw := func(granted bool) {
		t.Helper()
		e.expectOK(e.do(http.MethodPost, "/api/v1/me/consents", c.token, map[string]any{"kind": "health_data", "granted": granted}), "set consent")
	}
	writes := []struct {
		method, path string
		body         map[string]any
	}{
		{http.MethodPut, "/api/v1/me/intake", intakeBody(nil)},
		{http.MethodPost, "/api/v1/messages", map[string]any{"body": "Hello"}},
		{http.MethodPost, "/api/v1/progress/mood", map[string]any{"score": 3}},
		{http.MethodPost, "/api/v1/progress/goals", map[string]any{"title": "Sleep earlier"}},
		{http.MethodPost, "/api/v1/reports", map[string]any{"subject": "Billing", "body": "A question", "category": "billing"}},
	}
	withdraw(false)
	for _, w := range writes {
		e.expectError(e.do(w.method, w.path, c.token, w.body), http.StatusForbidden, "consent_required", w.path)
	}
	// Reading one's own data stays open.
	e.expectOK(e.do(http.MethodGet, "/api/v1/me", c.token, nil), "me")
	res := e.do(http.MethodGet, "/api/v1/me/consents", c.token, nil)
	e.expectOK(res, "list consents")

	withdraw(true)
	e.expectOK(e.do(http.MethodPost, "/api/v1/messages", c.token, map[string]any{"body": "Hello again"}), "message after consent")

	// Only health-data consent can be changed here.
	for _, body := range []map[string]any{{"kind": "terms", "granted": false}, {"kind": "health_data"}, {"kind": "age_18", "granted": true}} {
		e.expectError(e.do(http.MethodPost, "/api/v1/me/consents", c.token, body), http.StatusBadRequest, "invalid", "bad consent body")
	}
	th := e.therapist()
	e.expectError(e.do(http.MethodPost, "/api/v1/me/consents", th.token, map[string]any{"kind": "health_data", "granted": true}), http.StatusUnauthorized, "unauthorized", "therapist")

	var events []model.ConsentEvent
	if err := e.db.Where("user_id = ? AND kind = 'health_data'", c.id).Order("created_at, id").Find(&events).Error; err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[1].Action != "withdrawn" || events[2].Action != "granted" {
		t.Fatalf("health_data history %+v", events)
	}
}
