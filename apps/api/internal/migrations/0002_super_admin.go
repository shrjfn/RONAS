package migrations

import (
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// addSuperAdminRole lets user.role hold super_admin and allows at most one such
// row. Databases built before this migration have the old CHECK, which
// AutoMigrate and addConstraint leave alone, so the constraint is replaced. The
// partial unique index user_single_super_admin comes from the model tag.
func addSuperAdminRole(tx *gorm.DB) error {
	if err := replaceConstraint(tx, userRoleCheck.table, userRoleCheck.name, "CHECK ("+userRoleCheck.expr+")"); err != nil {
		return wrap("role check", err)
	}
	if err := tx.AutoMigrate(&model.User{}); err != nil {
		return wrap("single super admin index", err)
	}
	return nil
}
