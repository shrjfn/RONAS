package integration

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ronas/api/internal/model"
)

// postMultipart posts form fields and one file to an admin path.
func (e *env) postMultipart(path, token string, fields map[string]string, name string, data []byte) response {
	e.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.routers[routerNoKey].ServeHTTP(rec, req)
	res := response{code: rec.Code, raw: rec.Body.String()}
	if err := json.Unmarshal(rec.Body.Bytes(), &res.body); err != nil {
		e.t.Fatalf("multipart status %d: body is not JSON", rec.Code)
	}
	return res
}

// TestPhase13 covers the permission list's JSON, role deletion, and the super
// admin's override: it skips the workflow rules, only the super admin has it,
// and every use leaves one audit row with the reason.
func TestPhase13(t *testing.T) {
	e := newEnv(t)
	super := e.superAdmin()
	admin := e.admin()
	const reason = "Licence verified by phone with the board"

	t.Run("permission list and roles carry camelCase fields", func(t *testing.T) {
		res := e.do(http.MethodGet, "/api/v1/admin/permissions", admin.token, nil)
		e.expectOK(res, "permissions")
		list := res.body["permissions"].([]any)
		if len(list) == 0 {
			t.Fatal("no permissions")
		}
		first := list[0].(map[string]any)
		for _, k := range []string{"key", "name", "module"} {
			if s, _ := first[k].(string); s == "" {
				t.Fatalf("permission has no %q: %v", k, first)
			}
		}
		roles := e.do(http.MethodGet, "/api/v1/admin/roles", admin.token, nil)
		e.expectOK(roles, "roles")
		for _, item := range roles.body["roles"].([]any) {
			r := item.(map[string]any)
			if _, ok := r["permissions"].([]any); !ok {
				t.Fatalf("role permissions are not a list: %v", r)
			}
			if _, ok := r["members"].(float64); !ok {
				t.Fatalf("role has no member count: %v", r)
			}
		}
		// The override grant is the super admin's alone.
		mine := e.do(http.MethodGet, "/api/v1/admin/me/permissions", super.token, nil)
		if !strings.Contains(mine.raw, `"override"`) {
			t.Fatal("the super admin does not hold override")
		}
		if strings.Contains(e.do(http.MethodGet, "/api/v1/admin/me/permissions", admin.token, nil).raw, `"override"`) {
			t.Fatal("an admin holds override")
		}
		e.expectError(e.do(http.MethodPost, "/api/v1/admin/roles", super.token,
			map[string]any{"name": "sneaky", "permissions": []string{"override"}}), http.StatusBadRequest, "invalid", "role with override")
	})

	t.Run("roles: empty role lists as empty, delete only when unused, system role by super admin", func(t *testing.T) {
		created := e.do(http.MethodPost, "/api/v1/admin/roles", admin.token, map[string]any{"name": "empty-role", "permissions": []string{}})
		if created.code != http.StatusCreated {
			t.Fatalf("create: %d %s", created.code, created.raw)
		}
		id := created.body["role"].(map[string]any)["id"].(string)
		if strings.Contains(e.do(http.MethodGet, "/api/v1/admin/roles", admin.token, nil).raw, `"permissions":null`) {
			t.Fatal("a role without keys lists null")
		}
		staff := e.admin()
		e.expectOK(e.do(http.MethodPost, "/api/v1/admin/users/"+staff.id.String()+"/role", admin.token, map[string]any{"roleId": id}), "assign")
		e.expectError(e.do(http.MethodDelete, "/api/v1/admin/roles/"+id, admin.token, nil), http.StatusConflict, "role_in_use", "assigned role")
		if err := e.db.Exec("DELETE FROM admin_user_roles WHERE role_id = ?", id).Error; err != nil {
			t.Fatal(err)
		}
		e.expectOK(e.do(http.MethodDelete, "/api/v1/admin/roles/"+id, admin.token, nil), "delete unused")
		e.expectError(e.do(http.MethodDelete, "/api/v1/admin/roles/"+id, admin.token, nil), http.StatusNotFound, "not_found", "deleted twice")

		var system model.AdminRole
		if err := e.db.Where("name = 'admin' AND is_system").Take(&system).Error; err != nil {
			t.Fatal(err)
		}
		e.expectError(e.do(http.MethodDelete, "/api/v1/admin/roles/"+system.ID.String(), super.token, nil), http.StatusForbidden, "system_role", "delete system")
		desc := "Default staff role"
		e.expectError(e.do(http.MethodPut, "/api/v1/admin/roles/"+system.ID.String(), admin.token,
			map[string]any{"description": desc}), http.StatusForbidden, "system_role", "admin edits system role")
		e.expectOK(e.do(http.MethodPut, "/api/v1/admin/roles/"+system.ID.String(), super.token,
			map[string]any{"description": desc}), "super admin edits system role")
	})

	t.Run("vetting override approves alone, without a licence, and is audited", func(t *testing.T) {
		_, profile := e.seedTherapist(therapistSpec{status: "pending"})
		path := "/api/v1/admin/therapists/" + profile.ID.String() + "/override"
		all := map[string]any{"credentials": "passed", "culturalReview": "passed", "trialSessions": "passed", "reason": reason}

		e.expectError(e.do(http.MethodPost, path, admin.token, all), http.StatusForbidden, "forbidden", "an admin")
		e.expectError(e.do(http.MethodPost, path, e.narrowAdmin("therapists:vet", "roles:manage").token, all), http.StatusForbidden, "forbidden", "a full role")
		short := map[string]any{"credentials": "passed", "culturalReview": "passed", "trialSessions": "passed", "reason": "ok"}
		e.expectError(e.do(http.MethodPost, path, super.token, short), http.StatusBadRequest, "reason_required", "short reason")
		bad := map[string]any{"credentials": "approved", "culturalReview": "passed", "trialSessions": "passed", "reason": reason}
		e.expectError(e.do(http.MethodPost, path, super.token, bad), http.StatusBadRequest, "invalid", "bad outcome")

		res := e.do(http.MethodPost, path, super.token, all)
		e.expectOK(res, "override approve")
		if res.body["vettingStatus"] != "approved" {
			t.Fatalf("status: %v", res.body["vettingStatus"])
		}
		var got model.TherapistProfile
		if err := e.db.Where("id = ?", profile.ID).Take(&got).Error; err != nil {
			t.Fatal(err)
		}
		if got.VettingStatus != "approved" || got.VettingCredentialsBy == nil || *got.VettingCredentialsBy != super.id {
			t.Fatalf("profile after override: %s %v", got.VettingStatus, got.VettingCredentialsBy)
		}
		if n := e.count("therapist_status_logs", "therapist_id = ? AND stage = 'override' AND note = ?", profile.ID, reason); n != 1 {
			t.Fatalf("status log rows: %d", n)
		}
		e.expectError(e.do(http.MethodPost, path, super.token, all), http.StatusConflict, "no_change", "same steps again")

		// One override row with the reason, and no second generic row.
		var rows []model.AdminAction
		if err := e.db.Where("actor_user_id = ? AND subject_id = ?", super.id, profile.ID).Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].Action != "admin.override" || rows[0].Detail == nil ||
			!strings.Contains(*rows[0].Detail, "status=approved") || !strings.Contains(*rows[0].Detail, reason) {
			t.Fatalf("audit rows: %+v", rows)
		}
		// The audit page shows it.
		log := e.do(http.MethodGet, "/api/v1/admin/audit?action=admin.override", super.token, nil)
		e.expectOK(log, "override filter")
		entries := log.body["entries"].([]any)
		if len(entries) == 0 {
			t.Fatal("the override is not on the audit page")
		}
		for _, item := range entries {
			if item.(map[string]any)["action"] != "admin.override" {
				t.Fatal("the action filter let another action through")
			}
		}
		e.expectError(e.do(http.MethodGet, "/api/v1/admin/audit?action=drop", super.token, nil), http.StatusBadRequest, "invalid", "unknown action")

		// Back to pending: credentials no longer passed, so no reviewer stands.
		e.expectOK(e.do(http.MethodPost, path, super.token, map[string]any{
			"credentials": "pending", "culturalReview": "pending", "trialSessions": "pending", "reason": reason,
		}), "override reset")
		got = model.TherapistProfile{}
		if err := e.db.Where("id = ?", profile.ID).Take(&got).Error; err != nil {
			t.Fatal(err)
		}
		if got.VettingStatus != "pending" || got.VettingCredentialsBy != nil {
			t.Fatalf("after reset: %s %v", got.VettingStatus, got.VettingCredentialsBy)
		}
	})

	t.Run("session override writes states outside the transitions", func(t *testing.T) {
		_, profile := e.seedTherapist(therapistSpec{})
		client := e.selectedClient(profile)
		b := e.careBooking(e.clientProfileID(client), profile.ID, time.Now().Add(72*time.Hour), "confirmed", nil)
		path := "/api/v1/admin/sessions/" + b.ID.String()

		// The ordinary edit refuses a future session marked completed.
		e.expectError(e.do(http.MethodPatch, path, admin.token, map[string]any{"status": "completed"}), http.StatusConflict, "invalid_transition", "ordinary edit")
		body := map[string]any{"status": "completed", "payoutState": "owed", "reason": reason}
		e.expectError(e.do(http.MethodPost, path+"/override", admin.token, body), http.StatusForbidden, "forbidden", "admin override")
		e.expectError(e.do(http.MethodPost, path+"/override", super.token, map[string]any{"status": "done", "reason": reason}), http.StatusBadRequest, "invalid", "bad status")
		e.expectOK(e.do(http.MethodPost, path+"/override", super.token, body), "super override")
		got := e.bookingRow(b.ID.String())
		if got.Status != "completed" || got.PayoutState != "owed" {
			t.Fatalf("booking after override: %s %s", got.Status, got.PayoutState)
		}
		e.expectError(e.do(http.MethodPost, path+"/override", super.token, body), http.StatusConflict, "no_change", "same again")
		var row model.AdminAction
		if err := e.db.Where("subject_id = ? AND action = 'admin.override'", b.ID).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		if row.Detail == nil || !strings.Contains(*row.Detail, "status=confirmed->completed") || !strings.Contains(*row.Detail, "payout_state=") {
			t.Fatalf("detail: %v", row.Detail)
		}
	})

	t.Run("super admin files a document past the cap", func(t *testing.T) {
		th, profile := e.seedTherapist(therapistSpec{status: "pending"})
		for i := 0; i < 20; i++ {
			if res := e.upload(th.token, "other", "f.pdf", pdfBytes); res.code != http.StatusCreated {
				t.Fatalf("upload %d: %d", i, res.code)
			}
		}
		e.expectError(e.upload(th.token, "license", "l.pdf", pdfBytes), http.StatusConflict, "too_many_documents", "therapist past cap")
		path := "/api/v1/admin/therapists/" + profile.ID.String() + "/documents"
		fields := map[string]string{"kind": "license", "reason": reason}
		e.expectError(e.postMultipart(path, admin.token, fields, "l.pdf", pdfBytes), http.StatusForbidden, "forbidden", "admin upload")
		e.expectError(e.postMultipart(path, super.token, map[string]string{"kind": "license"}, "l.pdf", pdfBytes), http.StatusBadRequest, "reason_required", "no reason")
		e.expectError(e.postMultipart(path, super.token, fields, "l.txt", []byte("plain text")), http.StatusUnsupportedMediaType, "unsupported_type", "text file")
		res := e.postMultipart(path, super.token, fields, "l.pdf", pdfBytes)
		if res.code != http.StatusCreated {
			t.Fatalf("super upload: %d %s", res.code, res.raw)
		}
		if n := e.count("therapist_documents", "therapist_id = ?", profile.ID); n != 21 {
			t.Fatalf("documents: %d", n)
		}
		if n := e.count("admin_actions", "subject_id = ? AND action = 'admin.override' AND detail LIKE ?", profile.ID, "%kind=license%"); n != 1 {
			t.Fatalf("audit rows: %d", n)
		}
		// The licence now lets credentials pass by the ordinary route.
		e.expectOK(e.do(http.MethodPost, "/api/v1/admin/therapists/"+profile.ID.String()+"/vetting", admin.token,
			map[string]any{"step": "credentials", "outcome": "passed"}), "credentials with the filed licence")
	})
}
