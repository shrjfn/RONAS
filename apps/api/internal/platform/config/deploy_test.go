package config_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ronas/api/internal/platform/config"
)

func composeFile(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	// apps/api/internal/platform/config -> repository root
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", ".."))
	body, err := os.ReadFile(filepath.Join(root, "deploy", "docker-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// Only nginx may be published, on a loopback host port, to its container port
// 8080. Postgres, the API (8090), and Next (3000) stay on the Compose network.
// The host port is the deployment's choice (1090 today); the host nginx
// proxies to it.
func TestComposePublishesOnlyTheLoopbackEdgePort(t *testing.T) {
	var ports []string
	inPorts := false
	for _, line := range strings.Split(composeFile(t), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		switch {
		case trimmed == "ports:":
			inPorts = true
		case inPorts && strings.HasPrefix(trimmed, "- "):
			ports = append(ports, strings.Trim(strings.TrimPrefix(trimmed, "- "), `"' `))
		default:
			inPorts = false
		}
	}
	if len(ports) != 1 {
		t.Fatalf("published ports = %v, want exactly one (nginx)", ports)
	}
	parts := strings.Split(ports[0], ":")
	if len(parts) != 3 || parts[0] != "127.0.0.1" || parts[2] != "8080" || parts[1] == "" {
		t.Fatalf("published port = %q, want 127.0.0.1:<host port>:8080", ports[0])
	}
}

func nginxConf(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", ".."))
	body, err := os.ReadFile(filepath.Join(root, "deploy", "nginx", "nginx.conf"))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// The in-stack nginx sets the baseline security headers on every response and
// never sends an absolute redirect that leaks its internal port.
func TestNginxSendsSecurityHeadersAndRelativeRedirects(t *testing.T) {
	conf := nginxConf(t)
	for _, want := range []string{
		"absolute_redirect off;",
		`add_header Strict-Transport-Security "max-age=31536000" always;`,
		`add_header X-Content-Type-Options "nosniff" always;`,
		`add_header X-Frame-Options "DENY" always;`,
		`add_header Referrer-Policy "strict-origin-when-cross-origin" always;`,
		"add_header Permissions-Policy ",
		"add_header Content-Security-Policy \"frame-ancestors 'none';",
		"script-src 'self' 'unsafe-inline';",
		"form-action 'self'",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("nginx.conf is missing %s", want)
		}
	}
	// add_header in a location would replace, not extend, the server's set.
	inLocation := false
	for _, line := range strings.Split(conf, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "location "):
			inLocation = true
		case trimmed == "}":
			inLocation = false
		case inLocation && strings.HasPrefix(trimmed, "add_header"):
			t.Fatalf("a location sets its own headers and drops the security set: %s", trimmed)
		}
	}
}

// Every JWT dev secret is public, so production must refuse it.
func TestProductionRefusesTheComposeDevSecrets(t *testing.T) {
	good := "production-secret-0123456789abcdefghij"
	devs := []string{"local-dev-access-secret-0123456789abcd", "local-dev-refresh-secret-0123456789ab"}
	for _, dev := range devs {
		cfg := config.Config{AppEnv: "production", JWTAccessSecret: dev, JWTRefreshSecret: good + "R"}
		if err := cfg.ValidateAuth(); err == nil {
			t.Fatalf("production accepted the dev secret: %s", dev)
		}
		cfg = config.Config{AppEnv: "production", JWTAccessSecret: good + "A", JWTRefreshSecret: dev}
		if err := cfg.ValidateAuth(); err == nil {
			t.Fatalf("production accepted the dev secret: %s", dev)
		}
		cfg.AppEnv = "development"
		if err := cfg.ValidateAuth(); err != nil {
			t.Fatalf("a non-production start must still accept the dev secret %s: %v", dev, err)
		}
	}
	ok := config.Config{AppEnv: "production", JWTAccessSecret: good + "A", JWTRefreshSecret: good + "R"}
	if err := ok.ValidateAuth(); err != nil {
		t.Fatalf("production refused real secrets: %v", err)
	}
}
