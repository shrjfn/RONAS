package config_test

import (
	"os"
	"path/filepath"
	"regexp"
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

// Only nginx on 127.0.0.1:8080 may be published. Postgres, the API (8090), and
// Next (3000) stay on the Compose network.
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
	if len(ports) != 1 || ports[0] != "127.0.0.1:8080:8080" {
		t.Fatalf("published ports = %v, want only 127.0.0.1:8080:8080", ports)
	}
}

// Every JWT secret default in the compose file is public, so production must
// refuse it. If the default changes, add the new value to the guard.
func TestProductionRefusesTheComposeDevSecrets(t *testing.T) {
	re := regexp.MustCompile(`(?m)^\s*JWT_(ACCESS|REFRESH)_SECRET:\s*\$\{[A-Z_]+:-([^}]+)\}`)
	found := map[string]string{}
	for _, m := range re.FindAllStringSubmatch(composeFile(t), -1) {
		found[m[1]] = m[2]
	}
	if len(found) != 2 {
		t.Fatalf("expected a default for both JWT secrets in the compose file, found %d", len(found))
	}
	good := "production-secret-0123456789abcdefghij"
	for name, dev := range found {
		cfg := config.Config{AppEnv: "production", JWTAccessSecret: good + "A", JWTRefreshSecret: good + "R"}
		if name == "ACCESS" {
			cfg.JWTAccessSecret = dev
		} else {
			cfg.JWTRefreshSecret = dev
		}
		if err := cfg.ValidateAuth(); err == nil {
			t.Fatalf("production accepted the compose dev %s secret", strings.ToLower(name))
		}
		cfg.AppEnv = ""
		if err := cfg.ValidateAuth(); err != nil {
			t.Fatalf("a non-production start must still accept the dev %s secret: %v", strings.ToLower(name), err)
		}
	}
	ok := config.Config{AppEnv: "production", JWTAccessSecret: good + "A", JWTRefreshSecret: good + "R"}
	if err := ok.ValidateAuth(); err != nil {
		t.Fatalf("production refused real secrets: %v", err)
	}
}
