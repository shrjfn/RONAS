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
		cfg.AppEnv = ""
		if err := cfg.ValidateAuth(); err != nil {
			t.Fatalf("a non-production start must still accept the dev secret %s: %v", dev, err)
		}
	}
	ok := config.Config{AppEnv: "production", JWTAccessSecret: good + "A", JWTRefreshSecret: good + "R"}
	if err := ok.ValidateAuth(); err != nil {
		t.Fatalf("production refused real secrets: %v", err)
	}
}
