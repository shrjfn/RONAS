package acl

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/domain/roles"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrNotFound = errors.New("not_found")
	ErrInvalid  = errors.New("invalid")
)

// Service provides ACL and RBAC permission checks and role management.
type Service struct {
	db  *gorm.DB
	now func() time.Time
}

// NewService creates a new ACL service.
func NewService(db *gorm.DB) *Service {
	return &Service{
		db:  db,
		now: func() time.Time { return time.Now().UTC() },
	}
}

// HasPermission reports whether a user has the specified permission.
// Super Admin accounts always have wildcard access to every permission.
func (s *Service) HasPermission(ctx context.Context, userID uuid.UUID, role, perm string) bool {
	if role == roles.SuperAdmin {
		return true
	}
	if !roles.IsStaff(role) {
		return false
	}

	// Check if user has an assigned custom admin role
	var count int64
	err := s.db.WithContext(ctx).Table("admin_user_roles aur").
		Joins("JOIN admin_role_permissions arp ON arp.role_id = aur.role_id").
		Where("aur.user_id = ? AND arp.permission_key = ?", userID, perm).
		Count(&count).Error
	if err == nil && count > 0 {
		return true
	}

	// Fallback for standard admin accounts without a custom role assignment:
	// check default "admin" system role
	err = s.db.WithContext(ctx).Table("admin_roles ar").
		Joins("JOIN admin_role_permissions arp ON arp.role_id = ar.id").
		Where("ar.name = 'admin' AND arp.permission_key = ?", perm).
		Count(&count).Error
	return err == nil && count > 0
}

// UserPermissions returns the list of permission keys granted to a user.
func (s *Service) UserPermissions(ctx context.Context, userID uuid.UUID, role string) ([]string, error) {
	if role == roles.SuperAdmin {
		var all []string
		if err := s.db.WithContext(ctx).Model(&model.AdminPermission{}).Pluck("key", &all).Error; err != nil {
			return nil, err
		}
		return all, nil
	}
	if !roles.IsStaff(role) {
		return []string{}, nil
	}

	var perms []string
	// Check user role first
	err := s.db.WithContext(ctx).Table("admin_user_roles aur").
		Joins("JOIN admin_role_permissions arp ON arp.role_id = aur.role_id").
		Where("aur.user_id = ?", userID).
		Pluck("arp.permission_key", &perms).Error
	if err != nil {
		return nil, err
	}
	if len(perms) > 0 {
		return perms, nil
	}

	// Fallback to default admin role
	err = s.db.WithContext(ctx).Table("admin_roles ar").
		Joins("JOIN admin_role_permissions arp ON arp.role_id = ar.id").
		Where("ar.name = 'admin'").
		Pluck("arp.permission_key", &perms).Error
	return perms, err
}

// ListPermissions returns all registered permissions grouped by module.
func (s *Service) ListPermissions(ctx context.Context) ([]model.AdminPermission, error) {
	var list []model.AdminPermission
	err := s.db.WithContext(ctx).Order("module ASC, key ASC").Find(&list).Error
	return list, err
}

// RoleView represents an admin role with its assigned permissions.
type RoleView struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	IsSystem    bool      `json:"isSystem"`
	Permissions []string  `json:"permissions"`
}

// ListRoles returns all admin roles with their assigned permissions.
func (s *Service) ListRoles(ctx context.Context) ([]RoleView, error) {
	var roles []model.AdminRole
	if err := s.db.WithContext(ctx).Order("name ASC").Find(&roles).Error; err != nil {
		return nil, err
	}

	views := make([]RoleView, len(roles))
	for i, r := range roles {
		var perms []string
		_ = s.db.WithContext(ctx).Model(&model.AdminRolePermission{}).
			Where("role_id = ?", r.ID).Pluck("permission_key", &perms).Error
		views[i] = RoleView{
			ID:          r.ID,
			Name:        r.Name,
			Description: r.Description,
			IsSystem:    r.IsSystem,
			Permissions: perms,
		}
	}
	return views, nil
}

// CreateRole creates a new custom admin role.
func (s *Service) CreateRole(ctx context.Context, name string, description *string, perms []string) (RoleView, error) {
	if name == "" || name == "super_admin" {
		return RoleView{}, ErrInvalid
	}
	now := s.now()
	role := model.AdminRole{
		ID:          uuid.New(),
		Name:        name,
		Description: description,
		IsSystem:    false,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&role).Error; err != nil {
			return err
		}
		for _, p := range perms {
			rp := model.AdminRolePermission{
				RoleID:        role.ID,
				PermissionKey: p,
			}
			if err := tx.Create(&rp).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return RoleView{}, err
	}

	return RoleView{
		ID:          role.ID,
		Name:        role.Name,
		Description: role.Description,
		IsSystem:    role.IsSystem,
		Permissions: perms,
	}, nil
}

// UpdateRole updates permissions for an existing admin role.
func (s *Service) UpdateRole(ctx context.Context, roleID uuid.UUID, description *string, perms []string) error {
	var role model.AdminRole
	if err := s.db.WithContext(ctx).Where("id = ?", roleID).Take(&role).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if description != nil {
			if err := tx.Model(&role).Update("description", description).Error; err != nil {
				return err
			}
		}
		// Replace permissions
		if err := tx.Where("role_id = ?", roleID).Delete(&model.AdminRolePermission{}).Error; err != nil {
			return err
		}
		for _, p := range perms {
			rp := model.AdminRolePermission{
				RoleID:        roleID,
				PermissionKey: p,
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rp).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// AssignUserRole assigns an admin role to a user.
func (s *Service) AssignUserRole(ctx context.Context, userID, roleID uuid.UUID) error {
	now := s.now()
	assignment := model.AdminUserRole{
		UserID:     userID,
		RoleID:     roleID,
		AssignedAt: now,
	}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"role_id", "assigned_at"}),
	}).Create(&assignment).Error
}
