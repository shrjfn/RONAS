package auth

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/ronas/api/internal/notify"
)

type fakeMailer struct {
	mu     sync.Mutex
	resets []notify.AccountLink
	checks []notify.AccountLink
}

func (f *fakeMailer) SendPasswordReset(_ context.Context, n notify.AccountLink) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resets = append(f.resets, n)
	return nil
}

func (f *fakeMailer) SendVerifyEmail(_ context.Context, n notify.AccountLink) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checks = append(f.checks, n)
	return nil
}

// tokenFrom reads the token from a link's fragment, as the web page does.
func tokenFrom(t *testing.T, link, page string) string {
	t.Helper()
	prefix := "https://ronas.test/" + page + "#token="
	if !strings.HasPrefix(link, prefix) {
		t.Fatalf("link %q does not start with %q", link, prefix)
	}
	return strings.TrimPrefix(link, prefix)
}

// Sign-up mails a confirmation link and forgot-password mails a reset link
// (audit F-13); both links work, carry the token only in the fragment, and an
// unknown address gets the same answer and no mail.
func TestAccountMailLinks(t *testing.T) {
	env := newEnv(t)
	mail := &fakeMailer{}
	env.svc.SetMailer(mail, "https://ronas.test/")
	env.svc.dispatch = func(f func()) { f() }

	email := uniqueEmail()
	env.track(email)
	code, payload, _ := env.postJSON(t, "/api/v1/auth/sign-up", "", map[string]any{"consents": testConsents, "name": "Mail", "email": email, "password": testPassword, "role": "client", "locale": "en"}, nil)
	if code != http.StatusOK {
		t.Fatalf("sign-up %d", code)
	}
	env.trackToken(payload)
	if len(mail.checks) != 1 || mail.checks[0].Email != email || mail.checks[0].Locale != "en" || mail.checks[0].ExpiresMinutes != 24*60 {
		t.Fatalf("verify mail %#v", mail.checks)
	}
	raw := tokenFrom(t, mail.checks[0].URL, "en/verify-email")
	env.track(raw)
	var body map[string]any
	code, body, _ = env.postJSON(t, "/api/v1/auth/email/verify", "", map[string]any{"token": raw}, nil)
	if code != http.StatusOK || body["ok"] != true {
		t.Fatalf("verify %d %#v", code, body)
	}
	if !env.userByEmail(t, email).EmailVerified {
		t.Fatal("the mailed link did not verify the address")
	}

	code, body, _ = env.postJSON(t, "/api/v1/auth/password/forgot", "", map[string]any{"email": uniqueEmail()}, nil)
	if code != http.StatusOK || body["ok"] != true || len(mail.resets) != 0 {
		t.Fatalf("unknown address %d %#v, %d mails", code, body, len(mail.resets))
	}
	code, body, _ = env.postJSON(t, "/api/v1/auth/password/forgot", "", map[string]any{"email": strings.ToUpper(email)}, nil)
	if code != http.StatusOK || body["ok"] != true || len(mail.resets) != 1 {
		t.Fatalf("forgot %d %#v, %d mails", code, body, len(mail.resets))
	}
	got := mail.resets[0]
	if got.Email != email || got.Locale != "fa" || got.ExpiresMinutes != 60 {
		t.Fatalf("reset mail %#v", got)
	}
	raw = tokenFrom(t, got.URL, "fa/reset-password")
	env.track(raw)
	const replacement = "pw-mailed-replacement"
	env.track(replacement)
	code, body, _ = env.postJSON(t, "/api/v1/auth/password/reset", "", map[string]any{"token": raw, "password": replacement}, nil)
	if code != http.StatusOK || body["ok"] != true {
		t.Fatalf("reset %d %#v", code, body)
	}
	code, body, _ = env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": replacement}, nil)
	if code != http.StatusOK {
		t.Fatalf("sign-in with the new password %d %#v", code, keysOf(body))
	}
	env.trackToken(body)
}
