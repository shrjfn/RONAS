package auth

import (
	"net/http"
	"testing"

	"github.com/ronas/api/internal/model"
)

// Sign-up needs the terms and the 18+ confirmation, records them with the
// legal-text version, and keeps health-data consent only for a client.
func TestSignUpRecordsConsent(t *testing.T) {
	env := newEnv(t)
	for name, consents := range map[string]any{
		"none":       nil,
		"terms only": []string{"terms"},
		"age only":   []string{"age_18"},
	} {
		email := uniqueEmail()
		env.track(email)
		code, body, _ := env.postJSON(t, "/api/v1/auth/sign-up", "", map[string]any{
			"name": "Consent", "email": email, "password": testPassword, "role": "client", "consents": consents,
		}, nil)
		assertError(t, code, body, http.StatusBadRequest, "consent_required")
		var n int64
		env.db.Model(&model.User{}).Where("email = ?", email).Count(&n)
		if n != 0 {
			t.Fatalf("%s: an account was created without consent", name)
		}
	}

	kinds := func(email string) map[string]string {
		t.Helper()
		var rows []model.ConsentEvent
		if err := env.db.Where("user_id = ?", env.userByEmail(t, email).ID).Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, r := range rows {
			if r.Action != "granted" || r.Version == "" {
				t.Fatalf("event %+v", r)
			}
			out[r.Kind] = r.Action
		}
		return out
	}
	client := uniqueEmail()
	env.track(client)
	code, body, _ := env.postJSON(t, "/api/v1/auth/sign-up", "", map[string]any{
		"name": "Client", "email": client, "password": testPassword, "role": "client",
		"consents": []string{"terms", "age_18", "health_data", "marketing"},
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("client sign-up %d", code)
	}
	env.trackToken(body)
	if got := kinds(client); len(got) != 3 || got["health_data"] != "granted" {
		t.Fatalf("client consents %v", got)
	}
	therapist := uniqueEmail()
	env.track(therapist)
	code, body, _ = env.postJSON(t, "/api/v1/auth/sign-up", "", map[string]any{
		"name": "Therapist", "email": therapist, "password": testPassword, "role": "therapist",
		"consents": []string{"terms", "age_18", "health_data"},
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("therapist sign-up %d", code)
	}
	env.trackToken(body)
	if got := kinds(therapist); len(got) != 2 || got["health_data"] != "" {
		t.Fatalf("therapist consents %v", got)
	}
}
