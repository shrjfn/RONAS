package migrations

import "gorm.io/gorm"

// addAdminOverride lets the audit log hold the super admin's override
// (admin.override): the action CHECK gains the value, and an override row
// must carry its detail (what changed and the stated reason). A changed CHECK
// is a new migration: the old constraint is dropped and the wider one added.
func addAdminOverride(tx *gorm.DB) error {
	const name = "admin_actions_action_check"
	if err := tx.Exec("ALTER TABLE admin_actions DROP CONSTRAINT IF EXISTS " + ident(name)).Error; err != nil {
		return wrap("drop "+name, err)
	}
	if err := addConstraint(tx, "admin_actions", name,
		"CHECK (action IN ('admin.mutation', 'admin.document_read', 'admin.override'))"); err != nil {
		return wrap("add "+name, err)
	}
	if err := addConstraint(tx, "admin_actions", "admin_actions_override_detail_ck",
		"CHECK (action <> 'admin.override' OR detail IS NOT NULL)"); err != nil {
		return wrap("add admin_actions_override_detail_ck", err)
	}
	return nil
}
