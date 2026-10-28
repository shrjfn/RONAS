// Package testdb starts a throwaway Postgres 16 for schema tests.
package testdb

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/ronas/api/internal/platform/database"
)

// URL returns a Postgres URL. TEST_DATABASE_URL is used when set.
// Otherwise a throwaway Postgres 16 process is started and stopped with the test.
func URL(t *testing.T) string {
	t.Helper()
	if env := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")); env != "" {
		waitReady(t, env)
		return env
	}
	port := freePort(t)
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("ronas-pg-%d", os.Getpid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Version(embeddedpostgres.V16).
		Port(uint32(port)).
		Database("ronas").
		Username("ronas").
		Password("ronas").
		Locale("C").
		Encoding("UTF8").
		RuntimePath(dir).
		StartTimeout(90 * time.Second).
		Logger(&logs))
	if err := pg.Start(); err != nil {
		detail := logs.String()
		if len(detail) > 2000 {
			detail = detail[len(detail)-2000:]
		}
		t.Fatalf("start postgres: %v\n%s", err, detail)
	}
	t.Cleanup(func() {
		_ = pg.Stop()
		_ = os.RemoveAll(dir)
	})
	url := fmt.Sprintf("postgres://ronas:ronas@127.0.0.1:%d/ronas?sslmode=disable", port)
	waitReady(t, url)
	return url
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func waitReady(t *testing.T, url string) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	var last error
	for time.Now().Before(deadline) {
		db, err := database.Open(url)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			err = db.Ping(ctx)
			cancel()
			_ = db.Close()
			if err == nil {
				return
			}
		}
		last = err
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("postgres not ready: %v", last)
}
