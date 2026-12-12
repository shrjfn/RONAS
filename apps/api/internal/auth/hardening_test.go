package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/ronas/api/internal/model"
)

// Phase 10 source review: sign-out, factor throttling, login CSRF, enrolment.

func TestSignOutWithBearerAccessStillRevokes(t *testing.T) {
	e := newEnv(t)
	email := uniqueEmail()
	body, rec := e.signUp(t, "Sign Out", email, testPassword, "client")
	access := body["accessToken"].(string)
	refresh := mustCookie(t, rec, "ronas_refresh")

	// The browser sends its in-memory access token as a bearer and the cookies.
	code, _, out := e.postJSON(t, "/api/v1/auth/sign-out", access, nil, []*http.Cookie{refresh})
	if code != http.StatusOK {
		t.Fatalf("sign-out %d", code)
	}
	if ck := findCookie(out, "ronas_refresh"); ck == nil || ck.MaxAge >= 0 {
		t.Fatalf("refresh cookie not cleared")
	}
	if code, _, _ := e.postJSON(t, "/api/v1/auth/refresh", "", nil, []*http.Cookie{refresh}); code != http.StatusUnauthorized {
		t.Fatalf("refresh after sign-out %d", code)
	}
}

func TestTOTPVerifyIsThrottledPerAccount(t *testing.T) {
	e := newEnv(t)
	email := uniqueEmail()
	body, _ := e.signUp(t, "Throttle", email, testPassword, "client")
	e.enrolTOTP(t, email, testPassword, body["accessToken"].(string))

	code, signIn, _ := e.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": testPassword}, nil)
	if code != http.StatusOK || signIn["challengeToken"] == nil {
		t.Fatalf("sign-in %d", code)
	}
	challenge := signIn["challengeToken"].(string)
	e.track(challenge)
	for i := 0; i < FactorAttempts; i++ {
		if code, _, _ := e.postJSON(t, "/api/v1/auth/two-factor/verify", challenge, map[string]any{"code": "000000"}, nil); code == http.StatusOK || code == http.StatusTooManyRequests {
			t.Fatalf("wrong code %d answered %d", i, code)
		}
	}
	user := e.userByEmail(t, email)
	var factor model.TwoFactor
	if err := e.db.Where("user_id = ?", user.ID).Take(&factor).Error; err != nil {
		t.Fatal(err)
	}
	right := e.nextTOTP(t, user.ID, factor.Secret)
	code, out, _ := e.postJSON(t, "/api/v1/auth/two-factor/verify", challenge, map[string]any{"code": right}, nil)
	assertError(t, code, out, http.StatusTooManyRequests, "too_many")
}

func TestIdentityRoutesRefuseFormBodies(t *testing.T) {
	e := newEnv(t)
	email := uniqueEmail()
	e.signUp(t, "Form", email, testPassword, "client")
	// What a cross-site <form enctype="text/plain"> can send.
	payload := `{"email":"` + email + `","password":"` + testPassword + `","z":"="}`
	for _, ct := range []string{"text/plain", "application/x-www-form-urlencoded", ""} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sign-in", strings.NewReader(payload))
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		rec := httptest.NewRecorder()
		e.router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnsupportedMediaType || findCookie(rec, "ronas_access") != nil {
			t.Fatalf("content type %q answered %d", ct, rec.Code)
		}
	}
}

func TestEnablingTwoFactorEndsOtherSessions(t *testing.T) {
	e := newEnv(t)
	email := uniqueEmail()
	_, first := e.signUp(t, "Enrol", email, testPassword, "therapist")
	older := mustCookie(t, first, "ronas_refresh")

	code, body, second := e.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": testPassword}, nil)
	if code != http.StatusOK {
		t.Fatalf("sign-in %d", code)
	}
	e.trackToken(body)
	access := body["accessToken"].(string)
	current := mustCookie(t, second, "ronas_refresh")

	code, setup, _ := e.postJSON(t, "/api/v1/auth/two-factor/setup", access, map[string]any{"password": testPassword}, nil)
	if code != http.StatusOK {
		t.Fatalf("setup %d", code)
	}
	secret := setup["secret"].(string)
	e.track(secret, setup["totpUri"].(string))
	fresh, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	code, enabled, _ := e.postJSON(t, "/api/v1/auth/two-factor/enable", access, map[string]any{"code": fresh}, []*http.Cookie{current})
	if code != http.StatusOK {
		t.Fatalf("enable %d", code)
	}
	for _, item := range stringList(t, enabled["backupCodes"]) {
		e.track(item)
	}

	// The session opened before enrolment is gone; it can never refresh into
	// a two-factor token.
	if code, _, _ := e.postJSON(t, "/api/v1/auth/refresh", "", nil, []*http.Cookie{older}); code != http.StatusUnauthorized {
		t.Fatalf("older session refreshed: %d", code)
	}
	code, refreshed, _ := e.postJSON(t, "/api/v1/auth/refresh", "", nil, []*http.Cookie{current})
	if code != http.StatusOK {
		t.Fatalf("enrolling session refresh %d", code)
	}
	e.trackToken(refreshed)

	// The enrolling session's old access token has not passed two-factor, so
	// it may not mint backup codes; a token from a two-factor sign-in may.
	code, out, _ := e.postJSON(t, "/api/v1/auth/two-factor/backup-codes", access, nil, nil)
	assertError(t, code, out, http.StatusForbidden, "two_factor_required")
	verified := e.accessFromSignIn(t, email)
	code, out, _ = e.postJSON(t, "/api/v1/auth/two-factor/backup-codes", verified, nil, nil)
	if code != http.StatusOK {
		t.Fatalf("backup codes with a two-factor session %d", code)
	}
	for _, item := range stringList(t, out["backupCodes"]) {
		e.track(item)
	}
}
