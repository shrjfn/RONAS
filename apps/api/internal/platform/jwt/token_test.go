package jwt_test

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/platform/jwt"
)

func TestAccessClaimsOmitPasswordAndKeepTwoFactorFalse(t *testing.T) {
	issuer := testIssuer(t)
	userID := uuid.New()
	const password = "s3cret-password-value"
	const hash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA"

	signed, err := issuer.SignAccess(userID, "client", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	raw, claims := payload(t, signed)
	if strings.Contains(raw, password) || strings.Contains(raw, hash) || strings.Contains(raw, "password") {
		t.Fatal("access payload contains a password or a hash")
	}
	assertKeys(t, claims, "sub", "role", "twoFactor", "typ", "iat", "exp", "jti")
	if claims["twoFactor"] != false {
		t.Fatalf("twoFactor = %v", claims["twoFactor"])
	}
	if claims["typ"] != jwt.TypAccess || claims["role"] != "client" || claims["sub"] != userID.String() {
		t.Fatalf("claims %#v", claims)
	}
	iat, exp := numeric(t, claims, "iat"), numeric(t, claims, "exp")
	if exp-iat != int64(jwt.AccessTTL/time.Second) {
		t.Fatalf("ttl %d", exp-iat)
	}
	header := headerJSON(t, signed)
	if header["alg"] != "HS256" {
		t.Fatalf("alg %v", header["alg"])
	}

	access, err := issuer.ParseAccess(signed)
	if err != nil {
		t.Fatal(err)
	}
	if access.UserID != userID || access.Role != "client" || access.TwoFactor || access.JTI == "" {
		t.Fatalf("parsed %#v", access)
	}
}

func TestRefreshAndChallengeAreNotAccessTokens(t *testing.T) {
	issuer := testIssuer(t)
	userID := uuid.New()
	now := time.Now()

	refresh, exp, err := issuer.SignRefresh(userID, uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	if exp.Sub(now.Truncate(time.Second)) < jwt.RefreshTTL-time.Second {
		t.Fatalf("refresh expiry %s", exp)
	}
	raw, claims := payload(t, refresh)
	if strings.Contains(raw, "password") || claims["typ"] != jwt.TypRefresh {
		t.Fatal("refresh payload")
	}
	assertKeys(t, claims, "sub", "typ", "iat", "exp", "jti")
	if _, err := issuer.ParseAccess(refresh); err == nil {
		t.Fatal("refresh token was accepted as access")
	}
	if _, err := issuer.ParseRefresh(refresh); err != nil {
		t.Fatal(err)
	}

	challenge, err := issuer.SignChallenge(userID, now)
	if err != nil {
		t.Fatal(err)
	}
	_, challengeClaims := payload(t, challenge)
	assertKeys(t, challengeClaims, "sub", "typ", "iat", "exp", "jti")
	if challengeClaims["typ"] != "2fa" {
		t.Fatalf("typ %v", challengeClaims["typ"])
	}
	if numeric(t, challengeClaims, "exp")-numeric(t, challengeClaims, "iat") != int64(jwt.ChallengeTTL/time.Second) {
		t.Fatal("challenge ttl")
	}
	if _, err := issuer.ParseAccess(challenge); err == nil {
		t.Fatal("challenge token was accepted as access")
	}
	if _, err := issuer.ParseRefresh(challenge); err == nil {
		t.Fatal("challenge token was accepted as refresh")
	}
	parsed, err := issuer.ParseChallenge(challenge)
	if err != nil || parsed.UserID != userID {
		t.Fatalf("challenge parse %v %v", parsed, err)
	}
}

func TestExpiredAccessTokenIsRejected(t *testing.T) {
	issuer := testIssuer(t)
	signed, err := issuer.SignAccess(uuid.New(), "therapist", true, time.Now().Add(-jwt.AccessTTL-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := issuer.ParseAccess(signed); err == nil {
		t.Fatal("expired access token was accepted")
	}
}

func TestWrongSecretIsRejected(t *testing.T) {
	issuer := testIssuer(t)
	other, err := jwt.New(strings.Repeat("c", 32), strings.Repeat("d", 32))
	if err != nil {
		t.Fatal(err)
	}
	signed, err := issuer.SignAccess(uuid.New(), "admin", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.ParseAccess(signed); err == nil {
		t.Fatal("access token signed by another secret was accepted")
	}
}

func TestNewRejectsShortOrEqualSecrets(t *testing.T) {
	if _, err := jwt.New("short", strings.Repeat("b", 32)); err == nil {
		t.Fatal("short secret was accepted")
	}
	same := strings.Repeat("a", 32)
	if _, err := jwt.New(same, same); err == nil {
		t.Fatal("equal secrets were accepted")
	}
}

func testIssuer(t *testing.T) *jwt.Issuer {
	t.Helper()
	issuer, err := jwt.New(strings.Repeat("a", 32), strings.Repeat("b", 32))
	if err != nil {
		t.Fatal(err)
	}
	return issuer
}

func payload(t *testing.T, token string) (string, map[string]any) {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("segments %d", len(parts))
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

func headerJSON(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	body, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	var header map[string]any
	if err := json.Unmarshal(body, &header); err != nil {
		t.Fatal(err)
	}
	return header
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
