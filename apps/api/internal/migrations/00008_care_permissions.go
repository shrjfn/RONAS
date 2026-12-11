package migrations

import (
	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// adminSystemRoleID is the default "admin" role seeded by 00004.
var adminSystemRoleID = uuid.MustParse("00000000-0000-0000-0000-000000000010")

// addCarePermissions registers the care-team inbox permissions. The inbox was
// open to any staff account before permissions were enforced; the default admin
// role keeps both, and a custom role gets them only when an admin grants them.
func addCarePermissions(tx *gorm.DB) error {
	perms := []model.AdminPermission{
		{Key: "care:read", Name: "Read Care-Team Messages", Module: "care"},
		{Key: "care:reply", Name: "Reply to Care-Team Messages", Module: "care"},
	}
	for _, p := range perms {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			DoNothing: true,
		}).Create(&p).Error; err != nil {
			return wrap("care permission "+p.Key, err)
		}
		rp := model.AdminRolePermission{RoleID: adminSystemRoleID, PermissionKey: p.Key}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "role_id"}, {Name: "permission_key"}},
			DoNothing: true,
		}).Create(&rp).Error; err != nil {
			return wrap("grant care permission "+p.Key, err)
		}
	}
	return nil
}
