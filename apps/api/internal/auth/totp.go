package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// SetupTOTP checks the password and returns an otpauth URI plus the secret query parameter.
// The secret is returned to the signed-in user. It is not logged.
func (s *Service) SetupTOTP(ctx context.Context, userID uuid.UUID, pw string) (string, string, error) {
	if err := s.guardFactor(s.db.WithContext(ctx), userID); err != nil {
		return "", "", err
	}
	if strings.TrimSpace(pw) == "" {
		return "", "", errInvalid
	}
	user, err := s.SessionUser(ctx, userID)
	if err != nil {
		return "", "", err
	}
	if !s.passwordMatches(ctx, user.ID, pw) {
		return "", "", errInvalid
	}
	required, err := s.challengeRequired(ctx, user)
	if err != nil {
		return "", "", err
	}
	if required {
		return "", "", errInvalid
	}
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "RONAS",
		AccountName: user.Email,
		Period:      30,
		SecretSize:  20,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		return "", "", errStore
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&model.TwoFactor{}).Where("user_id = ? AND verified = ?", user.ID, true).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return errInvalid
		}
		if err := tx.Where("user_id = ? AND verified = ?", user.ID, false).Delete(&model.TwoFactor{}).Error; err != nil {
			return err
		}
		row := model.TwoFactor{
			ID:          uuid.New(),
			Secret:      key.Secret(),
			BackupCodes: "[]",
			Verified:    false,
			UserID:      user.ID,
		}
		return tx.Create(&row).Error
	})
	if err != nil {
		if errors.Is(err, errInvalid) {
			return "", "", err
		}
		return "", "", s.store(err)
	}
	return key.URL(), key.Secret(), nil
}

// EnableTOTP confirms the current code and returns backup codes once. They are stored hashed.
// EnableTOTP verifies the first code and turns two-factor on. Every other
// session of the account ends: one opened before enrolment (perhaps with a
// stolen password) must not be upgraded to a two-factor session on its next
// refresh. keepRefresh is the caller's own refresh token, whose family stays.
func (s *Service) EnableTOTP(ctx context.Context, userID uuid.UUID, code, keepRefresh string) ([]string, error) {
	if err := s.guardFactor(s.db.WithContext(ctx), userID); err != nil {
		return nil, err
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, errInvalid
	}
	return s.finishEnable(ctx, userID, code, keepRefresh)
}

func (s *Service) finishEnable(ctx context.Context, userID uuid.UUID, code, keepRefresh string) ([]string, error) {
	var codes []string
	invalid := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := lockFactor(tx, userID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errInvalid
		}
		if err != nil {
			return err
		}
		if row.Verified {
			return errInvalid
		}
		step, ok := acceptTOTP(code, row.Secret, row.LastUsedStep, s.nowUTC())
		if !ok {
			if err := bumpFactorFailures(tx, row.ID); err != nil {
				return err
			}
			invalid = true
			return nil
		}
		plain, stored, err := newBackupCodes()
		if err != nil {
			return errStore
		}
		if err := tx.Model(&model.TwoFactor{}).Where("id = ?", row.ID).Updates(map[string]any{
			"verified":                  true,
			"backup_codes":              stored,
			"failed_verification_count": 0,
			"last_used_step":            step,
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"two_factor_enabled": true,
			"updated_at":         s.nowUTC(),
		}).Error; err != nil {
			return err
		}
		if err := s.revokeOtherSessions(tx, userID, keepRefresh); err != nil {
			return err
		}
		codes = plain
		return nil
	})
	if err != nil {
		if errors.Is(err, errInvalid) || errors.Is(err, errStore) {
			return nil, err
		}
		return nil, s.store(err)
	}
	if invalid {
		return nil, errInvalid
	}
	return codes, nil
}

// VerifyTOTP completes sign-in with a typ=2fa token and a TOTP code or an unused backup code.
func (s *Service) VerifyTOTP(ctx context.Context, rawToken, code string) (Result, error) {
	parsed, err := s.tokens.ParseChallenge(rawToken)
	if err != nil {
		return Result{}, errUnauthorized
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return Result{}, errInvalid
	}
	now := s.nowUTC()
	var issued Result
	invalid := false
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		user, err := s.takeUser(tx, parsed.UserID)
		if errors.Is(err, errUnauthorized) {
			return errUnauthorized
		}
		if err != nil {
			return err
		}
		row, err := lockFactor(tx, user.ID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errInvalid
		}
		if err != nil {
			return err
		}
		if !row.Verified {
			return errInvalid
		}
		if !user.TwoFactorEnabled {
			if err := tx.Model(&model.User{}).Where("id = ?", user.ID).Updates(map[string]any{
				"two_factor_enabled": true,
				"updated_at":         now,
			}).Error; err != nil {
				return err
			}
			user.TwoFactorEnabled = true
		}
		if step, ok := acceptTOTP(code, row.Secret, row.LastUsedStep, now); ok {
			if err := tx.Model(&model.TwoFactor{}).Where("id = ?", row.ID).Update("last_used_step", step).Error; err != nil {
				return err
			}
			issued, err = s.issuePair(tx, user, uuid.Nil, now)
			return err
		}
		idx, hashes, ok := matchBackup(row.BackupCodes, code)
		if !ok {
			if err := bumpFactorFailures(tx, row.ID); err != nil {
				return err
			}
			invalid = true
			return nil
		}
		remaining := make([]string, 0, len(hashes)-1)
		remaining = append(remaining, hashes[:idx]...)
		remaining = append(remaining, hashes[idx+1:]...)
		body, err := json.Marshal(remaining)
		if err != nil {
			return errStore
		}
		stored := string(body)
		if err := tx.Model(&model.TwoFactor{}).Where("id = ?", row.ID).Update("backup_codes", stored).Error; err != nil {
			return err
		}
		issued, err = s.issuePair(tx, user, uuid.Nil, now)
		return err
	})
	if err != nil {
		if errors.Is(err, errInvalid) || errors.Is(err, errUnauthorized) || errors.Is(err, errStore) {
			return Result{}, err
		}
		return Result{}, s.store(err)
	}
	if invalid {
		return Result{}, errInvalid
	}
	return issued, nil
}

