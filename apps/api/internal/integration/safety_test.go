package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
)

// Every crisis flag opens one safety follow-up and alerts staff without any
// client content; staff with safety:manage claim and close it with an outcome
// code (audit J-04, F-02).
func TestCrisisFlagsOpenSafetyFollowUps(t *testing.T) {
	e := newEnv(t)
	note := "Lately I want to kill myself"
	message := "I want to kill myself and nobody knows"
	report := "Some days I think about suicide and I cannot tell anyone"
	e.track(note, message, report)

	c := e.intakeClient(map[string]any{"note": note})
	profileID := e.clientProfileID(c)
	// Saving the same flagged intake again adds no second open task.
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", c.token, intakeBody(map[string]any{"note": note})), "intake again")
	e.expectOK(e.sendMessage(c.token, message), "message")
	e.expectOK(e.sendMessage(c.token, "Thank you for the session"), "clear message")
	e.expectOK(e.report(c.token, map[string]any{"subject": "I need help", "body": report}), "report")
	e.safety.Wait()

	var rows []model.SafetyFollowUp
	if err := e.db.Where("client_id = ?", profileID).Order("created_at").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	sources := []string{}
	for _, r := range rows {
		sources = append(sources, r.Source)
		if r.Status != "open" || !r.DueAt.After(r.CreatedAt) {
			t.Fatalf("follow-up %+v", r)
		}
	}
	if strings.Join(sources, ",") != "intake,message,report" {
		t.Fatalf("follow-ups opened for %v", sources)
	}
	alerts := e.alerts.snapshot()
	if len(alerts) != 3 {
		t.Fatalf("%d alerts", len(alerts))
	}
	for _, a := range alerts {
		blob := a.Reference + a.Source + a.QueueURL
		for _, leak := range []string{note, message, report, c.email, "kill", "suicide"} {
			if strings.Contains(blob, leak) {
				t.Fatalf("the alert carries %q", leak)
			}
		}
		if !strings.HasPrefix(a.Reference, "SF-") || a.QueueURL != "https://app.example.test/en/admin/safety" {
			t.Fatalf("alert %+v", a)
		}
	}

	// The queue: safety:read lists, safety:manage claims and closes.
	reader := e.narrowAdmin("safety:read")
	manager := e.narrowAdmin("safety:read", "safety:manage")
	outsider := e.narrowAdmin("users:read")
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/safety", outsider.token, nil), http.StatusForbidden, "forbidden", "no safety:read")
	res := e.do(http.MethodGet, "/api/v1/admin/safety", reader.token, nil)
	e.expectOK(res, "list")
	if strings.Contains(res.raw, note) || strings.Contains(res.raw, message) || strings.Contains(res.raw, report) || strings.Contains(res.raw, "v1:") {
		t.Fatal("the queue carries flagged text")
	}
	if !strings.Contains(res.raw, c.email) {
		t.Fatal("the queue does not name the client to contact")
	}
	id := rows[0].ID.String()
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/safety/"+id+"/claim", reader.token, map[string]any{}), http.StatusForbidden, "forbidden", "claim without manage")
	e.expectOK(e.do(http.MethodPost, "/api/v1/admin/safety/"+id+"/claim", manager.token, map[string]any{}), "claim")
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/safety/"+id+"/close", manager.token, map[string]any{"outcome": "fine"}), http.StatusBadRequest, "invalid", "unknown outcome")
	e.expectOK(e.do(http.MethodPost, "/api/v1/admin/safety/"+id+"/close", manager.token, map[string]any{"outcome": "contacted_safe"}), "close")
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/safety/"+id+"/close", manager.token, map[string]any{"outcome": "contacted_safe"}), http.StatusConflict, "closed", "close twice")
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/safety/"+uuid.NewString()+"/claim", manager.token, map[string]any{}), http.StatusNotFound, "not_found", "unknown id")

	var closed model.SafetyFollowUp
	if err := e.db.Where("id = ?", id).Take(&closed).Error; err != nil {
		t.Fatal(err)
	}
	if closed.Status != "closed" || closed.Outcome == nil || *closed.Outcome != "contacted_safe" || closed.ClosedAt == nil ||
		closed.ClosedByUserID == nil || closed.OwnerUserID == nil || *closed.OwnerUserID != *closed.ClosedByUserID {
		t.Fatalf("closed row %+v", closed)
	}
	// A new flag on the intake after its task closed opens a fresh one.
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", c.token, intakeBody(map[string]any{"note": note})), "intake after close")
	e.safety.Wait()
	if n := e.count("safety_follow_ups", "client_id = ? AND source = 'intake' AND status = 'open'", profileID); n != 1 {
		t.Fatalf("open intake follow-ups after re-flag: %d", n)
	}
}
