// Package migrations is the only place that changes the database schema.
//
// Each migration has a version and a name. Applied versions are recorded in the
// schema_migrations table, and Up runs only the ones that are missing, in
// order. A migration is written once and never edited after it has shipped.
//
// The GORM structs in internal/model describe tables, columns, defaults, and
// indexes. A migration hands them to GORM's AutoMigrate (see syncSchema), then
// applies what a struct tag cannot say: foreign keys, CHECK constraints, and
// column comments. Those helpers are idempotent, so a migration is safe to run
// on an empty database and on a database that an earlier build already shaped.
//
// AutoMigrate adds missing tables, columns, indexes, and constraints and alters
// a column whose type, nullability, or default changed. It never drops anything
// and it never changes an existing constraint. A removal, a rename, or a changed
// CHECK is therefore a new migration written as guarded SQL.
//
// To change the schema: edit the model, then append a migration below that calls
// syncSchema (or a narrower helper) and any SQL the change needs.
//
// Nothing outside this package and its tests may call AutoMigrate.
package migrations

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// TableName is the table that records applied migrations.
const TableName = "schema_migrations"

// lockKey is the Postgres advisory lock that serializes migrations. The API
// container and the migrate command can start at the same time.
const lockKey int64 = 0x524F4E4153 // "RONAS"

// ErrNoDatabase is returned when Up gets a nil handle.
var ErrNoDatabase = errors.New("migrations: no database handle")

// migration is one versioned unit of schema work.
type migration struct {
	version string
	name    string
	up      func(tx *gorm.DB) error
}

// all is the ordered list. Versions are zero-padded and strictly increasing.
// Append new migrations at the end.
var all = []migration{
	{"00001", "initial schema", syncSchema},
	{"00002", "super_admin role", addSuperAdminRole},
	{"00003", "pricing plans", addPricingPlans},
	{"00004", "admin empowerment", addAdminEmpowerment},
	{"00005", "admin cancelled booking status", addAdminCancelledBookingStatus},
	{"00006", "fix cancellation constraints", fixCancellationConstraints},
	{"00007", "enforce clean cancellation constraints", enforceCleanCancellationConstraints},
	{"00008", "care permissions", addCarePermissions},
	{"00009", "safety follow-ups", addSafetyFollowUps},
	{"00010", "consent events", addConsentEvents},
	{"00011", "vetting documents and admin audit", addVettingDocumentsAndAudit},
	{"00012", "calendar token hash", hashCalendarTokens},
	{"00013", "two-factor last step", addTOTPLastStep},
	{"00014", "therapist approaches", addTherapistApproaches},
	{"00015", "payment reversals", addPaymentReversals},
	{"00016", "admin override", addAdminOverride},
}

// Version identifies one migration.
type Version struct {
	Version string
	Name    string
}

// Versions lists every migration in the order Up applies them.
func Versions() []Version {
	out := make([]Version, len(all))
	for i, m := range all {
		out[i] = Version{Version: m.version, Name: m.name}
	}
	return out
}

// Up applies every migration that schema_migrations does not list yet. It runs
// in a single transaction under an advisory lock, so a failed migration leaves
// nothing behind and a second caller waits for the first to finish.
func Up(ctx context.Context, db *gorm.DB) error {
	if db == nil {
		return ErrNoDatabase
	}
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", lockKey).Error; err != nil {
			return fmt.Errorf("lock: %w", err)
		}
		if err := ensureTable(tx); err != nil {
			return fmt.Errorf("%s: %w", TableName, err)
		}
		applied, err := appliedVersions(tx)
		if err != nil {
			return fmt.Errorf("%s: %w", TableName, err)
		}
		for _, m := range all {
			if applied[m.version] {
				continue
			}
			if err := m.up(tx); err != nil {
				return fmt.Errorf("%s %s: %w", m.version, m.name, err)
			}
			if err := record(tx, m); err != nil {
				return fmt.Errorf("%s %s: %w", m.version, m.name, err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	return nil
}

// Applied returns the versions recorded in schema_migrations, oldest first.
func Applied(ctx context.Context, db *gorm.DB) ([]Version, error) {
	if db == nil {
		return nil, ErrNoDatabase
	}
	var rows []Version
	err := db.WithContext(ctx).Raw(
		`SELECT version AS version, name AS name FROM ` + TableName + ` ORDER BY version`,
	).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("migrations: %w", err)
	}
	return rows, nil
}

func ensureTable(tx *gorm.DB) error {
	return tx.Exec(`
CREATE TABLE IF NOT EXISTS ` + TableName + ` (
    version text PRIMARY KEY,
    name text NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now()
)`).Error
}

func appliedVersions(tx *gorm.DB) (map[string]bool, error) {
	var versions []string
	if err := tx.Raw(`SELECT version FROM ` + TableName).Scan(&versions).Error; err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(versions))
	for _, v := range versions {
		out[v] = true
	}
	return out, nil
}

func record(tx *gorm.DB, m migration) error {
	return tx.Exec(`INSERT INTO `+TableName+` (version, name) VALUES (?, ?)`, m.version, m.name).Error
}
