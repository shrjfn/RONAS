package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"
	"github.com/ronas/api/internal/acl"
	"github.com/ronas/api/internal/admin"
	"github.com/ronas/api/internal/migrations"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/database"
	"github.com/ronas/api/internal/platform/httpserver"
	"github.com/ronas/api/internal/platform/jwt"
	"github.com/ronas/api/internal/platform/testdb"
	"github.com/ronas/api/internal/seed"
	"gorm.io/gorm"
)

const (
	testAccessSecret  = "test-access-secret-0123456789abcdef"
	testRefreshSecret = "test-refresh-secret-0123456789abcdef"
	testPassword      = "pw-correct-horse"
)

func TestCookieAttributes(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/sign-in", nil)
	(cookies{secure: true}).set(c, "access-token-value", "refresh-token-value")

	access := mustCookie(t, rec, authz.AccessCookie)
	refresh := mustCookie(t, rec, authz.RefreshCookie)
	if access.Value != "access-token-value" || refresh.Value != "refresh-token-value" {
		t.Fatal("cookie values")
	}
	for _, ck := range []*http.Cookie{access, refresh} {
		if !ck.HttpOnly || ck.Path != "/" || ck.SameSite != http.SameSiteLaxMode || !ck.Secure {
			t.Fatalf("%s httponly=%v path=%s samesite=%v secure=%v", ck.Name, ck.HttpOnly, ck.Path, ck.SameSite, ck.Secure)
		}
	}
	if access.MaxAge != int(jwt.AccessTTL.Seconds()) || refresh.MaxAge != int(jwt.RefreshTTL.Seconds()) {
		t.Fatalf("max-age access %d refresh %d", access.MaxAge, refresh.MaxAge)
	}

	cleared := httptest.NewRecorder()
	c, _ = gin.CreateTestContext(cleared)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/sign-out", nil)
	(cookies{secure: false}).clear(c)
	joined := strings.Join(cleared.Header().Values("Set-Cookie"), "\n")
	if !strings.Contains(joined, authz.AccessCookie) || !strings.Contains(joined, authz.RefreshCookie) || !strings.Contains(joined, "Max-Age=0") {
		t.Fatalf("clear cookies: %s", joined)
	}
	if strings.Contains(joined, "Secure") {
		t.Fatal("Secure was set for an http origin")
	}
}

