package migrations_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// AutoMigrate is allowed in this package and nowhere else, so the schema has
// one owner.
func TestOnlyMigrationsPackageCallsAutoMigrate(t *testing.T) {
	root := moduleRoot(t)
	owner := filepath.Join(root, "internal", "migrations")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "vendor" || d.Name() == ".git" || path == owner {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(body)
		if strings.Contains(text, "AutoMigrate(") {
			t.Errorf("%s calls AutoMigrate outside internal/migrations", path)
		}
		if strings.Contains(text, "pressly/goose") {
			t.Errorf("%s imports goose", path)
		}
		if strings.Contains(text, "libsql") || strings.Contains(text, "tursodatabase") {
			t.Errorf("%s imports Turso", path)
		}
		if strings.Contains(text, "sqlc") {
			t.Errorf("%s references sqlc", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}
