package model_test

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/migrations"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/database"
	"github.com/ronas/api/internal/platform/password"
	"github.com/ronas/api/internal/platform/testdb"
	"github.com/ronas/api/internal/seed"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestParsedModelsHaveTypeTags(t *testing.T) {
	cache := &sync.Map{}
	seen := map[string]int{}
	for _, m := range model.All() {
		parsed, err := schema.Parse(m, cache, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Table == "" || parsed.Table == "session" {
			t.Fatalf("table %q", parsed.Table)
		}
		cols := 0
		for _, field := range parsed.Fields {
			if field.DBName == "" || field.IgnoreMigration {
				continue
			}
			cols++
			if field.TagSettings["TYPE"] == "" {
				t.Fatalf("%s.%s missing type tag", parsed.Table, field.DBName)
			}
		}
		if cols == 0 {
			t.Fatalf("%s has no columns", parsed.Table)
		}
		seen[parsed.Table] = cols
	}
	if len(seen) != 41 {
		t.Fatalf("parsed %d tables, want 41", len(seen))
	}
	for _, name := range []string{"user", "account", "two_factor", "verification", "refresh_tokens", "system_settings", "payment_events", "pricing_plans"} {
		if _, ok := seen[name]; !ok {
			t.Fatalf("missing model %s", name)
		}
	}
}

func TestSchemaMatchesModelsAndSeed(t *testing.T) {
	gdb := openMigrated(t)
	before := schemaSnapshot(t, gdb)

	loadModels(t, gdb)
	if got := schemaSnapshot(t, gdb); got != before {
		t.Fatal("loading GORM models altered the schema")
	}
	assertModelsMatchColumns(t, gdb)
	assertForeignKeys(t, gdb)
	assertIndexes(t, gdb)
	assertNoEnumsOrSession(t, gdb)
	assertLocalDateComments(t, gdb)
	assertRoleCheck(t, gdb)
	if got := schemaSnapshot(t, gdb); got != before {
		t.Fatal("constraint probe altered the schema")
	}

	const adminEmail = "seed-admin@example.com"
	const adminPassword = "seed-admin-pass"
	first, err := seed.Run(context.Background(), gdb, adminEmail, adminPassword)
	if err != nil {
		t.Fatal(err)
	}
	if first.UsersInserted != 5 || first.AvailabilityInserted != 40 || first.SettingsInserted != 4 {
		t.Fatalf("first seed inserted users=%d availability=%d settings=%d", first.UsersInserted, first.AvailabilityInserted, first.SettingsInserted)
	}
	assertSeed(t, gdb, adminEmail, adminPassword)
	hashes := credentialHashes(t, gdb)
	assertTimeOffRoundTrip(t, gdb)

	if got := schemaSnapshot(t, gdb); got != before {
		t.Fatal("seed altered the schema")
	}

	second, err := seed.Run(context.Background(), gdb, adminEmail, adminPassword)
	if err != nil {
		t.Fatal(err)
	}
	if second.UsersInserted != 0 || second.AvailabilityInserted != 0 || second.SettingsInserted != 0 {
		t.Fatalf("second seed inserted users=%d availability=%d settings=%d", second.UsersInserted, second.AvailabilityInserted, second.SettingsInserted)
	}
	assertSeed(t, gdb, adminEmail, adminPassword)
	if !reflect.DeepEqual(hashes, credentialHashes(t, gdb)) {
		t.Fatal("second seed rewrote password hashes")
	}
	loadModels(t, gdb)
	if got := schemaSnapshot(t, gdb); got != before {
		t.Fatal("loading GORM models after seed altered the schema")
	}
}

func openMigrated(t *testing.T) *gorm.DB {
	t.Helper()
	url := testdb.URL(t)
	db, err := database.Open(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Up(context.Background(), db.Gorm()); err != nil {
		t.Fatal(err)
	}
	gdb := db.Gorm()
	if gdb == nil {
		t.Fatal("missing gorm handle")
	}
	return gdb
}

func loadModels(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	for _, m := range model.All() {
		if err := gdb.Model(m).Limit(0).Find(m).Error; err != nil {
			t.Fatalf("load %T: %v", m, err)
		}
	}
}

func schemaSnapshot(t *testing.T, gdb *gorm.DB) string {
	t.Helper()
	type snapCol struct {
		TableName     string `gorm:"column:table_name"`
		ColumnName    string `gorm:"column:column_name"`
		UDTName       string `gorm:"column:udt_name"`
		IsNullable    string `gorm:"column:is_nullable"`
		ColumnDefault string `gorm:"column:column_default"`
	}
	var columns []snapCol
	if err := gdb.Raw(`
SELECT table_name, column_name, udt_name, is_nullable, coalesce(column_default, '') AS column_default
FROM information_schema.columns
WHERE table_schema = 'public'
ORDER BY table_name, column_name`).Scan(&columns).Error; err != nil {
		t.Fatal(err)
	}
	var indexes []string
	if err := gdb.Raw(`SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' ORDER BY indexname`).Scan(&indexes).Error; err != nil {
		t.Fatal(err)
	}
	var checks []string
	if err := gdb.Raw(`
SELECT pg_get_constraintdef(oid)
FROM pg_constraint
WHERE contype = 'c' AND connamespace = 'public'::regnamespace
ORDER BY 1`).Scan(&checks).Error; err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(struct {
		Columns []snapCol
		Indexes []string
		Checks  []string
	}{columns, indexes, checks})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func assertModelsMatchColumns(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	type dbCol struct {
		Name     string `gorm:"column:name"`
		UDT      string `gorm:"column:udt"`
		Nullable string `gorm:"column:nullable"`
	}
	var tables []string
	if err := gdb.Raw(`
SELECT table_name FROM information_schema.tables
WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
ORDER BY table_name`).Scan(&tables).Error; err != nil {
		t.Fatal(err)
	}
	dbTables := map[string]struct{}{}
	for _, name := range tables {
		dbTables[name] = struct{}{}
	}
	// schema_migrations is the migration ledger, not a model.
	delete(dbTables, "schema_migrations")

	cache := &sync.Map{}
	udtFor := map[string]string{
		"uuid":        "uuid",
		"boolean":     "bool",
		"timestamptz": "timestamptz",
		"jsonb":       "jsonb",
		"integer":     "int4",
		"bigint":      "int8",
		"text":        "text",
		"date":        "date",
	}
	for _, m := range model.All() {
		parsed, err := schema.Parse(m, cache, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		var cols []dbCol
		if err := gdb.Raw(`
SELECT column_name AS name, udt_name AS udt, is_nullable AS nullable
FROM information_schema.columns
WHERE table_schema = 'public' AND table_name = ?
ORDER BY ordinal_position`, parsed.Table).Scan(&cols).Error; err != nil {
			t.Fatal(err)
		}
		if len(cols) == 0 {
			t.Fatalf("table %s is missing from the migration", parsed.Table)
		}
		dbCols := map[string]dbCol{}
		for _, col := range cols {
			dbCols[col.Name] = col
		}
		seen := map[string]struct{}{}
		for _, field := range parsed.Fields {
			if field.DBName == "" || field.IgnoreMigration {
				continue
			}
			seen[field.DBName] = struct{}{}
			col, ok := dbCols[field.DBName]
			if !ok {
				t.Fatalf("%s.%s is on the model and not in the migration", parsed.Table, field.DBName)
			}
			wantUDT, ok := udtFor[field.TagSettings["TYPE"]]
			if !ok {
				t.Fatalf("%s.%s type %q has no udt mapping", parsed.Table, field.DBName, field.TagSettings["TYPE"])
			}
			if col.UDT != wantUDT {
				t.Fatalf("%s.%s udt %s, model type %s", parsed.Table, field.DBName, col.UDT, wantUDT)
			}
			notNull := field.PrimaryKey || strings.Contains(field.Tag.Get("gorm"), "not null")
			if notNull && col.Nullable != "NO" {
				t.Fatalf("%s.%s is nullable in the migration", parsed.Table, field.DBName)
			}
			if !notNull && col.Nullable != "YES" {
				t.Fatalf("%s.%s is NOT NULL in the migration", parsed.Table, field.DBName)
			}
		}
		for name := range dbCols {
			if _, ok := seen[name]; !ok {
				t.Fatalf("%s.%s is in the migration and not on the model", parsed.Table, name)
			}
		}
		delete(dbTables, parsed.Table)
	}
	if len(dbTables) != 0 {
		names := make([]string, 0, len(dbTables))
		for name := range dbTables {
			names = append(names, name)
		}
		sort.Strings(names)
		t.Fatalf("tables without models: %s", strings.Join(names, ", "))
	}
}

func assertForeignKeys(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	want := map[string]string{
		"account.user_id":                       "CASCADE",
		"two_factor.user_id":                    "CASCADE",
		"refresh_tokens.user_id":                "CASCADE",
		"therapist_profiles.user_id":            "CASCADE",
		"client_profiles.user_id":               "CASCADE",
		"client_profiles.selected_therapist_id": "RESTRICT",
		"availability.therapist_id":             "CASCADE",
		"time_off.therapist_id":                 "CASCADE",
		"busy_blocks.therapist_id":              "CASCADE",
		"subscriptions.client_id":               "CASCADE",
		"session_packages.client_id":            "CASCADE",
		"session_packages.therapist_id":         "RESTRICT",
		"mood_entries.client_id":                "CASCADE",
		"goals.client_id":                       "CASCADE",
		"audit_logs.actor_user_id":              "RESTRICT",
		"audit_logs.subject_client_id":          "RESTRICT",
		"therapy_groups.facilitator_id":         "CASCADE",
		"group_memberships.group_id":            "CASCADE",
		"group_memberships.client_id":           "CASCADE",
		"group_sessions.group_id":               "CASCADE",
		"calendar_connections.user_id":          "CASCADE",
		"message_threads.client_id":             "CASCADE",
		"messages.thread_id":                    "CASCADE",
		"messages.sender_user_id":               "RESTRICT",
		"bookings.client_id":                    "RESTRICT",
		"bookings.therapist_id":                 "RESTRICT",
		"bookings.subscription_id":              "RESTRICT",
		"bookings.package_id":                   "RESTRICT",
		"synced_calendar_events.booking_id":     "CASCADE",
		"synced_calendar_events.connection_id":  "CASCADE",
		"client_reports.client_id":              "CASCADE",
		"client_reports.booking_id":             "SET NULL",
		"gift_codes.issued_by_user_id":          "RESTRICT",
		"gift_redemptions.gift_code_id":         "RESTRICT",
		"gift_redemptions.client_id":            "CASCADE",
		"gift_redemptions.booking_id":           "CASCADE",
		// 00004 admin empowerment
		"vouchers.contract_id":                     "RESTRICT",
		"voucher_redemptions.voucher_id":           "RESTRICT",
		"voucher_redemptions.client_id":            "RESTRICT",
		"voucher_redemptions.booking_id":           "SET NULL",
		"voucher_redemptions.subscription_id":      "SET NULL",
		"voucher_redemptions.package_id":           "SET NULL",
		"admin_role_permissions.role_id":           "CASCADE",
		"admin_role_permissions.permission_key":    "CASCADE",
		"admin_user_roles.user_id":                 "CASCADE",
		"admin_user_roles.role_id":                 "RESTRICT",
		"therapist_status_logs.therapist_id":       "CASCADE",
		"therapist_status_logs.created_by_user_id": "RESTRICT",
		// 00009 safety follow-ups
		"admin_actions.actor_user_id":               "RESTRICT",
		"consent_events.user_id":                    "CASCADE",
		"therapist_documents.therapist_id":          "CASCADE",
		"therapist_documents.uploaded_by_user_id":   "SET NULL",
		"therapist_profiles.vetting_credentials_by": "SET NULL",
		"safety_follow_ups.client_id":               "CASCADE",
		"safety_follow_ups.owner_user_id":           "SET NULL",
		"safety_follow_ups.closed_by_user_id":       "SET NULL",
	}
	type fk struct {
		Table  string
		Column string
		Rule   string
	}
	var rows []fk
	if err := gdb.Raw(`
SELECT tc.table_name AS table, kcu.column_name AS column, rc.delete_rule AS rule
FROM information_schema.table_constraints tc
JOIN information_schema.key_column_usage kcu
  ON tc.constraint_name = kcu.constraint_name
 AND tc.table_schema = kcu.table_schema
 AND tc.constraint_catalog = kcu.constraint_catalog
JOIN information_schema.referential_constraints rc
  ON tc.constraint_name = rc.constraint_name
 AND tc.table_schema = rc.constraint_schema
 AND tc.constraint_catalog = rc.constraint_catalog
WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_schema = 'public'
ORDER BY 1, 2`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, row := range rows {
		key := row.Table + "." + row.Column
		if prev, ok := got[key]; ok && prev != row.Rule {
			t.Fatalf("fk %s has rules %s and %s", key, prev, row.Rule)
		}
		got[key] = row.Rule
	}
	if len(got) != len(want) {
		t.Fatalf("foreign keys got %d want %d: %#v", len(got), len(want), got)
	}
	for key, rule := range want {
		if got[key] != rule {
			t.Fatalf("%s ON DELETE %s, want %s", key, got[key], rule)
		}
	}
}

func assertIndexes(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	type indexRow struct {
		TableName string `gorm:"column:table_name"`
		IsUnique  bool   `gorm:"column:is_unique"`
		IndexDef  string `gorm:"column:index_def"`
	}
	var rows []indexRow
	if err := gdb.Raw(`
SELECT tab.relname AS table_name, ix.indisunique AS is_unique, pg_get_indexdef(ix.indexrelid) AS index_def
FROM pg_index ix
JOIN pg_class tab ON tab.oid = ix.indrelid
JOIN pg_namespace ns ON ns.oid = tab.relnamespace
WHERE ns.nspname = 'public' AND NOT ix.indisprimary`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	require := func(table string, unique bool, cols string) {
		t.Helper()
		needle := "(" + cols + ")"
		for _, row := range rows {
			def := strings.ReplaceAll(row.IndexDef, `"`, "")
			if row.TableName == table && row.IsUnique == unique && strings.Contains(def, needle) {
				return
			}
		}
		t.Fatalf("missing index on %s unique=%v %s", table, unique, cols)
	}
	for _, cols := range []struct{ table, cols string }{
		{"user", "email"},
		{"user", "calendar_token"},
		{"therapist_profiles", "user_id"},
		{"client_profiles", "user_id"},
		{"subscriptions", "stripe_subscription_id"},
		{"group_memberships", "group_id, client_id"},
		{"calendar_connections", "user_id, provider"},
		{"message_threads", "client_id"},
		{"gift_codes", "code"},
		{"gift_redemptions", "booking_id"},
		{"refresh_tokens", "jti_hash"},
		{"payment_events", "provider, external_id"},
	} {
		require(cols.table, true, cols.cols)
	}
	for _, cols := range []struct{ table, cols string }{
		{"availability", "therapist_id"},
		{"time_off", "therapist_id"},
		{"busy_blocks", "therapist_id, date"},
		{"subscriptions", "client_id"},
		{"session_packages", "client_id, status"},
		{"session_packages", "stripe_checkout_session_id"},
		{"mood_entries", "client_id, created_at"},
		{"goals", "client_id"},
		{"audit_logs", "subject_client_id, created_at"},
		{"therapy_groups", "facilitator_id"},
		{"group_memberships", "client_id"},
		{"group_sessions", "group_id, starts_at"},
		{"messages", "thread_id, created_at"},
		{"bookings", "client_id"},
		{"bookings", "therapist_id"},
		{"bookings", "starts_at"},
		{"synced_calendar_events", "booking_id"},
		{"client_reports", "client_id, created_at"},
		{"gift_redemptions", "gift_code_id"},
	} {
		require(cols.table, false, cols.cols)
	}
}

func assertNoEnumsOrSession(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	var enums []string
	if err := gdb.Raw(`
SELECT t.typname
FROM pg_type t
JOIN pg_namespace n ON n.oid = t.typnamespace
WHERE n.nspname = 'public' AND t.typtype = 'e'`).Scan(&enums).Error; err != nil {
		t.Fatal(err)
	}
	if len(enums) != 0 {
		t.Fatalf("native enums: %v", enums)
	}
	var session int
	if err := gdb.Raw(`
SELECT count(*) FROM information_schema.tables
WHERE table_schema = 'public' AND table_name = 'session'`).Scan(&session).Error; err != nil {
		t.Fatal(err)
	}
	if session != 0 {
		t.Fatal("session table must not exist")
	}
	var checks string
	if err := gdb.Raw(`
SELECT coalesce(string_agg(pg_get_constraintdef(oid), ' '), '')
FROM pg_constraint
WHERE contype = 'c' AND connamespace = 'public'::regnamespace`).Scan(&checks).Error; err != nil {
		t.Fatal(err)
	}
	for _, snippet := range []string{
		"'client'", "'therapist'", "'admin'",
		"'fa'", "'en'",
		"'standard'", "'reduced'", "'sliding'",
		"'in_review'", "'approved'", "'rejected'",
		"'passed'", "'failed'",
		"'own_client'", "'other_clinic'",
		"'care_monthly'",
		"'past_due'", "'canceled'", "'incomplete'",
		"'refunded'",
		"'done'",
		"'anxiety'", "'depression'", "'relationships'", "'migration'",
		"'google'", "'outlook'",
		"'scheduled'",
		"'video'", "'audio'", "'chat'",
		"'cancelled_by_client'", "'cancelled_by_therapist'", "'cancelled_by_admin'",
		"'unpaid'", "'paid'", "'covered'",
		"'stripe'", "'paypal'", "'manual'", "'none'",
		"'technical'", "'billing'", "'privacy'",
		"'resolved'",
		"'void'",
		"'held'", "'consumed'", "'released'",
		"'care_team'",
	} {
		if !strings.Contains(checks, snippet) {
			t.Fatalf("check constraints missing %s", snippet)
		}
	}
	var paymentDefault string
	if err := gdb.Raw(`
SELECT coalesce(column_default, '') FROM information_schema.columns
WHERE table_schema = 'public' AND table_name = 'bookings' AND column_name = 'payment_provider'`).Scan(&paymentDefault).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(paymentDefault, "none") {
		t.Fatalf("payment_provider default %q", paymentDefault)
	}
}

func assertLocalDateComments(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	type col struct {
		Table   string
		Name    string
		Comment *string
	}
	var rows []col
	if err := gdb.Raw(`
SELECT c.relname AS table, a.attname AS name, col_description(c.oid, a.attnum) AS comment
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
JOIN pg_attribute a ON a.attrelid = c.oid
WHERE n.nspname = 'public'
  AND c.relname IN ('time_off', 'busy_blocks')
  AND a.attname IN ('start_date', 'end_date', 'date')
  AND a.attnum > 0 AND NOT a.attisdropped`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("local date columns: %+v", rows)
	}
	for _, row := range rows {
		if row.Comment == nil || !strings.Contains(*row.Comment, "Therapist-local calendar date") {
			t.Fatalf("%s.%s comment = %v", row.Table, row.Name, row.Comment)
		}
	}
}

func assertRoleCheck(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	err := tx.Exec(`
INSERT INTO "user" (id, name, email, email_verified, role, two_factor_enabled, created_at, updated_at)
VALUES (?, 'Bad', 'bad-role@example.com', false, 'owner', false, ?, ?)`,
		uuid.New(), now, now).Error
	if err == nil {
		t.Fatal("role check accepted an unknown role")
	}
}

type seededTherapist struct {
	email, name, nameFa, headline, timezone, country, region string
	price                                                    int32
	specialties, dialects                                    []string
	bioWord                                                  string
}

func assertSeed(t *testing.T, gdb *gorm.DB, adminEmail, adminPassword string) {
	t.Helper()
	var users, therapists, admins, availability, settings int64
	count(t, gdb, &model.User{}, &users)
	if err := gdb.Model(&model.User{}).Where("role = ?", "therapist").Count(&therapists).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Model(&model.User{}).Where("role = ?", "admin").Count(&admins).Error; err != nil {
		t.Fatal(err)
	}
	count(t, gdb, &model.Availability{}, &availability)
	count(t, gdb, &model.SystemSetting{}, &settings)
	if users != 5 || therapists != 4 || admins != 1 || availability != 40 || settings != 4 {
		t.Fatalf("counts users=%d therapists=%d admins=%d availability=%d settings=%d", users, therapists, admins, availability, settings)
	}

	want := []seededTherapist{
		{"leila.farahani@example.com", "Dr. Leila Farahani", "دکتر لیلا فراهانی", "Anxiety & migration-adjustment specialist", "Europe/Berlin", "DE", "Berlin", 5000, []string{"anxiety", "migration", "stress"}, []string{"farsi", "english"}, "CBT-informed"},
		{"arman.rezaei@example.com", "Dr. Arman Rezaei", "دکتر آرمان رضایی", "Relationships, family, and couples work", "Europe/London", "GB", "London", 5000, []string{"relationships", "family", "identity"}, []string{"farsi", "dari", "english"}, "intergenerational"},
		{"shirin.kaviani@example.com", "Shirin Kaviani", "شیرین کاویانی", "Depression, grief, and finding light again", "America/Los_Angeles", "US", "CA", 5000, []string{"depression", "grief", "identity"}, []string{"farsi"}, "depth-oriented"},
		{"nadia.hosseini@example.com", "Dr. Nadia Hosseini", "دکتر نادیا حسینی", "Stress, burnout, and high-achiever exhaustion", "Asia/Dubai", "AE", "Dubai", 5000, []string{"stress", "anxiety", "depression"}, []string{"dari", "farsi", "english"}, "perfectionism"},
	}
	for _, th := range want {
		assertTherapist(t, gdb, th)
	}

	var admin model.User
	if err := gdb.Where("role = ?", "admin").Take(&admin).Error; err != nil {
		t.Fatal(err)
	}
	if admin.Email != adminEmail || admin.TwoFactorEnabled || !admin.EmailVerified || admin.Name != "RONAS Admin" {
		t.Fatalf("admin role=%s verified=%v two_factor=%v", admin.Role, admin.EmailVerified, admin.TwoFactorEnabled)
	}
	var adminProfiles int64
	if err := gdb.Raw(`
SELECT count(*) FROM therapist_profiles p
JOIN "user" u ON u.id = p.user_id
WHERE u.role = 'admin'`).Scan(&adminProfiles).Error; err != nil {
		t.Fatal(err)
	}
	if adminProfiles != 0 {
		t.Fatal("admin has a therapist profile")
	}
	assertCredential(t, gdb, adminEmail, adminPassword)

	var rows []model.SystemSetting
	if err := gdb.Order("key").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("settings %d", len(rows))
	}
	got := map[string]string{}
	for _, row := range rows {
		if row.ValueEncrypted != nil {
			t.Fatalf("setting %s stored a secret column", row.Key)
		}
		raw := string(row.ValueJSON)
		if strings.Contains(raw, "{") || strings.Contains(strings.ToLower(raw), "secret") || strings.Contains(raw, "sk_") {
			t.Fatalf("setting %s value is not a non-secret scalar", row.Key)
		}
		got[row.Key] = raw
	}
	var stripeOn, paypalOn, manualOn bool
	var gatewayDefault string
	if err := json.Unmarshal([]byte(got["gateways.stripe.enabled"]), &stripeOn); err != nil || !stripeOn {
		t.Fatalf("stripe enabled: %v %s", err, got["gateways.stripe.enabled"])
	}
	if err := json.Unmarshal([]byte(got["gateways.paypal.enabled"]), &paypalOn); err != nil || paypalOn {
		t.Fatalf("paypal enabled: %v %s", err, got["gateways.paypal.enabled"])
	}
	if err := json.Unmarshal([]byte(got["gateways.manual.enabled"]), &manualOn); err != nil || !manualOn {
		t.Fatalf("manual enabled: %v %s", err, got["gateways.manual.enabled"])
	}
	if err := json.Unmarshal([]byte(got["gateways.default"]), &gatewayDefault); err != nil || gatewayDefault != "stripe" {
		t.Fatalf("default gateway: %v %s", err, got["gateways.default"])
	}
}

func assertTherapist(t *testing.T, gdb *gorm.DB, want seededTherapist) {
	t.Helper()
	type row struct {
		Name                    string
		Role                    string
		EmailVerified           bool
		TwoFactor               bool
		NameFa                  string
		Headline                string
		Bio                     string
		Timezone                string
		Country                 string
		Region                  string
		LicenseNumber           string
		Price                   int32
		Currency                string
		VettingStatus           string
		VettingCredentials      string
		VettingCulturalReview   string
		VettingTrialSessions    string
		CancellationWindowHours int32
		PayoutsEnabled          bool
		Specialties             []byte
		Dialects                []byte
		TherapistID             uuid.UUID
	}
	var got row
	err := gdb.Raw(`
SELECT u.name, u.role, u.email_verified, u.two_factor_enabled AS two_factor,
       p.name_fa, p.headline, p.bio, p.timezone, p.license_country AS country, p.license_region AS region,
       p.license_number, p.session_price_cents AS price, p.currency, p.vetting_status,
       p.vetting_credentials, p.vetting_cultural_review, p.vetting_trial_sessions,
       p.cancellation_window_hours, p.payouts_enabled, p.specialties, p.dialects, p.id AS therapist_id
FROM therapist_profiles p
JOIN "user" u ON u.id = p.user_id
WHERE u.email = ?`, want.email).Scan(&got).Error
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != want.name || got.Role != "therapist" || !got.EmailVerified || got.TwoFactor {
		t.Fatalf("%s user fields name=%q role=%s verified=%v two_factor=%v", want.email, got.Name, got.Role, got.EmailVerified, got.TwoFactor)
	}
	if got.NameFa != want.nameFa || got.Headline != want.headline || got.Timezone != want.timezone {
		t.Fatalf("%s profile text mismatch", want.email)
	}
	if !strings.Contains(got.Bio, want.bioWord) {
		t.Fatalf("%s bio was not stored", want.email)
	}
	if got.Country != want.country || got.Region != want.region || got.Price != want.price || got.Currency != "USD" {
		t.Fatalf("%s license or price mismatch", want.email)
	}
	if !strings.HasPrefix(got.LicenseNumber, "SEED-") || len(got.LicenseNumber) != len("SEED-")+8 {
		t.Fatalf("%s license number was not seeded", want.email)
	}
	if got.VettingStatus != "approved" || got.VettingCredentials != "passed" || got.VettingCulturalReview != "passed" || got.VettingTrialSessions != "passed" {
		t.Fatalf("%s vetting mismatch", want.email)
	}
	if got.CancellationWindowHours != 24 || got.PayoutsEnabled {
		t.Fatalf("%s cancellation or payout flag mismatch", want.email)
	}
	var specialties, dialects []string
	if err := json.Unmarshal(got.Specialties, &specialties); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got.Dialects, &dialects); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(specialties, want.specialties) || !reflect.DeepEqual(dialects, want.dialects) {
		t.Fatalf("%s specialties or dialects mismatch", want.email)
	}
	assertCredential(t, gdb, want.email, seed.DevTherapistPassword)
	assertAvailability(t, gdb, got.TherapistID)
}

func assertAvailability(t *testing.T, gdb *gorm.DB, therapistID uuid.UUID) {
	t.Helper()
	var rows []model.Availability
	if err := gdb.Where("therapist_id = ?", therapistID).Order("weekday, start_minute").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 10 {
		t.Fatalf("availability rows %d", len(rows))
	}
	i := 0
	for weekday := int32(1); weekday <= 5; weekday++ {
		if rows[i].Weekday != weekday || rows[i].StartMinute != 540 || rows[i].EndMinute != 780 {
			t.Fatalf("morning window %+v", rows[i])
		}
		i++
		if rows[i].Weekday != weekday || rows[i].StartMinute != 900 || rows[i].EndMinute != 1080 {
			t.Fatalf("afternoon window %+v", rows[i])
		}
		i++
	}
}

func assertCredential(t *testing.T, gdb *gorm.DB, email, plain string) {
	t.Helper()
	var hash string
	err := gdb.Raw(`
SELECT a.password
FROM account a
JOIN "user" u ON u.id = a.user_id
WHERE u.email = ? AND a.provider_id = 'credential'`, email).Scan(&hash).Error
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatal("credential hash is not argon2id")
	}
	ok, err := password.Verify(hash, plain)
	if err != nil || !ok {
		t.Fatal("credential hash did not verify")
	}
}

func credentialHashes(t *testing.T, gdb *gorm.DB) map[string]string {
	t.Helper()
	type row struct {
		Email    string
		Password string
	}
	var rows []row
	if err := gdb.Raw(`
SELECT u.email, a.password
FROM account a
JOIN "user" u ON u.id = a.user_id
WHERE a.provider_id = 'credential'
ORDER BY u.email`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, row := range rows {
		out[row.Email] = row.Password
	}
	if len(out) != 5 {
		t.Fatalf("credential rows %d", len(out))
	}
	return out
}

func assertTimeOffRoundTrip(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	var therapistIDText string
	if err := gdb.Raw(`SELECT id::text FROM therapist_profiles LIMIT 1`).Scan(&therapistIDText).Error; err != nil {
		t.Fatal(err)
	}
	therapistID, err := uuid.Parse(therapistIDText)
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
	row := model.TimeOff{
		ID:          uuid.New(),
		TherapistID: therapistID,
		StartDate:   day,
		EndDate:     day,
		CreatedAt:   time.Now().UTC(),
	}
	if err := gdb.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = gdb.Delete(&model.TimeOff{}, "id = ?", row.ID).Error
	})
	var stored string
	if err := gdb.Raw(`SELECT start_date::text FROM time_off WHERE id = ?`, row.ID).Scan(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if stored != "2026-10-26" {
		t.Fatalf("time_off start_date stored as %q", stored)
	}
	var got model.TimeOff
	if err := gdb.Where("id = ?", row.ID).Take(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got.StartDate.UTC().Format("2006-01-02") != "2026-10-26" {
		t.Fatalf("time_off scanned as %s", got.StartDate)
	}
}

func count(t *testing.T, gdb *gorm.DB, m any, dest *int64) {
	t.Helper()
	if err := gdb.Model(m).Count(dest).Error; err != nil {
		t.Fatal(err)
	}
}
