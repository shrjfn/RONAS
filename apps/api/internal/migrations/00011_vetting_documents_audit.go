package migrations

import (
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// addVettingDocumentsAndAudit adds therapist vetting documents and the reviewer
// who passed credentials (audit G-10), the outcome of each vetting decision in
// the status log, and the admin action log (G-17) with the audit:read
// permission. It only adds: audit_logs and its checks are untouched.
func addVettingDocumentsAndAudit(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&model.TherapistDocument{}, &model.AdminAction{}, &model.TherapistStatusLog{}, &model.TherapistProfile{}); err != nil {
		return wrap("vetting documents tables", err)
	}
	for _, fk := range []foreignKey{
		{"therapist_documents", "therapist_id", "therapist_profiles", cascade},
		{"therapist_documents", "uploaded_by_user_id", "user", setNull},
		{"therapist_profiles", "vetting_credentials_by", "user", setNull},
		{"admin_actions", "actor_user_id", "user", restrict},
	} {
		if err := addForeignKey(tx, fk); err != nil {
			return wrap("documents fk "+fk.column, err)
		}
	}
	for _, c := range []check{
		oneOf("therapist_documents", "kind", "license", "identity", "qualification", "insurance", "other"),
		oneOf("therapist_documents", "content_type", "application/pdf", "image/jpeg", "image/png"),
		{table: "therapist_documents", name: "therapist_documents_size_ck", expr: "size_bytes > 0 AND size_bytes <= 5242880"},
		{table: "therapist_status_logs", name: "therapist_status_logs_outcome_ck", expr: "outcome IS NULL OR outcome IN ('pending', 'passed', 'failed')"},
		oneOf("admin_actions", "action", "admin.mutation", "admin.document_read"),
		{table: "admin_actions", name: "admin_actions_detail_ck", expr: "action <> 'admin.mutation' OR detail IS NOT NULL"},
	} {
		if err := addConstraint(tx, c.table, c.name, "CHECK ("+c.expr+")"); err != nil {
			return wrap("vetting check "+c.name, err)
		}
	}
	p := model.AdminPermission{Key: "audit:read", Name: "Read the Admin Audit Log", Module: "audit"}
	if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoNothing: true}).Create(&p).Error; err != nil {
		return wrap("audit permission", err)
	}
	rp := model.AdminRolePermission{RoleID: adminSystemRoleID, PermissionKey: p.Key}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "role_id"}, {Name: "permission_key"}},
		DoNothing: true,
	}).Create(&rp).Error; err != nil {
		return wrap("grant audit permission", err)
	}
	return nil
}
