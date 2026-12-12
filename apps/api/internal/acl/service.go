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
// Super Admin accounts always have wildcard access to every permission. A staff
// account with an assigned custom role has exactly that role's permissions; one
// without an assignment has the default "admin" system role's. Any database
// error denies.
func (s *Service) HasPermission(ctx context.Context, userID uuid.UUID, role, perm string) bool {
	perms, err := s.UserPermissions(ctx, userID, role)
	if err != nil {
		return false
	}
	for _, p := range perms {
		if p == perm {
			return true
		}
	}
	return false
}

// UserPermissions returns the list of permission keys granted to a user. The
// role is read from the database, never taken from the caller's token: a
// demoted or erased staff member keeps nothing for the rest of a token's
// life. The tokenRole argument is ignored and kept for the interface.
func (s *Service) UserPermissions(ctx context.Context, userID uuid.UUID, tokenRole string) ([]string, error) {
	_ = tokenRole
	var found []string
	if err := s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Pluck("role", &found).Error; err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return []string{}, nil
	}
	role := found[0]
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

	// An assigned custom role is the whole grant, even when it is empty: it
	// never falls back to the default role's broader set.
	var assigned int64
	if err := s.db.WithContext(ctx).Table("admin_user_roles").
		Where("user_id = ?", userID).Count(&assigned).Error; err != nil {
		return nil, err
	}
	perms := []string{}
	if assigned > 0 {
		err := s.db.WithContext(ctx).Table("admin_user_roles aur").
			Joins("JOIN admin_role_permissions arp ON arp.role_id = aur.role_id").
			Where("aur.user_id = ?", userID).
			Pluck("arp.permission_key", &perms).Error
		return perms, err
	}

	// No assignment: the default admin role.
	err := s.db.WithContext(ctx).Table("admin_roles ar").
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

// ErrSystemRole refuses a change to a built-in role (the default admin role).
var ErrSystemRole = errors.New("acl: system role")

// RoleGrant reports whether a role is a built-in one and the keys it holds.
func (s *Service) RoleGrant(ctx context.Context, roleID uuid.UUID) (bool, []string, error) {
	var role model.AdminRole
	if err := s.db.WithContext(ctx).Where("id = ?", roleID).Take(&role).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil, ErrNotFound
		}
		return false, nil, err
	}
	perms := []string{}
	err := s.db.WithContext(ctx).Model(&model.AdminRolePermission{}).Where("role_id = ?", roleID).Pluck("permission_key", &perms).Error
	return role.IsSystem, perms, err
}

// DefaultAdminPermissions is what a staff account with no assigned role
// holds: the keys of the built-in admin role.
func (s *Service) DefaultAdminPermissions(ctx context.Context) ([]string, error) {
	perms := []string{}
	err := s.db.WithContext(ctx).Table("admin_roles ar").
		Joins("JOIN admin_role_permissions arp ON arp.role_id = ar.id").
		Where("ar.name = 'admin'").
		Pluck("arp.permission_key", &perms).Error
	return perms, err
}

// UpdateRole updates an existing custom role. A built-in role cannot be
// changed. Its permissions are replaced only when perms is not nil, so an
// edit of the description alone keeps them.
func (s *Service) UpdateRole(ctx context.Context, roleID uuid.UUID, description *string, perms []string) error {
	var role model.AdminRole
	if err := s.db.WithContext(ctx).Where("id = ?", roleID).Take(&role).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	if role.IsSystem {
		return ErrSystemRole
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if description != nil {
			if err := tx.Model(&role).Update("description", description).Error; err != nil {
				return err
			}
		}
		if perms == nil {
			return nil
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
