package migrations

import (
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// addSafetyFollowUps adds the task a crisis flag opens, its constraints, and
// the safety:read and safety:manage permissions, which the default admin role
// holds.
func addSafetyFollowUps(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&model.SafetyFollowUp{}); err != nil {
		return wrap("safety follow-ups table", err)
	}
	for _, fk := range []foreignKey{
		{"safety_follow_ups", "client_id", "client_profiles", cascade},
		{"safety_follow_ups", "owner_user_id", "user", setNull},
		{"safety_follow_ups", "closed_by_user_id", "user", setNull},
	} {
		if err := addForeignKey(tx, fk); err != nil {
			return wrap("safety fk "+fk.column, err)
		}
	}
	for _, c := range []check{
		oneOf("safety_follow_ups", "source", "intake", "message", "report"),
		oneOf("safety_follow_ups", "status", "open", "closed"),
		{
			table: "safety_follow_ups", name: "safety_follow_ups_outcome_check",
			expr: "outcome IS NULL OR outcome IN ('contacted_safe', 'referred_emergency', 'no_risk_found', 'unreachable', 'duplicate')",
		},
		{
			table: "safety_follow_ups", name: "safety_follow_ups_closed_check",
			expr: "(status = 'open' AND closed_at IS NULL AND outcome IS NULL) OR (status = 'closed' AND closed_at IS NOT NULL AND outcome IS NOT NULL)",
		},
	} {
		if err := addConstraint(tx, c.table, c.name, "CHECK ("+c.expr+")"); err != nil {
			return wrap("safety check "+c.name, err)
		}
	}
	// One open task per flagged record: a retried write cannot open a second.
	if err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS safety_follow_ups_open_source_idx
		ON safety_follow_ups (source, source_id) WHERE status = 'open'`).Error; err != nil {
		return wrap("safety open index", err)
	}
	for _, p := range []model.AdminPermission{
		{Key: "safety:read", Name: "Read Safety Follow-ups", Module: "safety"},
		{Key: "safety:manage", Name: "Claim and Close Safety Follow-ups", Module: "safety"},
	} {
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoNothing: true}).Create(&p).Error; err != nil {
			return wrap("safety permission "+p.Key, err)
		}
		rp := model.AdminRolePermission{RoleID: adminSystemRoleID, PermissionKey: p.Key}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "role_id"}, {Name: "permission_key"}},
			DoNothing: true,
		}).Create(&rp).Error; err != nil {
			return wrap("grant safety permission "+p.Key, err)
		}
	}
	return nil
}
