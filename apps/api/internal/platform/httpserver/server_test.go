package httpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ronas/api/internal/platform/httpserver"
	"github.com/ronas/api/internal/platform/logging"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(context.Context) error { return s.err }

func TestHealthzDatabaseUp(t *testing.T) {
	r := httpserver.New(slog.New(slog.NewTextHandler(io.Discard, nil)), stubPinger{}, httpserver.Options{})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	assertHealth(t, w.Body.Bytes(), true)
}

func TestHealthzDatabaseDownOmitsSecrets(t *testing.T) {
	const secret = "postgres://ronas:super-secret-password@postgres:5432/ronas?sslmode=disable"
	var logs bytes.Buffer
	r := httpserver.New(logging.New(&logs, secret), stubPinger{
		err: errors.New("connect " + secret),
	}, httpserver.Options{})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", w.Code)
	}
	assertHealth(t, w.Body.Bytes(), false)
	if strings.Contains(w.Body.String(), secret) || strings.Contains(w.Body.String(), "super-secret-password") {
		t.Fatalf("secret leaked into the health body: %s", w.Body.String())
	}
	if strings.Contains(logs.String(), secret) || strings.Contains(logs.String(), "super-secret-password") {
		t.Fatal("secret leaked into the health log")
	}
}

func TestUnmountedServerHasNoAuthRoutes(t *testing.T) {
	r := httpserver.New(slog.New(slog.NewTextHandler(io.Discard, nil)), stubPinger{}, httpserver.Options{})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/sign-in", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", w.Code)
	}
}

func TestCORSCredentialsOnlyWhenOriginConfigured(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	open := httpserver.New(log, stubPinger{}, httpserver.Options{})
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	w := httptest.NewRecorder()
	open.ServeHTTP(w, req)
	if w.Header().Get("Access-Control-Allow-Credentials") != "" || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("credentials were allowed without an origin configured")
	}

	const origin = "http://localhost:3000"
	locked := httpserver.New(log, stubPinger{}, httpserver.Options{CORSOrigin: origin})

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", "http://evil.example")
	locked.ServeHTTP(w, req)
	if w.Header().Get("Access-Control-Allow-Credentials") != "" || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("credentials were reflected for a different origin")
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", origin)
	locked.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "true" || w.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("cors headers %v", w.Header())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodOptions, "/api/v1/auth/sign-in", nil)
	req.Header.Set("Origin", origin)
	locked.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("preflight status %d", w.Code)
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "true" || w.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Fatal("preflight missing credentialed CORS")
	}
}

func assertHealth(t *testing.T, body []byte, ok bool) {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("body %s: %v", body, err)
	}
	if len(payload) != 1 {
		t.Fatalf("body has extra fields: %s", body)
	}
	got, isBool := payload["ok"].(bool)
	if !isBool || got != ok {
		t.Fatalf("ok = %v, want %v", payload["ok"], ok)
	}
}
