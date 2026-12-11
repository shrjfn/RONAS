package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
)

var routeParam = regexp.MustCompile(`:[A-Za-z]+`)

// The super admin is managed through the environment only. Whatever the UI can
// reach, the account row, its credential, its factors, and its calendar
// connections stay exactly as they were.
func TestSuperAdminIsNotChangeableThroughAnyRoute(t *testing.T) {
	e := newEnv(t)
	// A two-factor token, so the sweep reaches past the staff gate.
	super := e.superAdmin()
	hash := "$argon2id$v=19$m=65536,t=3,p=2$c2FsdHNhbHQ$aGFzaA"
	now := time.Now().UTC()
	if err := e.db.Create(&model.Account{
		ID: uuid.New(), AccountID: super.id.String(), ProviderID: "credential", UserID: super.id,
		Password: &hash, CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	before := e.protectedSnapshot(super.id)

	bodies := []any{
		nil,
		map[string]any{
			"name": "Hijacked", "email": "hijack@example.test", "phone": "+15551234567", "role": "client",
			"password": "a-new-password-123", "code": "123456", "token": "abc",
			"image": "https://example.test/x.png", "timezone": "UTC", "twoFactorEnabled": true,
			"preferredLocale": "en", "shareProgressWithTherapist": true,
		},
	}
	swept := 0
	for _, route := range e.routers[routerNoKey].Routes() {
		path := routeParam.ReplaceAllStringFunc(route.Path, func(p string) string {
			switch p {
			case ":provider":
				return "google"
			case ":token":
				return "abc"
			default:
				return uuid.NewString()
			}
		})
		for _, body := range bodies {
			e.sweep(route.Method, path, super.token, body)
			swept++
		}
	}
	if swept < 40 {
		t.Fatalf("only %d requests were swept; the router lost its routes", swept)
	}
	if after := e.protectedSnapshot(super.id); after != before {
		t.Fatal("a route changed the super admin account")
	}
}

func TestSuperAdminRouteGates(t *testing.T) {
	e := newEnv(t)
	super := e.superAdmin()

	// Staff routes are open to a super admin with a two-factor token, and
	// refuse one without it.
	e.expectOK(e.do(http.MethodGet, "/api/v1/admin/therapists", super.token, nil), "admin vetting queue")
	e.expectOK(e.do(http.MethodGet, "/api/v1/admin/threads", super.token, nil), "admin threads")
	// At most one super_admin row exists, so sign a second token for it.
	no2FA, err := e.issuer.SignAccess(super.id, "super_admin", false, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/therapists", no2FA, nil),
		http.StatusForbidden, "two_factor_required", "super admin without 2FA")

	// Client and therapist routes are not.
	for path, method := range map[string]string{
		"/api/v1/me/profile":             http.MethodPatch,
		"/api/v1/me/preferences":         http.MethodPatch,
		"/api/v1/me/therapist-profile":   http.MethodPut,
		"/api/v1/bookings":               http.MethodPost,
		"/api/v1/progress/mood":          http.MethodPost,
		"/api/v1/therapist/availability": http.MethodPut,
	} {
		res := e.do(method, path, super.token, map[string]any{})
		e.expectError(res, http.StatusUnauthorized, "unauthorized", method+" "+path)
	}

	// Calendar changes are refused for the account itself.
	e.expectError(e.do(http.MethodPost, "/api/v1/calendar/feed-token", super.token, nil),
		http.StatusForbidden, "protected_account", "feed token")
	e.expectError(e.do(http.MethodDelete, "/api/v1/calendar/connections/google", super.token, nil),
		http.StatusForbidden, "protected_account", "disconnect")
	var token *string
	if err := e.db.Model(&model.User{}).Where("id = ?", super.id).Select("calendar_token").Scan(&token).Error; err != nil || token != nil {
		t.Fatalf("calendar token was set: %v", err)
	}

	// An ordinary client still gets a feed token.
	client := e.client()
	e.expectOK(e.do(http.MethodPost, "/api/v1/calendar/feed-token", client.token, nil), "client feed token")
}

// sweep sends a request and ignores the answer: redirects and empty bodies are
// legitimate here, and only the database afterwards matters.
func (e *env) sweep(method, path, token string, body any) {
	e.t.Helper()
	var reader *strings.Reader
	if body == nil {
		reader = strings.NewReader("")
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		reader = strings.NewReader(string(raw))
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	e.routers[routerNoKey].ServeHTTP(httptest.NewRecorder(), req)
}

func (e *env) protectedSnapshot(userID uuid.UUID) string {
	e.t.Helper()
	var user []model.User
	var accounts []model.Account
	var factors []model.TwoFactor
	var connections []model.CalendarConnection
	var tokens []model.RefreshToken
	for _, q := range []struct {
		dst  any
		cond string
	}{
		{&user, "id = ?"}, {&accounts, "user_id = ?"}, {&factors, "user_id = ?"},
		{&connections, "user_id = ?"}, {&tokens, "user_id = ?"},
	} {
		if err := e.db.Where(q.cond, userID).Find(q.dst).Error; err != nil {
			e.t.Fatal(err)
		}
	}
	raw, err := json.Marshal([]any{user, accounts, factors, connections, tokens})
	if err != nil {
		e.t.Fatal(err)
	}
	return strings.TrimSpace(string(raw))
}
