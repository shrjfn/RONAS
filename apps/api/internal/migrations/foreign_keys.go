package migrations

import (
	"fmt"

	"gorm.io/gorm"
)

// foreignKey is one column that references another table's id.
// The constraint is named <table>_<column>_fkey, which is also the name
// Postgres picks for an inline REFERENCES, so databases that goose built
// already have it.
type foreignKey struct {
	table    string
	column   string
	refTable string
	onDelete string
}

const (
	cascade  = "CASCADE"
	restrict = "RESTRICT"
	setNull  = "SET NULL"
)

var foreignKeys = []foreignKey{
	{"account", "user_id", "user", cascade},
	{"two_factor", "user_id", "user", cascade},
	{"refresh_tokens", "user_id", "user", cascade},
	{"therapist_profiles", "user_id", "user", cascade},
	{"client_profiles", "user_id", "user", cascade},
	{"client_profiles", "selected_therapist_id", "therapist_profiles", restrict},
	{"availability", "therapist_id", "therapist_profiles", cascade},
	{"time_off", "therapist_id", "therapist_profiles", cascade},
	{"busy_blocks", "therapist_id", "therapist_profiles", cascade},
	{"subscriptions", "client_id", "client_profiles", cascade},
	{"session_packages", "client_id", "client_profiles", cascade},
	{"session_packages", "therapist_id", "therapist_profiles", restrict},
	{"mood_entries", "client_id", "client_profiles", cascade},
	{"goals", "client_id", "client_profiles", cascade},
	{"audit_logs", "actor_user_id", "user", restrict},
	{"audit_logs", "subject_client_id", "client_profiles", restrict},
	{"therapy_groups", "facilitator_id", "therapist_profiles", cascade},
	{"group_memberships", "group_id", "therapy_groups", cascade},
	{"group_memberships", "client_id", "client_profiles", cascade},
	{"group_sessions", "group_id", "therapy_groups", cascade},
	{"calendar_connections", "user_id", "user", cascade},
	{"message_threads", "client_id", "client_profiles", cascade},
	{"messages", "thread_id", "message_threads", cascade},
	{"messages", "sender_user_id", "user", restrict},
	{"bookings", "client_id", "client_profiles", restrict},
	{"bookings", "therapist_id", "therapist_profiles", restrict},
	{"bookings", "subscription_id", "subscriptions", restrict},
	{"bookings", "package_id", "session_packages", restrict},
	{"synced_calendar_events", "booking_id", "bookings", cascade},
	{"synced_calendar_events", "connection_id", "calendar_connections", cascade},
	{"client_reports", "client_id", "client_profiles", cascade},
	{"client_reports", "booking_id", "bookings", setNull},
	{"gift_codes", "issued_by_user_id", "user", restrict},
	{"gift_redemptions", "gift_code_id", "gift_codes", restrict},
	{"gift_redemptions", "client_id", "client_profiles", cascade},
	{"gift_redemptions", "booking_id", "bookings", cascade},
}

func addForeignKey(tx *gorm.DB, fk foreignKey) error {
	name := fk.table + "_" + fk.column + "_fkey"
	refCol := "id"
	if fk.table == "admin_role_permissions" && fk.column == "permission_key" {
		refCol = "key"
	}
	def := fmt.Sprintf("FOREIGN KEY (%s) REFERENCES %s (%s) ON DELETE %s",
		ident(fk.column), ident(fk.refTable), ident(refCol), fk.onDelete)
	return addConstraint(tx, fk.table, name, def)
}

func addForeignKeys(tx *gorm.DB) error {
	for _, fk := range foreignKeys {
		if err := addForeignKey(tx, fk); err != nil {
			return err
		}
	}
	return nil
}
