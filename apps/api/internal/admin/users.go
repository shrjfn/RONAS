package admin

import (
	"context"
	"errors"
	"github.com/ronas/api/internal/privacy"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/domain/roles"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/password"
	"gorm.io/gorm"
)

var (
	ErrEmailTaken       = errors.New("email_taken")
	ErrSuperAdminLocked = errors.New("super_admin_locked")
	ErrNotFound         = errors.New("not_found")
)

// UserListItem is one row in the admin users table.
type UserListItem struct {
	ID                  uuid.UUID  `json:"id"`
	Name                string     `json:"name"`
	Email               string     `json:"email"`
	EmailVerified       bool       `json:"emailVerified"`
	Role                string     `json:"role"`
	Phone               *string    `json:"phone"`
	Image               *string    `json:"image"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
	BookingsCount       int64      `json:"bookingsCount"`
	HasIntake           bool       `json:"hasIntake"`
	SelectedTherapistID *uuid.UUID `json:"selectedTherapistId,omitempty"`
}

// UserListFilter controls search and pagination.
type UserListFilter struct {
	Query    string
	Role     string
	Verified *bool
	Page     int
	Limit    int
}

// UserDetailView is the full user and profile details.
// It names the fields it shows: whole models would carry the calendar token
// hash, the encrypted intake note, a payment customer id, and clinical
// concerns, none of which an account screen needs.
type UserDetailView struct {
	User          UserDetailAccount    `json:"user"`
	ClientProfile *UserDetailClient    `json:"clientProfile,omitempty"`
	Therapist     *UserDetailTherapist `json:"therapistProfile,omitempty"`
	BookingsCount int64                `json:"bookingsCount"`
}

// UserDetailAccount is the account part of the detail.
type UserDetailAccount struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	Email            string    `json:"email"`
	EmailVerified    bool      `json:"emailVerified"`
	Role             string    `json:"role"`
	Phone            *string   `json:"phone"`
	TwoFactorEnabled bool      `json:"twoFactorEnabled"`
	CreatedAt        time.Time `json:"createdAt"`
}

// UserDetailClient is the client profile part, without clinical content.
type UserDetailClient struct {
	ID                  uuid.UUID  `json:"id"`
	Timezone            string     `json:"timezone"`
	SelectedTherapistID *uuid.UUID `json:"selectedTherapistId"`
	HasIntake           bool       `json:"hasIntake"`
}

// UserDetailTherapist is the therapist profile part.
type UserDetailTherapist struct {
	ID            uuid.UUID `json:"id"`
	VettingStatus string    `json:"vettingStatus"`
	Timezone      string    `json:"timezone"`
}

// ListUsers queries users with filters, search, and pagination.
func (s *Service) ListUsers(ctx context.Context, f UserListFilter) ([]UserListItem, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Limit < 1 || f.Limit > 100 {
		f.Limit = 25
	}
	offset := (f.Page - 1) * f.Limit

	q := s.db.WithContext(ctx).Table(`"user" AS u`)
	if f.Role != "" {
		q = q.Where("u.role = ?", f.Role)
	}
	if f.Verified != nil {
		q = q.Where("u.email_verified = ?", *f.Verified)
	}
	if f.Query != "" {
		pattern := "%" + strings.TrimSpace(f.Query) + "%"
		q = q.Where("u.name ILIKE ? OR u.email ILIKE ? OR u.phone ILIKE ?", pattern, pattern, pattern)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, s.store("list_users_count", err)
	}

	type rawRow struct {
		ID                  uuid.UUID
		Name                string
		Email               string
		EmailVerified       bool
		Role                string
		Phone               *string
		Image               *string
		CreatedAt           time.Time
		UpdatedAt           time.Time
		BookingsCount       int64
		HasIntake           bool
		SelectedTherapistID *uuid.UUID
	}
	var rows []rawRow

	err := q.Select(`
		u.id, u.name, u.email, u.email_verified, u.role, u.phone, u.image, u.created_at, u.updated_at,
		COALESCE((SELECT COUNT(*) FROM bookings b WHERE b.client_id = cp.id), 0) AS bookings_count,
		(cp.intake_note_encrypted IS NOT NULL) AS has_intake,
		cp.selected_therapist_id
	`).
		Joins(`LEFT JOIN client_profiles cp ON cp.user_id = u.id`).
		Order("u.created_at DESC, u.id DESC").
		Limit(f.Limit).
		Offset(offset).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, s.store("list_users_scan", err)
	}

	items := make([]UserListItem, len(rows))
	for i, r := range rows {
		items[i] = UserListItem{
			ID:                  r.ID,
			Name:                r.Name,
			Email:               r.Email,
			EmailVerified:       r.EmailVerified,
			Role:                r.Role,
			Phone:               r.Phone,
			Image:               r.Image,
			CreatedAt:           r.CreatedAt,
			UpdatedAt:           r.UpdatedAt,
			BookingsCount:       r.BookingsCount,
			HasIntake:           r.HasIntake,
			SelectedTherapistID: r.SelectedTherapistID,
		}
	}
	return items, total, nil
}

// GetUserDetail returns full profile information for an account.
func (s *Service) GetUserDetail(ctx context.Context, id uuid.UUID) (UserDetailView, error) {
	var u model.User
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return UserDetailView{}, ErrNotFound
		}
		return UserDetailView{}, s.store("get_user", err)
	}

	view := UserDetailView{User: UserDetailAccount{
		ID: u.ID, Name: u.Name, Email: u.Email, EmailVerified: u.EmailVerified, Role: u.Role,
		Phone: u.Phone, TwoFactorEnabled: u.TwoFactorEnabled, CreatedAt: u.CreatedAt,
	}}

	var cp model.ClientProfile
	if err := s.db.WithContext(ctx).Where("user_id = ?", id).Take(&cp).Error; err == nil {
		view.ClientProfile = &UserDetailClient{
			ID: cp.ID, Timezone: cp.Timezone, SelectedTherapistID: cp.SelectedTherapistID,
			HasIntake: cp.IntakeNoteEncrypted != nil,
		}
		_ = s.db.WithContext(ctx).Model(&model.Booking{}).Where("client_id = ?", cp.ID).Count(&view.BookingsCount).Error
	}

	var tp model.TherapistProfile
	if err := s.db.WithContext(ctx).Where("user_id = ?", id).Take(&tp).Error; err == nil {
		view.Therapist = &UserDetailTherapist{ID: tp.ID, VettingStatus: tp.VettingStatus, Timezone: tp.Timezone}
	}
	return view, nil
}

// CreateUserInput is the input to create a user.
type CreateUserInput struct {
	Name          string  `json:"name"`
	Email         string  `json:"email"`
	Password      string  `json:"password"`
	Role          string  `json:"role"`
	Phone         *string `json:"phone"`
	EmailVerified bool    `json:"emailVerified"`
}

// CreateUser creates a new account. Super Admin role cannot be created here.
func (s *Service) CreateUser(ctx context.Context, in CreateUserInput) (model.User, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	name := strings.TrimSpace(in.Name)
	if email == "" || name == "" || in.Password == "" {
		return model.User{}, ErrInvalid
	}
	role := strings.ToLower(strings.TrimSpace(in.Role))
	if role == "" {
		role = roles.Client
	}
	if role == roles.SuperAdmin || !roles.Valid(role) {
		return model.User{}, ErrInvalid
	}

	var existing int64
	_ = s.db.WithContext(ctx).Model(&model.User{}).Where("email = ?", email).Count(&existing).Error
	if existing > 0 {
		return model.User{}, ErrEmailTaken
	}

	hash, err := password.Hash(in.Password)
	if err != nil {
		return model.User{}, s.store("hash_pwd", err)
	}

	now := s.now()
	u := model.User{
		ID:            uuid.New(),
		Name:          name,
		Email:         email,
		EmailVerified: in.EmailVerified,
		Role:          role,
		Phone:         in.Phone,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		acc := model.Account{
			ID:         uuid.New(),
			AccountID:  email,
			ProviderID: "credential",
			UserID:     u.ID,
			Password:   &hash,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := tx.Create(&acc).Error; err != nil {
			return err
		}
		if role == roles.Client {
			cp := model.ClientProfile{
				ID:        uuid.New(),
				UserID:    u.ID,
				Timezone:  "UTC",
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := tx.Create(&cp).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return model.User{}, s.store("create_user_tx", err)
	}

	return u, nil
}

// UpdateUserInput is the input to edit an account.
type UpdateUserInput struct {
	Name          *string `json:"name"`
	Email         *string `json:"email"`
	Phone         *string `json:"phone"`
	Role          *string `json:"role"`
	EmailVerified *bool   `json:"emailVerified"`
}

// UpdateUser updates user details. Protects super_admin from any modification.
func (s *Service) UpdateUser(ctx context.Context, id uuid.UUID, in UpdateUserInput) error {
	var u model.User
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	if roles.IsProtected(u.Role) {
		return ErrSuperAdminLocked
	}

	updates := map[string]any{"updated_at": s.now()}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		updates["name"] = strings.TrimSpace(*in.Name)
	}
	if in.Email != nil {
		clean := strings.ToLower(strings.TrimSpace(*in.Email))
		if clean != "" && clean != u.Email {
			var count int64
			_ = s.db.WithContext(ctx).Model(&model.User{}).Where("email = ? AND id != ?", clean, id).Count(&count).Error
			if count > 0 {
				return ErrEmailTaken
			}
			updates["email"] = clean
		}
	}
	if in.Phone != nil {
		updates["phone"] = in.Phone
	}
	if in.EmailVerified != nil {
		updates["email_verified"] = *in.EmailVerified
	}
	if in.Role != nil {
		newRole := strings.ToLower(strings.TrimSpace(*in.Role))
		if newRole == roles.SuperAdmin || !roles.Valid(newRole) {
			return ErrInvalid
		}
		updates["role"] = newRole
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		if _, changed := updates["email"]; !changed {
			return nil
		}
		// A new sign-in address: every session of the old one ends, and no
		// reset or verification link sent to it stays usable.
		if err := tx.Model(&model.RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", id).
			Update("revoked_at", s.now()).Error; err != nil {
			return err
		}
		return tx.Where("identifier LIKE ?", "%"+id.String()).Delete(&model.Verification{}).Error
	})
}

// RoleOf returns the role of a user, or ErrNotFound.
func (s *Service) RoleOf(ctx context.Context, id uuid.UUID) (string, error) {
	var u model.User
	err := s.db.WithContext(ctx).Select("role").Where("id = ?", id).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", s.store("role_of", err)
	}
	return u.Role, nil
}

// DeleteUser deletes or deactivates an account if it's not super_admin.
func (s *Service) DeleteUser(ctx context.Context, id uuid.UUID) error {
	var u model.User
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	if roles.IsProtected(u.Role) {
		return ErrSuperAdminLocked
	}

	// Erase rather than delete: bookings, payments, and audit rows refer to
	// this account and must survive it (audit J-14).
	if s.eraser == nil {
		return ErrNotSupported
	}
	switch err := s.eraser.EraseAccount(ctx, id); {
	case err == nil:
		return nil
	case errors.Is(err, privacy.ErrUpcoming):
		return ErrUpcoming
	case errors.Is(err, privacy.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, privacy.ErrNotSupported):
		return ErrSuperAdminLocked
	default:
		return err
	}
}
