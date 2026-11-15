package migrations

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// check is one named CHECK constraint.
type check struct {
	table string
	name  string
	expr  string
}

// oneOf builds the closed-set check for a status-like text column. The name is
// <table>_<column>_check, which is what Postgres picks for an inline CHECK, so
// databases that goose built already have it. Status columns stay text with a
// CHECK; there are no native enum types.
func oneOf(table, column string, values ...string) check {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = literal(v)
	}
	return check{
		table: table,
		name:  table + "_" + column + "_check",
		expr:  fmt.Sprintf("%s IN (%s)", ident(column), strings.Join(quoted, ", ")),
	}
}

// userRoleCheck is the closed set of account roles. Migration 00002 added super_admin.
var userRoleCheck = oneOf("user", "role", "client", "therapist", "admin", "super_admin")

var passFail = []string{"pending", "passed", "failed"}

var checks = []check{
	userRoleCheck,
	oneOf("therapist_profiles", "vetting_status", "pending", "in_review", "approved", "rejected"),
	oneOf("therapist_profiles", "vetting_credentials", passFail...),
	oneOf("therapist_profiles", "vetting_cultural_review", passFail...),
	oneOf("therapist_profiles", "vetting_trial_sessions", passFail...),
	oneOf("client_profiles", "preferred_locale", "fa", "en"),
	oneOf("client_profiles", "budget_tier", "standard", "reduced", "sliding"),
	oneOf("busy_blocks", "reason", "own_client", "other_clinic", "other"),
	oneOf("subscriptions", "plan", "care_monthly"),
	oneOf("subscriptions", "status", "active", "past_due", "canceled", "incomplete"),
	oneOf("subscriptions", "provider", "stripe", "paypal"),
	oneOf("session_packages", "status", "pending", "active", "cancelled", "refunded"),
	oneOf("goals", "status", "active", "done"),
	oneOf("therapy_groups", "track", "anxiety", "depression", "relationships", "migration"),
	oneOf("group_memberships", "status", "pending", "active"),
	oneOf("group_memberships", "payment_provider", "stripe", "paypal", "manual", "none"),
	oneOf("group_sessions", "status", "scheduled", "cancelled"),
	oneOf("calendar_connections", "provider", "google", "outlook"),
	oneOf("messages", "sender_role", "client", "care_team"),
	oneOf("bookings", "format", "video", "audio", "chat"),
	oneOf("bookings", "status", "pending", "confirmed", "completed", "cancelled_by_client", "cancelled_by_therapist", "cancelled_by_admin"),
	oneOf("bookings", "payment_status", "unpaid", "paid", "covered", "refunded"),
	oneOf("bookings", "payment_provider", "stripe", "paypal", "manual", "none"),
	oneOf("bookings", "payout_state", "none", "owed", "paid"),
	oneOf("client_reports", "category", "technical", "billing", "session", "therapist", "privacy", "other"),
	oneOf("client_reports", "status", "open", "in_review", "resolved"),
	oneOf("gift_codes", "status", "active", "void"),
	oneOf("gift_redemptions", "status", "held", "consumed", "released"),
	oneOf("pricing_plans", "type", "plan", "package", "session"),

	// A Care plan bills through exactly one provider and keeps that provider's id.
	{
		table: "subscriptions",
		name:  "subscriptions_provider_id_ck",
		expr: `(provider = 'stripe' AND stripe_subscription_id IS NOT NULL)
    OR (provider = 'paypal' AND paypal_subscription_id IS NOT NULL)`,
	},
	// Only a settings change may have no client.
	{
		table: "audit_logs",
		name:  "audit_logs_subject_ck",
		expr:  `subject_client_id IS NOT NULL OR action LIKE 'settings.%'`,
	},
}

func addChecks(tx *gorm.DB) error {
	for _, c := range checks {
		if err := addConstraint(tx, c.table, c.name, "CHECK ("+c.expr+")"); err != nil {
			return err
		}
	}
	return nil
}