// DisableTOTP turns two-factor off after a current TOTP code. Backup codes are not accepted.
func (s *Service) DisableTOTP(ctx context.Context, userID uuid.UUID, code string) error {
	if err := s.guardFactor(s.db.WithContext(ctx), userID); err != nil {
		return err
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return errInvalid
	}
	invalid := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := lockFactor(tx, userID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errInvalid
		}
		if err != nil {
			return err
		}
		if _, ok := acceptTOTP(code, row.Secret, row.LastUsedStep, s.nowUTC()); !row.Verified || !ok {
			if row.Verified {
				if err := bumpFactorFailures(tx, row.ID); err != nil {
					return err
				}
			}
			invalid = true
			return nil
		}
		if err := tx.Where("user_id = ?", userID).Delete(&model.TwoFactor{}).Error; err != nil {
			return err
		}
		return tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"two_factor_enabled": false,
			"updated_at":         s.nowUTC(),
		}).Error
	})
	if err != nil {
		if errors.Is(err, errInvalid) {
			return err
		}
		return s.store(err)
	}
	if invalid {
		return errInvalid
	}
	return nil
}

// RegenerateBackupCodes replaces the hashed codes and returns the new set once.
// A caller without verified TOTP is unauthorized.
func (s *Service) RegenerateBackupCodes(ctx context.Context, userID uuid.UUID) ([]string, error) {
	if err := s.guardFactor(s.db.WithContext(ctx), userID); err != nil {
		return nil, err
	}
	var codes []string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := lockFactor(tx, userID)
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && !row.Verified) {
			return errUnauthorized
		}
		if err != nil {
			return err
		}
		plain, stored, err := newBackupCodes()
		if err != nil {
			return errStore
		}
		if err := tx.Model(&model.TwoFactor{}).Where("id = ?", row.ID).Update("backup_codes", stored).Error; err != nil {
			return err
		}
		codes = plain
		return nil
	})
	if err != nil {
		if errors.Is(err, errUnauthorized) || errors.Is(err, errStore) {
			return nil, err
		}
		return nil, s.store(err)
	}
	return codes, nil
}

// revokeOtherSessions revokes every refresh family of the account except the
// one keepRefresh belongs to. An absent or foreign token keeps nothing.
func (s *Service) revokeOtherSessions(tx *gorm.DB, userID uuid.UUID, keepRefresh string) error {
	now := s.nowUTC()
	if parsed, err := s.tokens.ParseRefresh(keepRefresh); err == nil && parsed.UserID == userID {
		var row model.RefreshToken
		if tx.Where("jti_hash = ? AND user_id = ? AND revoked_at IS NULL", hashSecret(parsed.JTI), userID).Take(&row).Error == nil {
			return tx.Model(&model.RefreshToken{}).
				Where("user_id = ? AND revoked_at IS NULL AND family_id <> ?", userID, row.FamilyID).
				Update("revoked_at", now).Error
		}
	}
	return revokeUserTokens(tx, userID, now)
}

// ChallengeUser names the account a typ=2fa challenge token belongs to, so
// attempts can be counted per account before the code is checked.
func (s *Service) ChallengeUser(raw string) (uuid.UUID, bool) {
	parsed, err := s.tokens.ParseChallenge(raw)
	if err != nil || parsed.UserID == uuid.Nil {
		return uuid.Nil, false
	}
	return parsed.UserID, true
}

func bumpFactorFailures(tx *gorm.DB, id uuid.UUID) error {
	return tx.Model(&model.TwoFactor{}).Where("id = ?", id).
		Update("failed_verification_count", gorm.Expr("failed_verification_count + 1")).Error
}

// totpPeriod is the TOTP step length in seconds.
const totpPeriod = 30

// acceptTOTP checks a code against the step before, at, and after now (the
// usual one-step clock skew), skipping any step at or before lastStep, so an
// accepted code cannot be used again. It returns the matching step.
func acceptTOTP(code, secret string, lastStep int64, now time.Time) (int64, bool) {
	if len(code) != 6 {
		return 0, false
	}
	current := now.Unix() / totpPeriod
	for _, step := range []int64{current - 1, current, current + 1} {
		if step <= lastStep {
			continue
		}
		want, err := totp.GenerateCodeCustom(secret, time.Unix(step*totpPeriod, 0).UTC(), totp.ValidateOpts{
			Period: totpPeriod, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
		})
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}
