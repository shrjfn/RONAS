package auth

import (
	"context"
	"errors"

	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// Refresh rotates the presented refresh token. Reuse of an already-revoked jti revokes that family.
func (s *Service) Refresh(ctx context.Context, raw string) (Result, error) {
	parsed, err := s.tokens.ParseRefresh(raw)
	if err != nil {
		return Result{}, errUnauthorized
	}
	now := s.nowUTC()
	var issued Result
	reused := false
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := lockRefresh(tx, hashSecret(parsed.JTI))
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errUnauthorized
		}
		if err != nil {
			return s.store(err)
		}
		if row.UserID != parsed.UserID {
			return errUnauthorized
		}
		if row.RevokedAt != nil {
			if err := revokeFamily(tx, row.FamilyID, now); err != nil {
				return s.store(err)
			}
			reused = true
			return nil
		}
		if !row.ExpiresAt.After(now) {
			return errUnauthorized
		}
		if err := tx.Model(&model.RefreshToken{}).Where("id = ?", row.ID).Update("revoked_at", now).Error; err != nil {
			return s.store(err)
		}
		user, err := s.takeUser(tx, row.UserID)
		if errors.Is(err, errUnauthorized) {
			return errUnauthorized
		}
		if err != nil {
			return s.store(err)
		}
		issued, err = s.issuePair(tx, user, row.FamilyID, now)
		return err
	})
	if err != nil {
		return Result{}, err
	}
	if reused {
		return Result{}, errUnauthorized
	}
	return issued, nil
}

// SignOut revokes the refresh family for a still-valid refresh token.
func (s *Service) SignOut(ctx context.Context, raw string) error {
	parsed, err := s.tokens.ParseRefresh(raw)
	if err != nil {
		return errUnauthorized
	}
	now := s.nowUTC()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := lockRefresh(tx, hashSecret(parsed.JTI))
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errUnauthorized
		}
		if err != nil {
			return s.store(err)
		}
		if row.UserID != parsed.UserID || row.RevokedAt != nil || !row.ExpiresAt.After(now) {
			return errUnauthorized
		}
		if err := revokeFamily(tx, row.FamilyID, now); err != nil {
			return s.store(err)
		}
		return nil
	})
}
