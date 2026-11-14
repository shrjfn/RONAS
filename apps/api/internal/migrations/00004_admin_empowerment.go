package migrations

import (
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// addAdminEmpowerment sets up the schema for:
// 1. Voucher Contracts and Vouchers (Stripe subscription compatible)
// 2. ACL / RBAC (Permissions, Roles, Role Permissions, User Roles)
// 3. Therapist Status & Follow-up Timeline Logs
func addAdminEmpowerment(tx *gorm.DB) error {
	models := []any{
		&model.VoucherContract{},
		&model.Voucher{},
		&model.VoucherRedemption{},
		&model.AdminPermission{},
		&model.AdminRole{},
		&model.AdminRolePermission{},
		&model.AdminUserRole{},
		&model.TherapistStatusLog{},
	}
	if err := tx.AutoMigrate(models...); err != nil {
		return wrap("admin empowerment tables", err)
	}

	// Foreign Keys
	fks := []foreignKey{
		{"vouchers", "contract_id", "voucher_contracts", restrict},
		{"voucher_redemptions", "voucher_id", "vouchers", restrict},
		{"voucher_redemptions", "client_id", "client_profiles", restrict},
		{"voucher_redemptions", "booking_id", "bookings", setNull},
		{"voucher_redemptions", "subscription_id", "subscriptions", setNull},
		{"voucher_redemptions", "package_id", "session_packages", setNull},
		{"admin_role_permissions", "role_id", "admin_roles", cascade},
		{"admin_role_permissions", "permission_key", "admin_permissions", cascade},
		{"admin_user_roles", "user_id", "user", cascade},
		{"admin_user_roles", "role_id", "admin_roles", restrict},
		{"therapist_status_logs", "therapist_id", "therapist_profiles", cascade},
		{"therapist_status_logs", "created_by_user_id", "user", restrict},
	}
	for _, fk := range fks {
		if err := addForeignKey(tx, fk); err != nil {
			return wrap("admin empowerment fk "+fk.table+"."+fk.column, err)
		}
	}

	// Check constraints
	checks := []struct {
		table string
		name  string
		expr  string
	}{
		{"voucher_contracts", "voucher_contracts_type_check", "CHECK (discount_type IN ('percentage', 'fixed_amount', 'full_coverage'))"},
		{"voucher_contracts", "voucher_contracts_scope_check", "CHECK (target_scope IN ('all', 'single_session', 'session_package', 'subscription'))"},
		{"voucher_contracts", "voucher_contracts_duration_check", "CHECK (stripe_duration_rule IN ('once', 'repeating', 'forever'))"},
		{"voucher_contracts", "voucher_contracts_status_check", "CHECK (status IN ('active', 'paused', 'archived'))"},
		{"vouchers", "vouchers_status_check", "CHECK (status IN ('active', 'exhausted', 'voided'))"},
	}
	for _, c := range checks {
		if err := addConstraint(tx, c.table, c.name, c.expr); err != nil {
			return wrap("admin empowerment check "+c.name, err)
		}
	}

	// Seed Permissions and default Roles
	if err := seedPermissions(tx); err != nil {
		return wrap("seed permissions", err)
	}

	return nil
}

func seedPermissions(tx *gorm.DB) error {
	perms := []model.AdminPermission{
		// Users
		{Key: "users:read", Name: "View Users", Module: "users"},
		{Key: "users:create", Name: "Create Users", Module: "users"},
		{Key: "users:update", Name: "Edit Users", Module: "users"},
		{Key: "users:delete", Name: "Deactivate Users", Module: "users"},

		// Therapists
		{Key: "therapists:read", Name: "View Therapists", Module: "therapists"},
		{Key: "therapists:create", Name: "Onboard Therapists", Module: "therapists"},
		{Key: "therapists:update", Name: "Edit Therapists", Module: "therapists"},
		{Key: "therapists:delete", Name: "Suspend Therapists", Module: "therapists"},
		{Key: "therapists:vet", Name: "Review Vetting & Status", Module: "therapists"},

		// Sessions & Orders
		{Key: "sessions:read", Name: "View Sessions & Orders", Module: "sessions"},
		{Key: "sessions:update", Name: "Update Sessions", Module: "sessions"},
		{Key: "sessions:cancel", Name: "Cancel Sessions", Module: "sessions"},
		{Key: "sessions:refund", Name: "Refund Sessions (Stripe)", Module: "sessions"},

		// Calendar
		{Key: "calendar:read", Name: "View Master Calendar", Module: "calendar"},
		{Key: "calendar:write", Name: "Manage Calendar Slots", Module: "calendar"},
		{Key: "calendar:assign", Name: "Assign Clients to Therapists", Module: "calendar"},

		// Vouchers & Contracts
		{Key: "vouchers:read", Name: "View Vouchers & Contracts", Module: "vouchers"},
		{Key: "vouchers:manage", Name: "Manage Vouchers & Contracts", Module: "vouchers"},

		// Billing & Pricing
		{Key: "billing:read", Name: "View Billing & Gateways", Module: "billing"},
		{Key: "billing:manage", Name: "Manage Gateways & Pricing", Module: "billing"},

		// Roles & ACL
		{Key: "roles:manage", Name: "Manage Roles & Permissions", Module: "roles"},

		// Docs
		{Key: "docs:read", Name: "View Documentation Hub", Module: "docs"},
	}

	for _, p := range perms {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			DoNothing: true,
		}).Create(&p).Error; err != nil {
			return err
		}
	}

	// Seed default Admin role
	now := time.Now().UTC()
	adminRoleID := uuid.MustParse("00000000-0000-0000-0000-000000000010")
	adminRole := model.AdminRole{
		ID:          adminRoleID,
		Name:        "admin",
		Description: ptr("Full administrator with access to operational modules"),
		IsSystem:    true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoNothing: true,
	}).Create(&adminRole).Error; err != nil {
		return err
	}

	// Grant all permissions to the admin role
	for _, p := range perms {
		rp := model.AdminRolePermission{
			RoleID:        adminRoleID,
			PermissionKey: p.Key,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "role_id"}, {Name: "permission_key"}},
			DoNothing: true,
		}).Create(&rp).Error; err != nil {
			return err
		}
	}

	return nil
}

func ptr[T any](v T) *T { return &v }
