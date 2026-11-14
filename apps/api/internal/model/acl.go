package model

import (
	"time"

	"github.com/google/uuid"
)

// AdminPermission is an atomic permission string categorized by module.
type AdminPermission struct {
	Key         string  `gorm:"column:key;type:text;primaryKey"`
	Name        string  `gorm:"column:name;type:text;not null"`
	Module      string  `gorm:"column:module;type:text;not null"`
	Description *string `gorm:"column:description;type:text"`
}

func (AdminPermission) TableName() string { return "admin_permissions" }

// AdminRole is a staff role bundle with assigned permissions.
type AdminRole struct {
	ID          uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	Name        string    `gorm:"column:name;type:text;not null;unique"`
	Description *string   `gorm:"column:description;type:text"`
	IsSystem    bool      `gorm:"column:is_system;type:boolean;not null;default:false"`
	CreatedAt   time.Time `gorm:"column:created_at;type:timestamptz;not null"`
	UpdatedAt   time.Time `gorm:"column:updated_at;type:timestamptz;not null"`
}

func (AdminRole) TableName() string { return "admin_roles" }

// AdminRolePermission maps an AdminRole to an AdminPermission.
type AdminRolePermission struct {
	RoleID        uuid.UUID `gorm:"column:role_id;type:uuid;primaryKey"`
	PermissionKey string    `gorm:"column:permission_key;type:text;primaryKey"`
}

func (AdminRolePermission) TableName() string { return "admin_role_permissions" }

// AdminUserRole assigns an admin account to an AdminRole.
type AdminUserRole struct {
	UserID     uuid.UUID `gorm:"column:user_id;type:uuid;primaryKey"`
	RoleID     uuid.UUID `gorm:"column:role_id;type:uuid;not null"`
	AssignedAt time.Time `gorm:"column:assigned_at;type:timestamptz;not null"`
}

func (AdminUserRole) TableName() string { return "admin_user_roles" }
