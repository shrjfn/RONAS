package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/password"
)

// withPassword gives a test account a credential row.
func (e *env) withPassword(p person, pw string) {
	e.t.Helper()
	hash, err := password.Hash(pw)
	if err != nil {
		e.t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := e.db.Create(&model.Account{ID: uuid.New(), AccountID: p.id.String(), ProviderID: "credential", UserID: p.id,
		Password: &hash, CreatedAt: now, UpdatedAt: now}).Error; err != nil {
		e.t.Fatal(err)
	}
	e.track(pw)
}

// A client downloads everything held about them, decrypted; deleting the
// account erases health content and sign-in data, pseudonymizes the account,
// and keeps the session and payment rows (audit F-08).
func TestExportAndDeleteAccount(t *testing.T) {
	e := newEnv(t)
	p := e.newPair()
	c := p.client
	const pw = "delete-me-password-1"
	e.withPassword(c, pw)
	note, msg := "Notes about my week for the export", "A message for the export"
	e.track(note, msg)
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", c.token, intakeBody(map[string]any{"note": note})), "intake")
	e.expectOK(e.sendMessage(c.token, msg), "message")
	e.expectOK(e.do(http.MethodPost, "/api/v1/progress/mood", c.token, map[string]any{"score": 4}), "mood")
	past := e.careBooking(p.clientRow.ID, p.thRow.ID, time.Now().Add(-72*time.Hour), "completed", nil)

	res := e.do(http.MethodGet, "/api/v1/me/export", c.token, nil)
	e.expectOK(res, "export")
	for _, want := range []string{note, msg, c.email, `"consents"`, past.ID.String()} {
		if !strings.Contains(res.raw, want) {
			t.Fatalf("the export lacks %q", want)
		}
	}
	if strings.Contains(res.raw, "v1:") {
		t.Fatal("the export carries ciphertext")
	}
	th := e.therapist()
	e.expectOK(e.do(http.MethodGet, "/api/v1/me/export", th.token, nil), "therapist export")

	// Deletion: wrong password, then an upcoming session, both refuse.
	e.expectError(e.do(http.MethodPost, "/api/v1/me/delete", c.token, map[string]any{"password": "not-it-at-all"}), http.StatusBadRequest, "wrong_password", "wrong password")
	upcoming := e.careBooking(p.clientRow.ID, p.thRow.ID, time.Now().Add(72*time.Hour), "confirmed", nil)
	e.expectError(e.do(http.MethodPost, "/api/v1/me/delete", c.token, map[string]any{"password": pw}), http.StatusConflict, "has_upcoming_sessions", "upcoming")
	if err := e.db.Model(&model.Booking{}).Where("id = ?", upcoming.ID).Update("status", "cancelled_by_client").Error; err != nil {
		t.Fatal(err)
	}
	e.expectError(e.do(http.MethodPost, "/api/v1/me/delete", th.token, map[string]any{"password": pw}), http.StatusUnauthorized, "unauthorized", "therapist delete")

	e.expectOK(e.do(http.MethodPost, "/api/v1/me/delete", c.token, map[string]any{"password": pw}), "delete")
	profileID := p.clientRow.ID
	for table, where := range map[string]string{
		"message_threads": "client_id = ?", "mood_entries": "client_id = ?", "goals": "client_id = ?", "client_reports": "client_id = ?",
	} {
		if n := e.count(table, where, profileID); n != 0 {
			t.Fatalf("%s still has %d rows", table, n)
		}
	}
	for table, where := range map[string]string{"account": "user_id = ?", "refresh_tokens": "user_id = ?", "two_factor": "user_id = ?"} {
		if n := e.count(table, where, c.id); n != 0 {
			t.Fatalf("%s still has %d rows", table, n)
		}
	}
	var user model.User
	if err := e.db.Where("id = ?", c.id).Take(&user).Error; err != nil {
		t.Fatal(err)
	}
	if user.Name == c.name || strings.Contains(user.Email, c.email) || user.Phone != nil {
		t.Fatalf("the account was not pseudonymized: %+v", user)
	}
	if prof := e.clientProfile(c.id); prof.IntakeNoteEncrypted != nil {
		t.Fatal("the intake note survived")
	}
	if n := e.count("bookings", "client_id = ?", profileID); n != 2 {
		t.Fatalf("booking rows kept: %d", n)
	}
	// The health-data write gate now refuses the (still valid) access token.
	e.expectError(e.sendMessage(c.token, "after deletion"), http.StatusForbidden, "consent_required", "write after deletion")
}

// An admin deleting an account erases its personal data and keeps the records
// others rely on, for every role (audit J-14). Before, a client with a booking
// could not be deleted at all, and one without lost its payment rows.
func TestAdminDeleteErasesAndKeepsRecords(t *testing.T) {
	e := newEnv(t)
	admin := e.admin()
	del := func(id uuid.UUID) response {
		return e.do(http.MethodDelete, "/api/v1/admin/users/"+id.String(), admin.token, nil)
	}
	pseudonymized := func(p person) {
		t.Helper()
		var u model.User
		if err := e.db.Where("id = ?", p.id).Take(&u).Error; err != nil {
			t.Fatalf("the user row is gone: %v", err)
		}
		if u.Name == p.name || strings.Contains(u.Email, p.email) || u.Phone != nil {
			t.Fatalf("not pseudonymized: %+v", u)
		}
		if n := e.count("account", "user_id = ?", p.id) + e.count("refresh_tokens", "user_id = ?", p.id); n != 0 {
			t.Fatal("sign-in data survived")
		}
	}

	// A client with history.
	pair := e.newPair()
	note := "A note the admin deletion must erase"
	e.track(note)
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", pair.client.token, intakeBody(map[string]any{"note": note})), "intake")
	e.careBooking(pair.clientRow.ID, pair.thRow.ID, time.Now().Add(-48*time.Hour), "completed", nil)
	upcoming := e.careBooking(pair.clientRow.ID, pair.thRow.ID, time.Now().Add(48*time.Hour), "confirmed", nil)
	e.expectError(del(pair.client.id), http.StatusConflict, "has_upcoming_sessions", "client with an upcoming session")
	e.expectError(del(pair.th.id), http.StatusConflict, "has_upcoming_sessions", "therapist with an upcoming session")
	if err := e.db.Model(&model.Booking{}).Where("id = ?", upcoming.ID).Update("status", "cancelled_by_therapist").Error; err != nil {
		t.Fatal(err)
	}
	e.expectOK(del(pair.client.id), "delete client")
	pseudonymized(pair.client)
	if prof := e.clientProfile(pair.client.id); prof.IntakeNoteEncrypted != nil {
		t.Fatal("the intake note survived")
	}
	if n := e.count("bookings", "client_id = ?", pair.clientRow.ID); n != 2 {
		t.Fatalf("bookings kept: %d", n)
	}

	// The therapist: profile hidden for good, schedule and documents gone.
	e.licenseDocument(pair.thRow.ID)
	e.expectOK(del(pair.th.id), "delete therapist")
	pseudonymized(pair.th)
	got := e.therapistProfile(pair.th.id)
	if got.VettingStatus != "rejected" || got.Bio != nil || got.Headline != nil || got.StripeAccountID != nil {
		t.Fatalf("therapist profile not scrubbed: %+v", got)
	}
	if n := e.count("therapist_documents", "therapist_id = ?", pair.thRow.ID) + e.count("availability", "therapist_id = ?", pair.thRow.ID); n != 0 {
		t.Fatal("documents or schedule survived")
	}
	if n := e.count("bookings", "therapist_id = ?", pair.thRow.ID); n != 2 {
		t.Fatalf("therapist bookings kept: %d", n)
	}

	// A staff member who acted: the audit trail keeps naming the account.
	staff := e.admin()
	e.expectOK(e.do(http.MethodPost, "/api/v1/admin/therapists/"+pair.thRow.ID.String()+"/status", staff.token,
		map[string]any{"note": "Reviewed the file."}), "staff acts")
	e.expectOK(del(staff.id), "delete staff")
	pseudonymized(staff)
	if n := e.count("admin_actions", "actor_user_id = ?", staff.id); n == 0 {
		t.Fatal("the staff member's audit rows were lost")
	}
	if n := e.count("admin_user_roles", "user_id = ?", staff.id); n != 0 {
		t.Fatal("staff roles survived")
	}

	// The protected account and unknown ids.
	e.expectError(del(e.superAdmin().id), http.StatusForbidden, "protected_account", "super admin")
	e.expectError(del(uuid.New()), http.StatusNotFound, "not_found", "unknown")
}
