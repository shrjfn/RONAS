package auth

import (
	"net/http"
	"testing"

	"github.com/ronas/api/internal/model"
)

// Sign-in is throttled per email (audit J-08): past the limit even the right
// password gets too_many, and a reset request is answered ok without issuing
// another token.
func TestSignInAndResetAreThrottledPerEmail(t *testing.T) {
	env := newEnv(t)
	email := uniqueEmail()
	payload, _ := env.signUp(t, "Throttle", email, testPassword, "client")
	env.trackToken(payload)

	for i := 0; i < SignInAttempts; i++ {
		code, body, _ := env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": "wrong-password-0"}, nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")
	}
	env.track("wrong-password-0")
	code, body, _ := env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": testPassword}, nil)
	assertError(t, code, body, http.StatusTooManyRequests, "too_many")

	// Another account is not affected.
	other := uniqueEmail()
	p2, _ := env.signUp(t, "Other", other, testPassword, "client")
	env.trackToken(p2)
	code, body, _ = env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": other, "password": testPassword}, nil)
	if code != http.StatusOK {
		t.Fatalf("other account %d %#v", code, keysOf(body))
	}
	env.trackToken(body)

	user := env.userByEmail(t, other)
	forgot := func() {
		t.Helper()
		code, body, _ := env.postJSON(t, "/api/v1/auth/password/forgot", "", map[string]any{"email": other}, nil)
		if code != http.StatusOK || body["ok"] != true {
			t.Fatalf("forgot %d %#v", code, body)
		}
	}
	token := func() string {
		t.Helper()
		var row model.Verification
		if err := env.db.Where("identifier = ?", resetPrefix+user.ID.String()).Order("created_at desc").Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		return row.Value
	}
	for i := 0; i < ResetRequests; i++ {
		forgot()
	}
	last := token()
	for i := 0; i < 3; i++ {
		forgot()
	}
	if token() != last {
		t.Fatal("a reset token was issued past the limit")
	}
}
