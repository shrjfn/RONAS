package config_test

import (
	"strings"
	"testing"

	"github.com/ronas/api/internal/platform/config"
)

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	_, err := config.Load()
	if err == nil {
		t.Fatal("expected DATABASE_URL to be required")
	}
	if strings.Contains(err.Error(), "postgres://") || strings.Contains(err.Error(), "@") {
		t.Fatalf("config error includes a database URL: %s", err)
	}
}

func TestLoadDefaults(t *testing.T) {
	const databaseURL = "postgres://ronas:ronas@127.0.0.1:5432/ronas?sslmode=disable"
	t.Setenv("DATABASE_URL", databaseURL)
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("MATCHING_MODEL", "")
	t.Setenv("CLASSIFIER_MODEL", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8090" {
		t.Fatalf("HTTP_ADDR = %q, want :8090", cfg.HTTPAddr)
	}
	if cfg.MatchingModel != "claude-sonnet-5" {
		t.Fatalf("MATCHING_MODEL = %q", cfg.MatchingModel)
	}
	if cfg.ClassifierModel != "claude-haiku-4-5" {
		t.Fatalf("CLASSIFIER_MODEL = %q", cfg.ClassifierModel)
	}

	foundURL := false
	foundPassword := false
	for _, secret := range cfg.Secrets() {
		if secret == databaseURL {
			foundURL = true
		}
		if secret == "ronas" && secret != databaseURL {
			foundPassword = true
		}
	}
	if !foundURL {
		t.Fatal("database URL missing from redaction list")
	}
	// The local password is shorter than the logger's scrub floor. The full URL is still listed.
	if foundPassword {
		t.Fatal("short password was returned as its own secret")
	}
}

func TestValidateAuthRejectsShortOrEqualSecrets(t *testing.T) {
	const secret = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	cfg := config.Config{JWTAccessSecret: secret, JWTRefreshSecret: secret}
	err := cfg.ValidateAuth()
	if err == nil {
		t.Fatal("equal secrets were accepted")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatal("validation error includes the secret")
	}
	cfg.JWTRefreshSecret = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := cfg.ValidateAuth(); err != nil {
		t.Fatal(err)
	}
	cfg.JWTAccessSecret = "short"
	if err := cfg.ValidateAuth(); err == nil {
		t.Fatal("short secret was accepted")
	}
}

func TestSecureCookiesFollowPublicOrigin(t *testing.T) {
	if !(config.Config{AppBaseURL: "https://ronas.example"}).SecureCookies() {
		t.Fatal("https origin should mark cookies Secure")
	}
	if (config.Config{AppBaseURL: "http://127.0.0.1:8080"}).SecureCookies() {
		t.Fatal("http origin should leave cookies unsecured")
	}
	if (config.Config{}).SecureCookies() {
		t.Fatal("empty origin should leave cookies unsecured")
	}
}

func TestIsProduction(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://ronas:ronas@127.0.0.1:5432/ronas?sslmode=disable")
	for value, want := range map[string]bool{
		"": true, "developement": true, "staging": true, "production": true, " Production ": true,
		"development": false, " Development ": false, "test": false,
	} {
		t.Setenv("APP_ENV", value)
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.IsProduction() != want {
			t.Fatalf("APP_ENV=%q: got %v", value, cfg.IsProduction())
		}
	}
}

func TestLoadReadsSuperAdminAndScrubsIt(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://ronas:ronas@127.0.0.1:5432/ronas?sslmode=disable")
	t.Setenv("SUPER_ADMIN_EMAIL", "  owner@example.com ")
	t.Setenv("SUPER_ADMIN_PASSWORD", " keep spaces 12345 ")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SuperAdminEmail != "owner@example.com" || cfg.SuperAdminPassword != " keep spaces 12345 " {
		t.Fatalf("loaded %q %q", cfg.SuperAdminEmail, cfg.SuperAdminPassword)
	}
	var email, pw bool
	for _, s := range cfg.Secrets() {
		email = email || s == cfg.SuperAdminEmail
		pw = pw || s == cfg.SuperAdminPassword
	}
	if !email || !pw {
		t.Fatal("the logger would not scrub the super admin values")
	}
}
