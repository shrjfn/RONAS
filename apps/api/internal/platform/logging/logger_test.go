package logging_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/ronas/api/internal/platform/logging"
)

func TestIntakeSentenceIsAbsentFromLogRecord(t *testing.T) {
	const sentence = "I have not slept since the intake and I keep replaying the session."
	var buf bytes.Buffer
	logger := logging.New(&buf)
	logger.Info(
		"profile write",
		slog.String("route", "/healthz"),
		slog.String("intake", sentence),
	)

	out := buf.String()
	if out == "" {
		t.Fatal("expected a log record")
	}
	if strings.Contains(out, sentence) {
		t.Fatal("intake sentence leaked into the log record")
	}
	if !strings.Contains(out, "/healthz") {
		t.Fatalf("route was dropped from the log record: %s", out)
	}
	if !strings.Contains(out, "[redacted]") {
		t.Fatalf("expected the intake field to be redacted, got %s", out)
	}
}

func TestDatabaseURLIsAbsentFromLogRecord(t *testing.T) {
	const databaseURL = "postgres://ronas:super-secret-password@postgres:5432/ronas?sslmode=disable"
	var buf bytes.Buffer
	logger := logging.New(&buf, databaseURL)
	logger.Info("startup", slog.String("detail", "dial "+databaseURL))

	out := buf.String()
	if strings.Contains(out, databaseURL) || strings.Contains(out, "super-secret-password") {
		t.Fatal("database URL leaked into the log record")
	}
	if !strings.Contains(out, "[redacted]") {
		t.Fatalf("expected the database URL to be redacted, got %s", out)
	}
}
