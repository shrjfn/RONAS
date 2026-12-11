package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/domain/roles"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/password"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ForgotPassword always succeeds for a non-empty email. It does not reveal whether the mailbox exists.
// For a known, changeable account it mails a one-hour reset link in locale (fa or en), after the
// response.
func (s *Service) ForgotPassword(ctx context.Context, email, locale string) {
	raw, err := s.startPasswordReset(ctx, email)
	if err != nil {
		s.logStore(err)
		return
	}
	if raw == "" {
		return
	}
	if to, ok := normalizeEmail(email); ok {
		s.sendPasswordReset(to, locale, raw)
	}
}

func (s *Service) startPasswordReset(ctx context.Context, email string) (string, error) {
	normalized, ok := normalizeEmail(email)
	if !ok {
		return "", nil
	}
	var user model.User
	err := s.db.WithContext(ctx).Where("lower(email) = ?", normalized).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if roles.IsProtected(user.Role) {
		// The super admin password comes from the environment only. Answer like
		// any other address and issue no token.
		return "", nil
	}
	raw, err := newRaw()
	if err != nil {
		return "", errStore
	}
	now := s.nowUTC()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("identifier = ?", resetPrefix+user.ID.String()).Delete(&model.Verification{}).Error; err != nil {
			return err
		}
		return s.insertVerification(tx, resetPrefix+user.ID.String(), raw, now.Add(resetTTL), now)
	})
	if err != nil {
		return "", err
	}
	return raw, nil
}

// ResetPassword consumes a hashed single-use token, stores a new argon2id hash, and revokes every refresh token.
func (s *Service) ResetPassword(ctx context.Context, token, pw string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return errInvalid
	}
	if !passwordOK(pw) {
		return errWeakPassword
	}
	pwHash, err := password.Hash(pw)
	if err != nil {
		return errStore
	}
	return s.consumeVerification(ctx, hashSecret(token), resetPrefix, func(tx *gorm.DB, userID uuid.UUID, now time.Time) error {
		if err := s.guardMutable(tx, userID); err != nil {
			return err
		}
		res := tx.Model(&model.Account{}).
			Where("user_id = ? AND provider_id = ?", userID, credentialProvider).
			Updates(map[string]any{"password": pwHash, "updated_at": now})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errInvalid
		}
		// A reset is what someone does after losing control of the account,
		// so the private calendar address stops working too (audit J-09).
		if err := tx.Model(&model.User{}).Where("id = ?", userID).
			Updates(map[string]any{"calendar_token_hash": nil, "calendar_token": nil}).Error; err != nil {
			return err
		}
		return revokeUserTokens(tx, userID, now)
	})
}

// VerifyEmail consumes a hashed single-use token. Sign-in stays allowed when the flag is still false.
func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return errInvalid
	}
	return s.consumeVerification(ctx, hashSecret(token), emailPrefix, func(tx *gorm.DB, userID uuid.UUID, now time.Time) error {
		if err := s.guardMutable(tx, userID); err != nil {
			return err
		}
		res := tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"email_verified": true,
			"updated_at":     now,
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errInvalid
		}
		return nil
	})
}

func (s *Service) issueEmailVerification(ctx context.Context, userID uuid.UUID) (string, error) {
	raw, err := newRaw()
	if err != nil {
		return "", errStore
	}
	now := s.nowUTC()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("identifier = ?", emailPrefix+userID.String()).Delete(&model.Verification{}).Error; err != nil {
			return err
		}
		return s.insertVerification(tx, emailPrefix+userID.String(), raw, now.Add(emailTTL), now)
	})
	if err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) insertEmailToken(tx *gorm.DB, userID uuid.UUID, now time.Time) (string, error) {
	raw, err := newRaw()
	if err != nil {
		return "", errStore
	}
	if err := s.insertVerification(tx, emailPrefix+userID.String(), raw, now.Add(emailTTL), now); err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) insertVerification(tx *gorm.DB, identifier, raw string, expires, now time.Time) error {
	stamp := now
	row := model.Verification{
		ID:         uuid.New(),
		Identifier: identifier,
		Value:      hashSecret(raw),
		ExpiresAt:  expires,
		CreatedAt:  &stamp,
		UpdatedAt:  &stamp,
	}
	return tx.Create(&row).Error
}

func (s *Service) consumeVerification(ctx context.Context, sum, prefix string, apply func(tx *gorm.DB, userID uuid.UUID, now time.Time) error) error {
	now := s.nowUTC()
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row model.Verification
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("value = ?", sum).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errInvalid
		}
		if err != nil {
			return err
		}
		userID, ok := userIDFromIdentifier(row.Identifier, prefix)
		if !ok || !row.ExpiresAt.After(now) {
			return errInvalid
		}
		res := tx.Where("id = ?", row.ID).Delete(&model.Verification{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errInvalid
		}
		return apply(tx, userID, now)
	})
	if err == nil || errors.Is(err, errInvalid) || errors.Is(err, errUnauthorized) || errors.Is(err, errProtected) {
		return err
	}
	return s.store(err)
}