func TestModuleOmitsAdminBypassFlag(t *testing.T) {
	needle := []byte("ADMIN_AUTH_" + "DISABLED")
	root := moduleRoot(t)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "vendor" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(body, needle) {
			t.Errorf("%s contains the admin bypass flag", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestIdentity(t *testing.T) {
	env := newEnv(t)

	t.Run("wrong password", func(t *testing.T) {
		email := uniqueEmail()
		payload, rec := env.signUp(t, "Wrong Password", email, testPassword, "client")
		env.trackToken(payload)
		assertAccessClean(t, payload["accessToken"].(string), testPassword, env.passwordHash(t, userID(t, payload)), email)
		user := env.userByEmail(t, email)
		if user.EmailVerified {
			t.Fatal("sign-up marked the email verified")
		}
		if findCookie(rec, authz.AccessCookie) == nil || findCookie(rec, authz.RefreshCookie) == nil {
			t.Fatal("sign-up did not set both cookies")
		}
		if _, ok := payload["refreshToken"]; ok {
			t.Fatal("refresh token was returned in JSON")
		}

		before := env.refreshCount(t, user.ID)
		code, body, bad := env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{
			"email": email, "password": "pw-wrong-password",
		}, nil)
		env.track("pw-wrong-password")
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")
		if _, ok := body["accessToken"]; ok || findCookie(bad, authz.AccessCookie) != nil || findCookie(bad, authz.RefreshCookie) != nil {
			t.Fatal("wrong password issued a token")
		}
		if env.refreshCount(t, user.ID) != before {
			t.Fatal("wrong password stored a refresh token")
		}

		code, body, _ = env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{
			"email": "missing-" + email, "password": testPassword,
		}, nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")

		code, body, good := env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{
			"email": email, "password": testPassword,
		}, nil)
		if code != http.StatusOK || body["accessToken"] == "" {
			t.Fatalf("unverified email blocked sign-in: %d %#v", code, body)
		}
		env.trackToken(body)
		if findCookie(good, authz.AccessCookie) == nil {
			t.Fatal("sign-in omitted the access cookie")
		}
	})

	t.Run("role coercion", func(t *testing.T) {
		adminEmail := uniqueEmail()
		payload, _ := env.signUp(t, "Not Admin", adminEmail, testPassword, "admin")
		env.trackToken(payload)
		if payload["user"].(map[string]any)["role"] != "client" {
			t.Fatalf("response role %#v", payload["user"])
		}
		if env.userByEmail(t, adminEmail).Role != "client" {
			t.Fatal("admin sign-up was stored")
		}
		_, claims := jwtPayload(t, payload["accessToken"].(string))
		if claims["role"] != "client" {
			t.Fatalf("token role %v", claims["role"])
		}

		therapistEmail := uniqueEmail()
		payload, _ = env.signUp(t, "Therapist", therapistEmail, testPassword, "therapist")
		env.trackToken(payload)
		if env.userByEmail(t, therapistEmail).Role != "therapist" {
			t.Fatal("therapist role was coerced")
		}

		otherEmail := uniqueEmail()
		_, _ = env.signUp(t, "Other", otherEmail, testPassword, "owner")
		if env.userByEmail(t, otherEmail).Role != "client" {
			t.Fatal("unknown role was stored")
		}

		code, body, _ := env.postJSON(t, "/api/v1/auth/sign-up", "", map[string]any{
			"consents": testConsents, "name": "Dup", "email": adminEmail, "password": testPassword, "role": "client",
		}, nil)
		assertError(t, code, body, http.StatusConflict, "email_taken")
		code, body, _ = env.postJSON(t, "/api/v1/auth/sign-up", "", map[string]any{
			"consents": testConsents, "name": "Short", "email": uniqueEmail(), "password": "short", "role": "client",
		}, nil)
		assertError(t, code, body, http.StatusBadRequest, "weak_password")
		code, body, _ = env.postJSON(t, "/api/v1/auth/sign-up", "", map[string]any{
			"consents": testConsents, "name": "Bad", "email": "not-an-email", "password": testPassword, "role": "client",
		}, nil)
		assertError(t, code, body, http.StatusBadRequest, "invalid")
	})

	t.Run("access token claims", func(t *testing.T) {
		email := uniqueEmail()
		payload, rec := env.signUp(t, "Claims", email, testPassword, "client")
		token := payload["accessToken"].(string)
		env.trackToken(payload)
		hash := env.passwordHash(t, userID(t, payload))
		claims := assertAccessClean(t, token, testPassword, hash, email)
		if claims["typ"] != "access" || claims["twoFactor"] != false {
			t.Fatalf("claims %#v", claims)
		}
		if numeric(t, claims, "exp")-numeric(t, claims, "iat") != int64(jwt.AccessTTL/time.Second) {
			t.Fatal("access ttl")
		}
		if claims["sub"] != userID(t, payload).String() {
			t.Fatal("sub")
		}
		accessCookie := mustCookie(t, rec, authz.AccessCookie)
		refreshCookie := mustCookie(t, rec, authz.RefreshCookie)
		if accessCookie.Value != token || !accessCookie.HttpOnly || accessCookie.Secure || accessCookie.Path != "/" || accessCookie.SameSite != http.SameSiteLaxMode {
			t.Fatal("access cookie attributes")
		}
		if !refreshCookie.HttpOnly || refreshCookie.Path != "/" || refreshCookie.SameSite != http.SameSiteLaxMode || refreshCookie.Secure {
			t.Fatal("refresh cookie attributes")
		}
		env.track(refreshCookie.Value)
		_, refreshClaims := jwtPayload(t, refreshCookie.Value)
		assertKeys(t, refreshClaims, "sub", "typ", "iat", "exp", "jti")
		if refreshClaims["typ"] != "refresh" {
			t.Fatal("refresh typ")
		}
		jti := refreshClaims["jti"].(string)
		var row model.RefreshToken
		if err := env.db.Where("user_id = ?", userID(t, payload)).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		if row.JTIHash == jti || row.JTIHash != sha256Hex(jti) || strings.Contains(row.JTIHash, token) {
			t.Fatal("refresh jti was not stored as a hash")
		}
	})

	t.Run("totp and backup code", func(t *testing.T) {
		email := uniqueEmail()
		payload, _ := env.signUp(t, "Factor", email, testPassword, "therapist")
		env.trackToken(payload)
		access := payload["accessToken"].(string)
		code, body, _ := env.get(t, "/api/v1/therapist/bookings", access, nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")

		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/setup", access, map[string]any{"password": "pw-wrong-password"}, nil)
		env.track("pw-wrong-password")
		assertError(t, code, body, http.StatusBadRequest, "invalid")

		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/setup", access, map[string]any{"password": testPassword}, nil)
		if code != http.StatusOK {
			t.Fatalf("setup %d %#v", code, keysOf(body))
		}
		secret := body["secret"].(string)
		uri := body["totpUri"].(string)
		env.track(secret, uri)
		parsedURI, err := url.Parse(uri)
		if err != nil {
			t.Fatal(err)
		}
		if parsedURI.Query().Get("secret") != secret {
			t.Fatal("secret does not match the otpauth URI")
		}
		totpCode, err := totp.GenerateCode(secret, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/enable", access, map[string]any{"code": "000000"}, nil)
		assertError(t, code, body, http.StatusBadRequest, "invalid")
		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/enable", access, map[string]any{"code": totpCode}, nil)
		if code != http.StatusOK {
			t.Fatalf("enable %d", code)
		}
		codes := stringList(t, body["backupCodes"])
		if len(codes) != backupCodeCount {
			t.Fatalf("backup codes %d", len(codes))
		}
		for _, item := range codes {
			env.track(item)
		}
		var factor model.TwoFactor
		if err := env.db.Where("user_id = ?", userID(t, payload)).Take(&factor).Error; err != nil {
			t.Fatal(err)
		}
		for _, item := range codes {
			if strings.Contains(factor.BackupCodes, item) || strings.Contains(factor.Secret, item) {
				t.Fatal("backup code was stored in plaintext")
			}
		}

		code, body, rec := env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": testPassword}, nil)
		if code != http.StatusOK || body["twoFactorRequired"] != true || body["accessToken"] != nil {
			t.Fatalf("sign-in with totp %#v", keysOf(body))
		}
		if findCookie(rec, authz.AccessCookie) != nil || findCookie(rec, authz.RefreshCookie) != nil {
			t.Fatal("totp sign-in set a session cookie")
		}
		challenge := body["challengeToken"].(string)
		env.track(challenge)
		_, challengeClaims := jwtPayload(t, challenge)
		if challengeClaims["typ"] != "2fa" || numeric(t, challengeClaims, "exp")-numeric(t, challengeClaims, "iat") != int64(jwt.ChallengeTTL/time.Second) {
			t.Fatalf("challenge %#v", challengeClaims)
		}
		rawChallenge, _ := jwtPayload(t, challenge)
		if strings.Contains(rawChallenge, testPassword) || strings.Contains(rawChallenge, secret) {
			t.Fatal("challenge contains a secret")
		}
		code, body, _ = env.get(t, "/api/v1/auth/session", challenge, nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")

		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/verify", challenge, map[string]any{"code": "000000"}, nil)
		assertError(t, code, body, http.StatusBadRequest, "invalid")
		// The code that enabled the factor cannot be used again.
		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/verify", challenge, map[string]any{"code": totpCode}, nil)
		assertError(t, code, body, http.StatusBadRequest, "invalid")
		fresh := env.nextTOTP(t, userID(t, payload), secret)
		code, body, rec = env.postJSON(t, "/api/v1/auth/two-factor/verify", challenge, map[string]any{"code": fresh}, nil)
		if code != http.StatusOK {
			t.Fatalf("verify %d %#v", code, keysOf(body))
		}
		env.trackToken(body)
		verified := assertAccessClean(t, body["accessToken"].(string), testPassword, factor.Secret, email)
		if verified["twoFactor"] != true || verified["role"] != "therapist" {
			t.Fatalf("verified claims %#v", verified)
		}
		sessionCookie := mustCookie(t, rec, authz.AccessCookie)
		code, body, _ = env.get(t, "/api/v1/therapist/bookings", "", []*http.Cookie{sessionCookie})
		assertEmptyList(t, code, body, "bookings")
		code, body, _ = env.get(t, "/api/v1/therapist/bookings", "not-a-token", []*http.Cookie{sessionCookie})
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")

		code, body, _ = env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": testPassword}, nil)
		challenge = body["challengeToken"].(string)
		env.track(challenge)
		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/verify", challenge, map[string]any{"code": codes[0]}, nil)
		if code != http.StatusOK || body["accessToken"] == nil {
			t.Fatalf("backup verify %d", code)
		}
		env.trackToken(body)
		code, body, _ = env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": testPassword}, nil)
		challenge = body["challengeToken"].(string)
		env.track(challenge)
		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/verify", challenge, map[string]any{"code": codes[0]}, nil)
		assertError(t, code, body, http.StatusBadRequest, "invalid")

		authToken := env.accessFromSignIn(t, email)
		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/backup-codes", authToken, map[string]any{}, nil)
		if code != http.StatusOK {
			t.Fatalf("regenerate %d", code)
		}
		replacement := stringList(t, body["backupCodes"])
		for _, item := range replacement {
			env.track(item)
		}
		code, body, _ = env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": testPassword}, nil)
		challenge = body["challengeToken"].(string)
		env.track(challenge)
		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/verify", challenge, map[string]any{"code": codes[1]}, nil)
		assertError(t, code, body, http.StatusBadRequest, "invalid")
		code, body, _ = env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": testPassword}, nil)
		challenge = body["challengeToken"].(string)
		env.track(challenge)
		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/verify", challenge, map[string]any{"code": replacement[0]}, nil)
		if code != http.StatusOK {
			t.Fatalf("new backup %d", code)
		}
		env.trackToken(body)

		disableToken := body["accessToken"].(string)
		fresh = env.nextTOTP(t, userID(t, payload), secret)
		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/disable", disableToken, map[string]any{"code": replacement[1]}, nil)
		assertError(t, code, body, http.StatusBadRequest, "invalid")
		code, body, _ = env.postJSON(t, "/api/v1/auth/two-factor/disable", disableToken, map[string]any{"code": fresh}, nil)
		if code != http.StatusOK || len(body) != 1 {
			t.Fatalf("disable %#v", keysOf(body))
		}
		code, body, rec = env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": testPassword}, nil)
		if code != http.StatusOK || body["twoFactorRequired"] == true || body["accessToken"] == nil {
			t.Fatalf("sign-in after disable %#v", keysOf(body))
		}
		env.trackToken(body)
		code, body, _ = env.get(t, "/api/v1/therapist/bookings", body["accessToken"].(string), nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("refresh reuse revokes the family", func(t *testing.T) {
		email := uniqueEmail()
		payload, rec := env.signUp(t, "Refresh", email, testPassword, "client")
		env.trackToken(payload)
		id := userID(t, payload)
		first := mustCookie(t, rec, authz.RefreshCookie)
		env.track(first.Value)
		code, body, rotated := env.postJSON(t, "/api/v1/auth/refresh", "", nil, []*http.Cookie{first})
		if code != http.StatusOK || body["accessToken"] == nil {
			t.Fatalf("refresh %d %#v", code, keysOf(body))
		}
		env.trackToken(body)
		second := mustCookie(t, rotated, authz.RefreshCookie)
		env.track(second.Value)
		if second.Value == first.Value {
			t.Fatal("refresh did not rotate")
		}

		code, body, _ = env.postJSON(t, "/api/v1/auth/refresh", first.Value, nil, nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")
		code, body, _ = env.postJSON(t, "/api/v1/auth/refresh", second.Value, nil, nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")

		var rows []model.RefreshToken
		if err := env.db.Where("user_id = ?", id).Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 {
			t.Fatalf("refresh rows %d", len(rows))
		}
		for _, row := range rows {
			if row.RevokedAt == nil {
				t.Fatal("reuse left a live refresh token")
			}
		}
		for _, token := range []string{first.Value, second.Value} {
			_, claims := jwtPayload(t, token)
			jti := claims["jti"].(string)
			found := false
			for _, row := range rows {
				if row.JTIHash == sha256Hex(jti) {
					found = true
				}
				if row.JTIHash == jti {
					t.Fatal("raw jti stored")
				}
			}
			if !found {
				t.Fatal("jti hash missing")
			}
		}
		if rows[0].FamilyID != rows[1].FamilyID {
			t.Fatal("rotation changed the family")
		}
	})

	t.Run("admin gate", func(t *testing.T) {
		const adminEmail = "phase3-admin@example.com"
		const adminPassword = "phase3-admin-password"
		env.track(adminEmail, adminPassword)
		if _, err := seed.Run(context.Background(), env.db, adminEmail, adminPassword); err != nil {
			t.Fatal(err)
		}
		code, body, _ := env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{
			"email": adminEmail, "password": adminPassword,
		}, nil)
		if code != http.StatusOK {
			t.Fatalf("admin sign-in %d", code)
		}
		env.trackToken(body)
		adminToken := body["accessToken"].(string)
		if body["user"].(map[string]any)["role"] != "admin" {
			t.Fatal("seeded user is not admin")
		}
		// A staff token without the twoFactor claim is refused with a code the
		// web app turns into a redirect to /security.
		code, body, _ = env.get(t, "/api/v1/admin/therapists", adminToken, nil)
		assertError(t, code, body, http.StatusForbidden, "two_factor_required")

		adminToken = env.enrolTOTP(t, adminEmail, adminPassword, adminToken)
		code, body, _ = env.get(t, "/api/v1/admin/therapists", adminToken, nil)
		if therapists, ok := body["therapists"].([]any); code != http.StatusOK || body["ok"] != true || !ok || len(therapists) < 4 {
			t.Fatalf("admin queue %d %#v", code, keysOf(body))
		}

		clientEmail := uniqueEmail()
		client, _ := env.signUp(t, "Client", clientEmail, testPassword, "client")
		env.trackToken(client)
		code, body, _ = env.get(t, "/api/v1/admin/therapists", client["accessToken"].(string), nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")
		code, body, _ = env.get(t, "/api/v1/admin/therapists", "", nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")

		code, body, _ = env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{
			"email": "leila.farahani@example.com", "password": seed.DevTherapistPassword,
		}, nil)
		env.track("leila.farahani@example.com", seed.DevTherapistPassword)
		if code != http.StatusOK {
			t.Fatalf("seeded therapist sign-in %d", code)
		}
		env.trackToken(body)
		therapistToken := body["accessToken"].(string)
		code, body, _ = env.get(t, "/api/v1/admin/therapists", therapistToken, nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")
		code, body, _ = env.get(t, "/api/v1/therapist/bookings", therapistToken, nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("session bearer and cookie", func(t *testing.T) {
		code, body, _ := env.get(t, "/api/v1/auth/session", "", nil)
		if code != http.StatusOK || body["user"] != nil || len(body) != 2 {
			t.Fatalf("anonymous session %#v", body)
		}
		code, body, _ = env.get(t, "/api/v1/auth/session", "bad-token", nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")

		emailA := uniqueEmail()
		first, recA := env.signUp(t, "A", emailA, testPassword, "client")
		env.trackToken(first)
		emailB := uniqueEmail()
		second, _ := env.signUp(t, "B", emailB, testPassword, "client")
		env.trackToken(second)
		cookieA := mustCookie(t, recA, authz.AccessCookie)
		code, body, _ = env.get(t, "/api/v1/auth/session", "", []*http.Cookie{cookieA})
		if code != http.StatusOK || body["user"].(map[string]any)["email"] != emailA {
			t.Fatalf("cookie session %#v", body["user"])
		}
		code, body, _ = env.get(t, "/api/v1/auth/session", second["accessToken"].(string), []*http.Cookie{cookieA})
		if code != http.StatusOK || body["user"].(map[string]any)["email"] != emailB {
			t.Fatalf("bearer should win %#v", body["user"])
		}
	})

	t.Run("sign out", func(t *testing.T) {
		email := uniqueEmail()
		_, rec := env.signUp(t, "Out", email, testPassword, "client")
		refresh := mustCookie(t, rec, authz.RefreshCookie)
		env.track(refresh.Value)
		code, body, out := env.postJSON(t, "/api/v1/auth/sign-out", refresh.Value, nil, nil)
		if code != http.StatusOK || len(body) != 1 || body["ok"] != true {
			t.Fatalf("sign-out %#v", body)
		}
		cleared := strings.Join(out.Header().Values("Set-Cookie"), "\n")
		if !strings.Contains(cleared, authz.AccessCookie) || !strings.Contains(cleared, authz.RefreshCookie) || !strings.Contains(cleared, "Max-Age=0") {
			t.Fatalf("cookies not cleared: %s", cleared)
		}
		code, body, _ = env.postJSON(t, "/api/v1/auth/refresh", refresh.Value, nil, nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("password reset and email verify", func(t *testing.T) {
		email := uniqueEmail()
		payload, rec := env.signUp(t, "Reset", email, testPassword, "client")
		env.trackToken(payload)
		id := userID(t, payload)
		refresh := mustCookie(t, rec, authz.RefreshCookie)
		env.track(refresh.Value)

		var before int64
		if err := env.db.Model(&model.Verification{}).Count(&before).Error; err != nil {
			t.Fatal(err)
		}
		code, body, _ := env.postJSON(t, "/api/v1/auth/password/forgot", "", map[string]any{"email": "nobody-" + email}, nil)
		env.track("nobody-" + email)
		if code != http.StatusOK || len(body) != 1 || body["ok"] != true || strings.Contains(recBody(body), "@") {
			t.Fatalf("forgot unknown %#v", body)
		}
		var afterUnknown int64
		if err := env.db.Model(&model.Verification{}).Count(&afterUnknown).Error; err != nil {
			t.Fatal(err)
		}
		if afterUnknown != before {
			t.Fatal("unknown email created a verification row")
		}
		code, body, _ = env.postJSON(t, "/api/v1/auth/password/forgot", "", map[string]any{"email": ""}, nil)
		assertError(t, code, body, http.StatusBadRequest, "invalid")
		code, body, _ = env.postJSON(t, "/api/v1/auth/password/forgot", "", map[string]any{"email": email}, nil)
		if code != http.StatusOK || len(body) != 1 || strings.Contains(recBody(body), email) {
			t.Fatalf("forgot known %#v", body)
		}
		env.assertResetRow(t, id)

		raw, err := env.svc.startPasswordReset(context.Background(), email)
		if err != nil || raw == "" {
			t.Fatalf("reset token %v", err)
		}
		env.track(raw)
		var row model.Verification
		if err := env.db.Where("value = ?", hashSecret(raw)).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		if row.Value == raw || !isHex64(row.Value) || strings.Contains(row.Value, ".") {
			t.Fatal("reset token was not stored as a hash")
		}
		const replacement = "pw-replacement-horse"
		env.track(replacement)
		feedHash := strings.Repeat("c", 64)
		if err := env.db.Model(&model.User{}).Where("id = ?", id).Update("calendar_token_hash", feedHash).Error; err != nil {
			t.Fatal(err)
		}
		code, body, _ = env.postJSON(t, "/api/v1/auth/password/reset", "", map[string]any{"token": raw, "password": "short"}, nil)
		assertError(t, code, body, http.StatusBadRequest, "weak_password")
		code, body, _ = env.postJSON(t, "/api/v1/auth/password/reset", "", map[string]any{"token": raw, "password": replacement}, nil)
		if code != http.StatusOK || len(body) != 1 {
			t.Fatalf("reset %#v", body)
		}
		var after model.User
		if err := env.db.Where("id = ?", id).Take(&after).Error; err != nil || after.CalendarTokenHash != nil {
			t.Fatal("a password reset left the calendar feed working")
		}
		code, body, _ = env.postJSON(t, "/api/v1/auth/password/reset", "", map[string]any{"token": raw, "password": replacement}, nil)
		assertError(t, code, body, http.StatusBadRequest, "invalid")
		code, body, _ = env.postJSON(t, "/api/v1/auth/refresh", refresh.Value, nil, nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")
		code, body, _ = env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": testPassword}, nil)
		assertError(t, code, body, http.StatusUnauthorized, "unauthorized")
		code, body, _ = env.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": replacement}, nil)
		if code != http.StatusOK || body["accessToken"] == nil {
			t.Fatalf("new password %d", code)
		}
		env.trackToken(body)

		expiredRaw := "expired-reset-token-value"
		env.track(expiredRaw)
		stamp := time.Now().UTC().Add(-time.Hour)
		if err := env.db.Create(&model.Verification{
			ID:         uuid.New(),
			Identifier: resetPrefix + id.String(),
			Value:      hashSecret(expiredRaw),
			ExpiresAt:  time.Now().UTC().Add(-time.Minute),
			CreatedAt:  &stamp,
			UpdatedAt:  &stamp,
		}).Error; err != nil {
			t.Fatal(err)
		}
		code, body, _ = env.postJSON(t, "/api/v1/auth/password/reset", "", map[string]any{"token": expiredRaw, "password": replacement}, nil)
		assertError(t, code, body, http.StatusBadRequest, "invalid")

		emailToken, err := env.svc.issueEmailVerification(context.Background(), id)
		if err != nil || emailToken == "" {
			t.Fatal(err)
		}
		env.track(emailToken)
		if env.userByEmail(t, email).EmailVerified {
			t.Fatal("email verified before the token was used")
		}
		code, body, _ = env.postJSON(t, "/api/v1/auth/email/verify", "", map[string]any{"token": emailToken}, nil)
		if code != http.StatusOK || len(body) != 1 {
			t.Fatalf("verify email %#v", body)
		}
		if !env.userByEmail(t, email).EmailVerified {
			t.Fatal("email was not marked verified")
		}
		code, body, _ = env.postJSON(t, "/api/v1/auth/email/verify", "", map[string]any{"token": emailToken}, nil)
		assertError(t, code, body, http.StatusBadRequest, "invalid")
	})

	t.Run("secure cookies", func(t *testing.T) {
		email := uniqueEmail()
		env.track(email, testPassword)
		code, body, rec := env.postSecure(t, "/api/v1/auth/sign-up", map[string]any{
			"consents": testConsents, "name": "Secure", "email": email, "password": testPassword, "role": "client",
		})
		if code != http.StatusOK {
			t.Fatalf("secure sign-up %d", code)
		}
		env.trackToken(body)
		access := mustCookie(t, rec, authz.AccessCookie)
		refresh := mustCookie(t, rec, authz.RefreshCookie)
		if !access.Secure || !refresh.Secure || !access.HttpOnly || !refresh.HttpOnly {
			t.Fatal("https origin did not set Secure HttpOnly cookies")
		}
	})
}

type env struct {
	db      *gorm.DB
	router  *gin.Engine
	secure  *gin.Engine
	svc     *Service
	logs    *bytes.Buffer
	secrets []string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	url := testdb.URL(t)
	db, err := database.Open(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Up(context.Background(), db.Gorm()); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	svc, err := NewService(db.Gorm(), testAccessSecret, testRefreshSecret, log)
	if err != nil {
		t.Fatal(err)
	}
	// The admin vetting queue lives in its own package; mount it so the admin
	// gate is still exercised through the same router.
	adminSvc, err := admin.NewService(db.Gorm(), log)
	if err != nil {
		t.Fatal(err)
	}
	mount := func(secure bool) func(*gin.Engine) {
		return func(r *gin.Engine) {
			h := NewHandler(svc, secure)
			h.Mount(r)
			admin.NewHandler(adminSvc, h.Parser(), acl.NewService(db.Gorm())).Mount(r)
			// The therapist gate is exercised through a stand-in route. The real
			// bookings read lives in internal/bookings and has its own tests.
			r.GET("/api/v1/therapist/bookings", authz.RequireTherapist(h.Parser()), func(c *gin.Context) {
				c.JSON(http.StatusOK, gin.H{"ok": true, "bookings": []any{}})
			})
		}
	}
	e := &env{
		db:     db.Gorm(),
		router: httpserver.New(log, db, httpserver.Options{Mount: mount(false)}),
		secure: httpserver.New(log, db, httpserver.Options{Mount: mount(true)}),
		svc:    svc,
		logs:   &logs,
	}
	t.Cleanup(func() { e.assertLogsClean(t) })
	return e
}

func (e *env) track(values ...string) {
	for _, value := range values {
		if len(value) >= 8 {
			e.secrets = append(e.secrets, value)
		}
	}
}

func (e *env) trackToken(payload map[string]any) {
	if token, _ := payload["accessToken"].(string); token != "" {
		e.track(token)
	}
	if token, _ := payload["challengeToken"].(string); token != "" {
		e.track(token)
	}
	if secret, _ := payload["secret"].(string); secret != "" {
		e.track(secret)
	}
}

func (e *env) assertLogsClean(t *testing.T) {
	t.Helper()
	text := e.logs.String()
	for _, secret := range e.secrets {
		if strings.Contains(text, secret) {
			t.Fatalf("log contains a secret of length %d", len(secret))
		}
	}
}

func (e *env) signUp(t *testing.T, name, email, pw, role string) (map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	e.track(email, pw, name)
	code, body, rec := e.postJSON(t, "/api/v1/auth/sign-up", "", map[string]any{
		"consents": testConsents, "name": name, "email": email, "password": pw, "role": role,
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("sign-up %d %#v", code, keysOf(body))
	}
	e.trackToken(body)
	return body, rec
}

func (e *env) postJSON(t *testing.T, path, bearer string, payload map[string]any, cookies []*http.Cookie) (int, map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	var raw string
	if payload != nil {
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		raw = string(body)
	}
	return e.do(t, e.router, http.MethodPost, path, bearer, raw, cookies)
}

func (e *env) postSecure(t *testing.T, path string, payload map[string]any) (int, map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return e.do(t, e.secure, http.MethodPost, path, "", string(body), nil)
}

func (e *env) get(t *testing.T, path, bearer string, cookies []*http.Cookie) (int, map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	return e.do(t, e.router, http.MethodGet, path, bearer, "", cookies)
}

func (e *env) do(t *testing.T, router *gin.Engine, method, path, bearer, body string, cookies []*http.Cookie) (int, map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for _, ck := range cookies {
		req.AddCookie(ck)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("%s %s status %d decode %s", method, path, rec.Code, rec.Body.String())
	}
	return rec.Code, payload, rec
}

func (e *env) userByEmail(t *testing.T, email string) model.User {
	t.Helper()
	var user model.User
	if err := e.db.Where("lower(email) = ?", strings.ToLower(email)).Take(&user).Error; err != nil {
		t.Fatal(err)
	}
	return user
}

func (e *env) passwordHash(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var account model.Account
	if err := e.db.Where("user_id = ? AND provider_id = ?", id, credentialProvider).Take(&account).Error; err != nil {
		t.Fatal(err)
	}
	if account.Password == nil {
		t.Fatal("missing password hash")
	}
	e.track(*account.Password)
	return *account.Password
}

func (e *env) refreshCount(t *testing.T, id uuid.UUID) int64 {
	t.Helper()
	var n int64
	if err := e.db.Model(&model.RefreshToken{}).Where("user_id = ?", id).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) assertResetRow(t *testing.T, id uuid.UUID) {
	t.Helper()
	var row model.Verification
	if err := e.db.Where("identifier = ?", resetPrefix+id.String()).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if !isHex64(row.Value) || strings.Contains(row.Value, ".") {
		t.Fatal("forgot-password token was not stored hashed")
	}
	if !row.ExpiresAt.After(time.Now().Add(30*time.Minute)) || !row.ExpiresAt.Before(time.Now().Add(2*time.Hour)) {
		t.Fatalf("reset expiry %s", row.ExpiresAt)
	}
}

// enrolTOTP turns two-factor on for the signed-in account and returns an
// access token from a fresh sign-in that carries the twoFactor claim.
func (e *env) enrolTOTP(t *testing.T, email, password, access string) string {
	t.Helper()
	code, body, _ := e.postJSON(t, "/api/v1/auth/two-factor/setup", access, map[string]any{"password": password}, nil)
	if code != http.StatusOK {
		t.Fatalf("setup %d %#v", code, keysOf(body))
	}
	secret := body["secret"].(string)
	e.track(secret, body["totpUri"].(string))
	fresh, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	code, body, _ = e.postJSON(t, "/api/v1/auth/two-factor/enable", access, map[string]any{"code": fresh}, nil)
	if code != http.StatusOK {
		t.Fatalf("enable %d %#v", code, keysOf(body))
	}
	for _, item := range stringList(t, body["backupCodes"]) {
		e.track(item)
	}
	return e.accessFromSignInWith(t, email, password)
}

func (e *env) accessFromSignIn(t *testing.T, email string) string {
	t.Helper()
	return e.accessFromSignInWith(t, email, testPassword)
}

func (e *env) accessFromSignInWith(t *testing.T, email, password string) string {
	t.Helper()
	code, body, _ := e.postJSON(t, "/api/v1/auth/sign-in", "", map[string]any{"email": email, "password": password}, nil)
	if code != http.StatusOK || body["challengeToken"] == nil {
		t.Fatalf("expected challenge %d %#v", code, keysOf(body))
	}
	challenge := body["challengeToken"].(string)
	e.track(challenge)
	var factor model.TwoFactor
	user := e.userByEmail(t, email)
	if err := e.db.Where("user_id = ?", user.ID).Take(&factor).Error; err != nil {
		t.Fatal(err)
	}
	fresh := e.nextTOTP(t, user.ID, factor.Secret)
	code, body, _ = e.postJSON(t, "/api/v1/auth/two-factor/verify", challenge, map[string]any{"code": fresh}, nil)
	if code != http.StatusOK {
		t.Fatalf("verify for access %d", code)
	}
	e.trackToken(body)
	e.track(factor.Secret)
	return body["accessToken"].(string)
}

func assertError(t *testing.T, code int, body map[string]any, want int, errorCode string) {
	t.Helper()
	if code != want || body["ok"] != false || body["error"] != errorCode || len(body) != 2 {
		t.Fatalf("status %d body %#v, want %d %s", code, body, want, errorCode)
	}
}

func assertEmptyList(t *testing.T, code int, body map[string]any, field string) {
	t.Helper()
	list, ok := body[field].([]any)
	if code != http.StatusOK || body["ok"] != true || !ok || len(list) != 0 || len(body) != 2 {
		t.Fatalf("list %s status %d body %#v", field, code, body)
	}
}

func assertAccessClean(t *testing.T, token, password, hash, email string) map[string]any {
	t.Helper()
	raw, claims := jwtPayload(t, token)
	assertKeys(t, claims, "sub", "role", "twoFactor", "typ", "iat", "exp", "jti")
	for _, secret := range []string{password, hash, email, "password", "argon2"} {
		if secret != "" && strings.Contains(raw, secret) {
			t.Fatal("access payload contains a password, hash, or email")
		}
	}
	return claims
}

func jwtPayload(t *testing.T, token string) (string, map[string]any) {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token segments %d", len(parts))
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(body, &claims); err != nil {
		t.Fatal(err)
	}
	return string(body), claims
}

func assertKeys(t *testing.T, claims map[string]any, keys ...string) {
	t.Helper()
	if len(claims) != len(keys) {
		t.Fatalf("keys %#v", claims)
	}
	for _, key := range keys {
		if _, ok := claims[key]; !ok {
			t.Fatalf("missing %s in %#v", key, claims)
		}
	}
}

func numeric(t *testing.T, claims map[string]any, key string) int64 {
	t.Helper()
	n, ok := claims[key].(float64)
	if !ok {
		t.Fatalf("%s is %T", key, claims[key])
	}
	return int64(n)
}

func userID(t *testing.T, payload map[string]any) uuid.UUID {
	t.Helper()
	user, ok := payload["user"].(map[string]any)
	if !ok {
		t.Fatalf("user %#v", payload["user"])
	}
	id, err := uuid.Parse(user["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func stringList(t *testing.T, value any) []string {
	t.Helper()
	items, ok := value.([]any)
	if !ok || len(items) == 0 {
		t.Fatalf("list %#v", value)
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i], ok = item.(string)
		if !ok || out[i] == "" {
			t.Fatal("backup code type")
		}
	}
	return out
}

func findCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == name {
			return ck
		}
	}
	return nil
}

func mustCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	ck := findCookie(rec, name)
	if ck == nil {
		t.Fatalf("missing cookie %s", name)
	}
	return ck
}

func keysOf(body map[string]any) []string {
	keys := make([]string, 0, len(body))
	for key := range body {
		keys = append(keys, key)
	}
	return keys
}

func recBody(body map[string]any) string {
	raw, _ := json.Marshal(body)
	return string(raw)
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func isHex64(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func uniqueEmail() string {
	return "user-" + uuid.NewString() + "@example.com"
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

// testConsents is what every sign-up form sends.
var testConsents = []string{"terms", "age_18"}

// nextTOTP returns a code the factor will still accept: one from the earliest
// step after the last accepted one, within the one-step skew. A test that
// needs more codes than that waits for the next step.
func (e *env) nextTOTP(t *testing.T, userID uuid.UUID, secret string) string {
	t.Helper()
	var factor model.TwoFactor
	if err := e.db.Where("user_id = ?", userID).Take(&factor).Error; err != nil {
		t.Fatal(err)
	}
	current := time.Now().Unix() / 30
	step := max(current, factor.LastUsedStep+1)
	for step > current+1 {
		time.Sleep(time.Second)
		current = time.Now().Unix() / 30
	}
	code, err := totp.GenerateCode(secret, time.Unix(step*30, 0))
	if err != nil {
		t.Fatal(err)
	}
	return code
}
