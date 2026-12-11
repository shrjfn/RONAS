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

	"github.com/google/uuid"
	"github.com/ronas/api/internal/documents"
	"github.com/ronas/api/internal/model"
)

// licenseDocument files a licence for a therapist profile directly, for tests
// about the vetting rules rather than the upload.
func (e *env) licenseDocument(therapistID uuid.UUID) {
	e.t.Helper()
	if err := e.db.Create(&model.TherapistDocument{
		ID: uuid.New(), TherapistID: therapistID, Kind: documents.KindLicense, FileName: "licence.pdf",
		ContentType: "application/pdf", SizeBytes: 10, SHA256: "test", DataEncrypted: "v1:test", CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		e.t.Fatal(err)
	}
}

// credentialsPassedBy records a reviewer for credentials that are already
// passed, as a profile approved through the API would have.
func (e *env) credentialsPassedBy(therapistID uuid.UUID, reviewer person) {
	e.t.Helper()
	if err := e.db.Model(&model.TherapistProfile{}).Where("id = ?", therapistID).
		Update("vetting_credentials_by", reviewer.id).Error; err != nil {
		e.t.Fatal(err)
	}
}

// upload posts one multipart file as the therapist.
func (e *env) upload(token, kind, name string, data []byte) response {
	e.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if kind != "" {
		_ = w.WriteField("kind", kind)
	}
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/therapist/documents", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.routers[routerNoKey].ServeHTTP(rec, req)
	res := response{code: rec.Code, raw: rec.Body.String()}
	if err := json.Unmarshal(rec.Body.Bytes(), &res.body); err != nil {
		e.t.Fatalf("upload status %d: body is not JSON", rec.Code)
	}
	return res
}

// rawGet returns the status, headers, and bytes of a non-JSON response.
func (e *env) rawGet(path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.routers[routerNoKey].ServeHTTP(rec, req)
	return rec
}

var pdfBytes = []byte("%PDF-1.4\n% licence scan for the vetting test\n%%EOF\n")

// A therapist files documents; reviewers read them (each read audited);
// credentials need a licence; approval needs a second reviewer; and no admin
// form can set a vetting status (audit G-10, G-17).
func TestVettingDocumentsAndApproval(t *testing.T) {
	e := newEnv(t)
	th, profile := e.seedTherapist(therapistSpec{status: "pending"})
	if err := e.db.Exec("UPDATE therapist_profiles SET vetting_credentials = 'pending', vetting_cultural_review = 'pending', vetting_trial_sessions = 'pending' WHERE id = ?", profile.ID).Error; err != nil {
		t.Fatal(err)
	}
	reviewer, second := e.admin(), e.admin()
	vet := "/api/v1/admin/therapists/" + profile.ID.String() + "/vetting"
	set := func(p person, step, outcome string) response {
		return e.do(http.MethodPost, vet, p.token, map[string]any{"step": step, "outcome": outcome})
	}

	// Credentials do not pass on an empty file.
	e.expectError(set(reviewer, "credentials", "passed"), http.StatusConflict, "documents_required", "no licence")

	// Uploads: type from the bytes, size, kind.
	e.expectError(e.upload(th.token, "license", "notes.pdf", []byte("just text, not a pdf")), http.StatusUnsupportedMediaType, "unsupported_type", "text named .pdf")
	e.expectError(e.upload(th.token, "passport-ish", "a.pdf", pdfBytes), http.StatusBadRequest, "invalid", "unknown kind")
	big := append(append([]byte{}, pdfBytes...), bytes.Repeat([]byte("0"), documents.MaxBytes)...)
	e.expectError(e.upload(th.token, "license", "big.pdf", big), http.StatusRequestEntityTooLarge, "too_large", "too large")
	e.expectError(e.upload(e.client().token, "license", "a.pdf", pdfBytes), http.StatusUnauthorized, "unauthorized", "a client")
	e.expectError(e.upload(e.therapistNo2FA().token, "license", "a.pdf", pdfBytes), http.StatusUnauthorized, "unauthorized", "therapist without 2FA")

	res := e.upload(th.token, "identity", `..\..\id "scan".pdf`, pdfBytes)
	if res.code != http.StatusCreated {
		t.Fatalf("identity upload: %d %s", res.code, res.raw)
	}
	if name := res.body["document"].(map[string]any)["fileName"]; name != "id scan.pdf" {
		t.Fatalf("file name not cleaned: %v", name)
	}
	e.expectError(set(reviewer, "credentials", "passed"), http.StatusConflict, "documents_required", "identity is not a licence")
	res = e.upload(th.token, "license", "licence.pdf", pdfBytes)
	if res.code != http.StatusCreated {
		t.Fatalf("licence upload: %d %s", res.code, res.raw)
	}
	licenceID := res.body["document"].(map[string]any)["id"].(string)
	var stored model.TherapistDocument
	if err := e.db.Where("id = ?", licenceID).Take(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored.DataEncrypted, "v1:") || strings.Contains(stored.DataEncrypted, "licence scan") {
		t.Fatal("the file is not encrypted at rest")
	}
	mine := e.do(http.MethodGet, "/api/v1/therapist/documents", th.token, nil)
	e.expectOK(mine, "list mine")
	if n := len(mine.body["documents"].([]any)); n != 2 {
		t.Fatalf("mine: %d", n)
	}
	if strings.Contains(mine.raw, "v1:") {
		t.Fatal("the list carries file bytes")
	}
	// Another therapist cannot remove these.
	e.expectError(e.do(http.MethodDelete, "/api/v1/therapist/documents/"+licenceID, e.therapist().token, nil), http.StatusNotFound, "no_profile", "other therapist without profile")

	// A reviewer lists and opens; each open is audited.
	docs := "/api/v1/admin/therapists/" + profile.ID.String() + "/documents"
	e.expectOK(e.do(http.MethodGet, docs, reviewer.token, nil), "reviewer list")
	rec := e.rawGet(docs+"/"+licenceID, reviewer.token)
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), pdfBytes) || rec.Header().Get("Content-Type") != "application/pdf" ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("download: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Content-Disposition"))
	}
	if n := e.count("admin_actions", "action = 'admin.document_read' AND subject_id = ? AND actor_user_id = ?", licenceID, reviewer.id); n != 1 {
		t.Fatalf("document reads audited: %d", n)
	}
	e.expectError(e.do(http.MethodGet, docs, e.adminNo2FA().token, nil), http.StatusForbidden, "two_factor_required", "no 2FA")
	_, other := e.seedTherapist(therapistSpec{})
	if rec := e.rawGet("/api/v1/admin/therapists/"+other.ID.String()+"/documents/"+licenceID, reviewer.token); rec.Code != http.StatusNotFound {
		t.Fatalf("a document under another therapist: %d", rec.Code)
	}

	// The two-person rule.
	e.expectOK(set(reviewer, "credentials", "passed"), "credentials")
	e.expectError(e.do(http.MethodDelete, "/api/v1/therapist/documents/"+licenceID, th.token, nil), http.StatusConflict, "locked", "delete after credentials passed")
	e.expectOK(set(reviewer, "culturalReview", "passed"), "cultural review")
	e.expectError(set(reviewer, "trialSessions", "passed"), http.StatusConflict, "second_reviewer_required", "same reviewer approves")
	e.expectOK(set(second, "trialSessions", "passed"), "second reviewer approves")
	if got := e.therapistProfile(th.id); got.VettingStatus != "approved" {
		t.Fatalf("status %s", got.VettingStatus)
	}
	history := e.do(http.MethodGet, "/api/v1/admin/therapists/"+profile.ID.String()+"/status-history", reviewer.token, nil)
	e.expectOK(history, "history")
	rows := history.body["history"].([]any)
	if len(rows) != 3 {
		t.Fatalf("history rows: %d", len(rows))
	}
	last := rows[0].(map[string]any)
	if last["stage"] != "trialSessions" || last["outcome"] != "passed" || last["toStatus"] != "approved" || last["reviewerName"] != second.name {
		t.Fatalf("history head: %v", last)
	}

	// No form sets a status: the note route refuses one, create starts
	// pending, and changing the licence number re-opens vetting.
	e.expectError(e.do(http.MethodPost, "/api/v1/admin/therapists/"+profile.ID.String()+"/status", reviewer.token,
		map[string]any{"toStatus": "approved", "note": "x"}), http.StatusBadRequest, "status_derived", "status route")
	e.expectOK(e.do(http.MethodPost, "/api/v1/admin/therapists/"+profile.ID.String()+"/status", reviewer.token,
		map[string]any{"note": "Called the licensing board."}), "note")
	email := "created-" + uuid.NewString()[:8] + "@example.test"
	e.track(email)
	created := e.do(http.MethodPost, "/api/v1/admin/therapists", reviewer.token, map[string]any{
		"email": email, "name": "Created Therapist", "password": "created-password-1",
		"vettingStatus": "approved", "vettingCredentials": "passed", "vettingCulturalReview": "passed", "vettingTrialSessions": "passed",
	})
	if created.code != http.StatusCreated && created.code != http.StatusOK {
		t.Fatalf("create: %d %s", created.code, created.raw)
	}
	if n := e.count("therapist_profiles tp JOIN \"user\" u ON u.id = tp.user_id", "u.email = ? AND tp.vetting_status = 'pending' AND tp.vetting_credentials = 'pending'", email); n != 1 {
		t.Fatal("an admin-created therapist was not left pending")
	}
	patch := "/api/v1/admin/therapists/" + profile.ID.String()
	same := map[string]any{"vettingStatus": "rejected"}
	if cur := e.therapistProfile(th.id).LicenseNumber; cur != nil {
		same["licenseNumber"] = *cur
	}
	e.expectOK(e.do(http.MethodPatch, patch, reviewer.token, same), "same licence, posted status")
	if got := e.therapistProfile(th.id); got.VettingStatus != "approved" {
		t.Fatalf("PATCH set a status or reset without a change: %s", got.VettingStatus)
	}
	e.expectOK(e.do(http.MethodPatch, patch, reviewer.token, map[string]any{"licenseNumber": "NEW-12345"}), "new licence")
	if got := e.therapistProfile(th.id); got.VettingStatus != "pending" || got.VettingCredentials != "pending" || got.VettingCredentialsBy != nil {
		t.Fatalf("licence change did not reset vetting: %+v", got)
	}

	// Every admin change above is in the audit log, without its body.
	log := e.do(http.MethodGet, "/api/v1/admin/audit?actor="+reviewer.id.String(), reviewer.token, nil)
	e.expectOK(log, "audit list")
	var mutations []string
	for _, item := range log.body["entries"].([]any) {
		row := item.(map[string]any)
		if row["action"] == "admin.mutation" {
			mutations = append(mutations, row["detail"].(string))
		}
	}
	for _, want := range []string{
		"POST /api/v1/admin/therapists/:id/vetting", "POST /api/v1/admin/therapists/:id/status",
		"POST /api/v1/admin/therapists", "PATCH /api/v1/admin/therapists/:id",
	} {
		found := false
		for _, m := range mutations {
			found = found || m == want
		}
		if !found {
			t.Fatalf("no audit row for %s in %v", want, mutations)
		}
	}
	if strings.Contains(log.raw, "Called the licensing board") || strings.Contains(log.raw, "NEW-12345") {
		t.Fatal("the audit log holds a submitted value")
	}
	// A refused change is not recorded as done; reads are not recorded at all.
	if n := e.count("admin_actions", "detail = ?", "GET /api/v1/admin/therapists/:id/documents"); n != 0 {
		t.Fatal("a read was recorded as a mutation")
	}
	before := e.count("admin_actions", "action = 'admin.mutation' AND actor_user_id = ?", second.id)
	e.expectError(set(second, "nonsense", "passed"), http.StatusBadRequest, "invalid", "refused change")
	if after := e.count("admin_actions", "action = 'admin.mutation' AND actor_user_id = ?", second.id); after != before {
		t.Fatal("a refused change was audited as done")
	}
	// audit:read is a permission of its own.
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/audit", e.narrowAdmin("therapists:vet").token, nil), http.StatusForbidden, "forbidden", "without audit:read")
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/audit?before=yesterday", reviewer.token, nil), http.StatusBadRequest, "invalid", "bad before")
}
