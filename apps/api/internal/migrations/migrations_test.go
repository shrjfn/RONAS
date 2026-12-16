package migrations_test

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/ronas/api/internal/migrations"
	"github.com/ronas/api/internal/platform/database"
	"github.com/ronas/api/internal/platform/testdb"
	"gorm.io/gorm"
)

// TestMigrations starts one throwaway Postgres and gives each case its own
// empty database on it.
func TestMigrations(t *testing.T) {
	url := testdb.URL(t)
	cases := []struct {
		name string
		run  func(t *testing.T, db *gorm.DB)
	}{
		{"creates the schema and is idempotent", testCreatesAndIsIdempotent},
		{"repairs drift", testRepairsDrift},
		{"keeps data and enforces constraints", testKeepsData},
		{"runs concurrently", testConcurrent},
		{"rolls back a failed migration", testRollsBack},
		{"records applied migrations", testRecordsVersions},
		{"upgrades a database from before schema_migrations", testUpgradesLegacy},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.run(t, emptyDB(t, url, fmt.Sprintf("case_%d", i)))
		})
	}
	t.Run("needs a database", func(t *testing.T) {
		if err := migrations.Up(context.Background(), nil); !errors.Is(err, migrations.ErrNoDatabase) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("version list", func(t *testing.T) {
		versions := migrations.Versions()
		if len(versions) == 0 {
			t.Fatal("no migrations")
		}
		for i, v := range versions {
			if v.Name == "" || v.Version != fmt.Sprintf("%05d", i+1) {
				t.Fatalf("migration %d is %+v; versions are 00001, 00002, ... with a name", i, v)
			}
		}
	})
}

func emptyDB(t *testing.T, serverURL, name string) *gorm.DB {
	t.Helper()
	admin, err := database.Open(serverURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if err := admin.Gorm().Exec(fmt.Sprintf(`CREATE DATABASE %q`, name)).Error; err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(strings.Replace(serverURL, "/ronas?", "/"+name+"?", 1))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db.Gorm()
}

type objects struct {
	Kind string
	Name string
	Def  string
}

// schema lists every column, index, constraint, and column comment, so two
// snapshots are equal only when the schema is.
func schema(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var rows []objects
	err := db.Raw(`
SELECT 'column' AS kind, table_name || '.' || column_name AS name,
       udt_name || ' null=' || is_nullable || ' default=' || coalesce(column_default, '') AS def
FROM information_schema.columns WHERE table_schema = 'public'
UNION ALL
SELECT 'index', indexname, indexdef FROM pg_indexes WHERE schemaname = 'public'
UNION ALL
SELECT 'constraint', conrelid::regclass::text || '.' || conname, pg_get_constraintdef(oid)
FROM pg_constraint WHERE connamespace = 'public'::regnamespace
UNION ALL
SELECT 'comment', c.relname || '.' || a.attname, col_description(c.oid, a.attnum)
FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid
WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r' AND a.attnum > 0
  AND col_description(c.oid, a.attnum) IS NOT NULL`).Scan(&rows).Error
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Kind + " " + r.Name + " " + r.Def
	}
	sort.Strings(out)
	return out
}

func equal(a, b []string) bool {
	return strings.Join(a, "\n") == strings.Join(b, "\n")
}

func testCreatesAndIsIdempotent(t *testing.T, db *gorm.DB) {
	ctx := context.Background()
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	first := schema(t, db)
	if len(first) == 0 {
		t.Fatal("Up created nothing")
	}
	for _, want := range []string{
		`constraint "user".user_role_check`,
		"constraint bookings.bookings_therapist_id_fkey",
		"constraint audit_logs.audit_logs_subject_ck",
		"index bookings_payout_owed_idx",
		"comment time_off.start_date",
	} {
		found := false
		for _, line := range first {
			if strings.HasPrefix(line, want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("schema is missing %s", want)
		}
	}
	for i := 0; i < 2; i++ {
		if err := migrations.Up(ctx, db); err != nil {
			t.Fatal(err)
		}
		if got := schema(t, db); !equal(first, got) {
			t.Fatalf("Up run %d changed an up-to-date schema", i+2)
		}
	}
}

// A migration that is not recorded is applied again and repairs what it covers.
func testRepairsDrift(t *testing.T, db *gorm.DB) {
	ctx := context.Background()
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	want := schema(t, db)

	for _, stmt := range []string{
		`DROP INDEX bookings_starts_at_idx`,
		`DROP INDEX bookings_payout_owed_idx`,
		`ALTER TABLE bookings DROP CONSTRAINT bookings_status_check`,
		`ALTER TABLE bookings DROP CONSTRAINT bookings_client_id_fkey`,
		`ALTER TABLE audit_logs DROP CONSTRAINT audit_logs_subject_ck`,
		`COMMENT ON COLUMN time_off.start_date IS NULL`,
		`ALTER TABLE bookings DROP COLUMN payout_state`,
		`DROP TABLE payment_events`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if equal(want, schema(t, db)) {
		t.Fatal("the drift was not applied")
	}
	// A recorded migration is not run again, so forget the first one.
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	if equal(want, schema(t, db)) {
		t.Fatal("Up re-ran a migration that schema_migrations lists")
	}
	// 00015 owns the current bookings payment and payout CHECKs (dropping
	// payout_state took its CHECK too), so it is forgotten with the baseline.
	if err := db.Exec(`DELETE FROM schema_migrations WHERE version IN ?`, []string{migrations.Versions()[0].Version, "00015"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	if got := schema(t, db); !equal(want, got) {
		t.Fatal("Up did not restore the schema")
	}
}

// Existing rows survive Up, and new constraints are enforced.
func testKeepsData(t *testing.T, db *gorm.DB) {
	ctx := context.Background()
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO "user" (id, name, email, role, created_at, updated_at)
VALUES (gen_random_uuid(), 'A', ?, ?, now(), now())`
	if err := db.Exec(insert, "a@example.com", "client").Error; err != nil {
		t.Fatal(err)
	}
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	var n int64
	if err := db.Raw(`SELECT count(*) FROM "user"`).Scan(&n).Error; err != nil || n != 1 {
		t.Fatalf("rows after Up: %d %v", n, err)
	}
	if err := db.Exec(insert, "b@example.com", "owner").Error; err == nil {
		t.Fatal("role check accepted an unknown role")
	}
	if err := db.Exec(insert, "a@example.com", "client").Error; err == nil {
		t.Fatal("email is not unique")
	}
}

// The API container and the migrate command can start together.
func testConcurrent(t *testing.T, db *gorm.DB) {
	const callers = 4
	errs := make(chan error, callers)
	for i := 0; i < callers; i++ {
		go func() { errs <- migrations.Up(context.Background(), db) }()
	}
	for i := 0; i < callers; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}

func testRollsBack(t *testing.T, db *gorm.DB) {
	if err := migrations.Up(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	// A row that violates a CHECK makes the constraint step fail when Up must re-add it.
	if err := db.Exec(`DROP INDEX bookings_starts_at_idx`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`ALTER TABLE "user" DROP CONSTRAINT user_role_check`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO "user" (id, name, email, role, created_at, updated_at)
VALUES (gen_random_uuid(), 'X', 'x@example.com', 'owner', now(), now())`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`DELETE FROM schema_migrations`).Error; err != nil {
		t.Fatal(err)
	}
	before := schema(t, db)
	if err := migrations.Up(context.Background(), db); err == nil {
		t.Fatal("Up accepted data that breaks a constraint")
	}
	if got := schema(t, db); !equal(before, got) {
		t.Fatal("a failed Up left a partial schema")
	}
}

func testRecordsVersions(t *testing.T, db *gorm.DB) {
	ctx := context.Background()
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	applied, err := migrations.Applied(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	want := migrations.Versions()
	if len(applied) != len(want) {
		t.Fatalf("applied %v, want %v", applied, want)
	}
	for i := range want {
		if applied[i] != want[i] {
			t.Fatalf("applied[%d] = %+v, want %+v", i, applied[i], want[i])
		}
	}
	var withoutTime int64
	if err := db.Raw(`SELECT count(*) FROM schema_migrations WHERE applied_at IS NULL`).Scan(&withoutTime).Error; err != nil || withoutTime != 0 {
		t.Fatalf("applied_at missing on %d rows: %v", withoutTime, err)
	}
}

// A database that the previous build shaped has no schema_migrations table and
// the role CHECK without super_admin. Up records every version and widens it.
func testUpgradesLegacy(t *testing.T, db *gorm.DB) {
	ctx := context.Background()
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`DROP TABLE schema_migrations`,
		`DROP INDEX user_single_super_admin`,
		`ALTER TABLE "user" DROP CONSTRAINT user_role_check`,
		`ALTER TABLE "user" ADD CONSTRAINT user_role_check CHECK (role IN ('client', 'therapist', 'admin'))`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	insert := `INSERT INTO "user" (id, name, email, role, created_at, updated_at)
VALUES (gen_random_uuid(), 'S', ?, 'super_admin', now(), now())`
	if err := db.Exec(insert, "s1@example.com").Error; err == nil {
		t.Fatal("the legacy check accepted super_admin")
	}
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	applied, err := migrations.Applied(ctx, db)
	if err != nil || len(applied) != len(migrations.Versions()) {
		t.Fatalf("applied %v: %v", applied, err)
	}
	if err := db.Exec(insert, "s1@example.com").Error; err != nil {
		t.Fatalf("super_admin rejected after upgrade: %v", err)
	}
	if err := db.Exec(insert, "s2@example.com").Error; err == nil {
		t.Fatal("a second super_admin was accepted")
	}
}
