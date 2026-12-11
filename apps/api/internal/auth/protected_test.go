package auth

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/superadmin"
)

const superPassword = "super-admin-secret-1"

// The super admin signs in like anyone else. Staff routes need two-factor, so
// it enrols its own TOTP factor like any account; no auth route can change its
// password or email flag.
func TestSuperAdminCannotBeChangedThroughAuthRoutes(t *testing.T) {
	env := newEnv(t)
	email := uniqueEmail()
	env.track(email, superPassword)
	if _, err := superadmin.Ensure(t.Context(), env.db, email, superPassword); err != nil {
		t.Fatal(err)
	}
	user := env.userByEmail(t, email)
	if user.Role != "super_admin" {
		t.Fatalf("role %s", user.Role)
	}

	code, body, _ := env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": superPassword}, nil)
	if code != http.StatusOK {
		t.Fatalf("sign-in %d %#v", code, keysOf(body))
	}
	env.trackToken(body)
	if body["user"].(map[string]any)["role"] != "super_admin" {
		t.Fatalf("session role %#v", body["user"])
	}
	token := body["accessToken"].(string)

	code, body, _ = env.get(t, "/api/v1/admin/therapists", token, nil)
	assertError(t, code, body, http.StatusForbidden, "two_factor_required")

	hashBefore := env.passwordHash(t, user.ID)

	t.Run("two-factor enrolment opens the staff routes and survives a restart", func(t *testing.T) {
		token = env.enrolTOTP(t, email, superPassword, token)
		code, body, _ := env.get(t, "/api/v1/admin/therapists", token, nil)
		if code != http.StatusOK {
			t.Fatalf("staff route %d %#v", code, body)
		}
		if _, err := superadmin.Ensure(t.Context(), env.db, email, superPassword); err != nil {
			t.Fatal(err)
		}
		if !env.userByEmail(t, email).TwoFactorEnabled || env.factorCount(t, user.ID) != 1 {
			t.Fatal("a plain restart removed the factor")
		}
		if env.passwordHash(t, user.ID) != hashBefore {
			t.Fatal("enrolment changed the password")
		}
	})

	t.Run("the break-glass reset removes the factor and ends sessions", func(t *testing.T) {
		res, err := superadmin.EnsureWith(t.Context(), env.db, email, superPassword, superadmin.Options{ResetTwoFactor: true})
		if err != nil || !res.Updated {
			t.Fatalf("reset %#v %v", res, err)
		}
		if env.userByEmail(t, email).TwoFactorEnabled || env.factorCount(t, user.ID) != 0 {
			t.Fatal("the factor survived the reset")
		}
		var live int64
		if err := env.db.Model(&model.RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", user.ID).Count(&live).Error; err != nil || live != 0 {
			t.Fatalf("open sessions after reset %d %v", live, err)
		}
	})

	t.Run("password reset issues no token and a forged one is refused", func(t *testing.T) {
		code, body, _ := env.postJSON(t, "/api/v1/auth/password/forgot", "", map[string]any{"email": email}, nil)
		if code != http.StatusOK || body["ok"] != true {
			t.Fatalf("forgot %d %#v", code, body)
		}
		var rows int64
		if err := env.db.Model(&model.Verification{}).Where("identifier = ?", resetPrefix+user.ID.String()).Count(&rows).Error; err != nil || rows != 0 {
			t.Fatalf("a reset token was issued: %d %v", rows, err)
		}

		raw := forgeToken(t, env, resetPrefix, user.ID)
		code, body, _ = env.postJSON(t, "/api/v1/auth/password/reset", "", map[string]any{"token": raw, "password": "attacker-password-9"}, nil)
		assertError(t, code, body, http.StatusForbidden, "protected_account")
		if env.passwordHash(t, user.ID) != hashBefore {
			t.Fatal("the password changed")
		}
	})

	t.Run("email verification flag is not rewritten", func(t *testing.T) {
		if err := env.db.Model(&model.User{}).Where("id = ?", user.ID).Update("email_verified", false).Error; err != nil {
			t.Fatal(err)
		}
		raw := forgeToken(t, env, emailPrefix, user.ID)
		code, body, _ := env.postJSON(t, "/api/v1/auth/email/verify", "", map[string]any{"token": raw}, nil)
		assertError(t, code, body, http.StatusForbidden, "protected_account")
		if env.userByEmail(t, email).EmailVerified {
			t.Fatal("verify changed the account")
		}
	})

	t.Run("nobody can sign up as or over the super admin", func(t *testing.T) {
		code, body, _ := env.postJSON(t, "/api/v1/auth/sign-up", "", map[string]any{
			"consents": testConsents, "name": "Dup", "email": email, "password": testPassword, "role": "super_admin",
		}, nil)
		assertError(t, code, body, http.StatusConflict, "email_taken")

		other := uniqueEmail()
		payload, _ := env.signUp(t, "Wannabe", other, testPassword, "super_admin")
		if payload["user"].(map[string]any)["role"] != "client" || env.userByEmail(t, other).Role != "client" {
			t.Fatal("super_admin was assignable at sign-up")
		}
	})
}

// forgeToken stores a valid single-use token for the user, the way a leaked
// link would look, and returns the raw value.
func forgeToken(t *testing.T, env *env, prefix string, userID uuid.UUID) string {
	t.Helper()
	raw, err := newRaw()
	if err != nil {
		t.Fatal(err)
	}
	env.track(raw)
	now := time.Now().UTC()
	if err := env.svc.insertVerification(env.db, prefix+userID.String(), raw, now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	return raw
}

func (e *env) factorCount(t *testing.T, id uuid.UUID) int64 {
	t.Helper()
	var n int64
	if err := e.db.Model(&model.TwoFactor{}).Where("user_id = ? AND verified", id).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}
