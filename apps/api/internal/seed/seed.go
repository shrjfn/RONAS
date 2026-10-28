// Package seed inserts the dev therapists, the admin, and the default gateway row.
// A second run does not insert duplicate users. It does not log profile text.
package seed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/password"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const (
	credentialProvider = "credential"
	adminName          = "RONAS Admin"
	minPasswordLen     = 8
)

// Sentinel errors for the seed command. They contain no email address or password.
var (
	ErrAdminUnset         = errors.New("seed admin email and password are required")
	ErrAdminEmailInvalid  = errors.New("seed admin email is invalid")
	ErrAdminPasswordShort = errors.New("seed admin password must be at least 8 characters")
	ErrAdminEmailConflict = errors.New("seed admin email matches a seeded therapist")
)

// Result counts rows this run inserted. It is safe to log.
type Result struct {
	UsersInserted        int
	AvailabilityInserted int
	SettingsInserted     int
}

type gatewaySetting struct {
	key   string
	value string
}

// Default gateway row plus the enabled flags from the roadmap.
// Values are non-secret JSON. No secret key is written.
var gatewaySettings = []gatewaySetting{
	{key: "gateways.stripe.enabled", value: "true"},
	{key: "gateways.paypal.enabled", value: "false"},
	{key: "gateways.manual.enabled", value: "true"},
	{key: "gateways.default", value: `"stripe"`},
}

// Run inserts seed data. adminEmail and adminPassword come from the environment.
// The therapist password is DevTherapistPassword.
func Run(ctx context.Context, gdb *gorm.DB, adminEmail, adminPassword string) (Result, error) {
	adminEmail = strings.TrimSpace(adminEmail)
	if adminEmail == "" || adminPassword == "" {
		return Result{}, ErrAdminUnset
	}
	if !strings.Contains(adminEmail, "@") || strings.ContainsAny(adminEmail, " \t") {
		return Result{}, ErrAdminEmailInvalid
	}
	if utf8.RuneCountInString(adminPassword) < minPasswordLen {
		return Result{}, ErrAdminPasswordShort
	}
	for _, th := range therapists {
		if strings.EqualFold(th.Email, adminEmail) {
			return Result{}, ErrAdminEmailConflict
		}
	}
	if gdb == nil {
		return Result{}, errors.New("seed database is required")
	}
	for _, setting := range gatewaySettings {
		if !json.Valid([]byte(setting.value)) {
			return Result{}, fmt.Errorf("seed setting %s is not json", setting.key)
		}
	}

	var result Result
	err := gdb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var usersBefore, availabilityBefore, settingsBefore int64
		if err := tx.Model(&model.User{}).Count(&usersBefore).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Availability{}).Count(&availabilityBefore).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.SystemSetting{}).Count(&settingsBefore).Error; err != nil {
			return err
		}

		now := time.Now().UTC()
		for _, th := range therapists {
			if err := upsertTherapist(tx, th, now); err != nil {
				return err
			}
		}
		if err := upsertAdmin(tx, adminEmail, adminPassword, now); err != nil {
			return err
		}
		if err := upsertSettings(tx, now); err != nil {
			return err
		}

		var usersAfter, availabilityAfter, settingsAfter int64
		if err := tx.Model(&model.User{}).Count(&usersAfter).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Availability{}).Count(&availabilityAfter).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.SystemSetting{}).Count(&settingsAfter).Error; err != nil {
			return err
		}
		result = Result{
			UsersInserted:        int(usersAfter - usersBefore),
			AvailabilityInserted: int(availabilityAfter - availabilityBefore),
			SettingsInserted:     int(settingsAfter - settingsBefore),
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func upsertTherapist(tx *gorm.DB, th therapist, now time.Time) error {
	var user model.User
	err := tx.Where("email = ?", th.Email).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		user = model.User{
			ID:               uuid.New(),
			Name:             th.Name,
			Email:            th.Email,
			EmailVerified:    true,
			Role:             "therapist",
			TwoFactorEnabled: false,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if err := tx.Create(&user).Error; err != nil {
			return fmt.Errorf("seed therapist user: %w", err)
		}
		if err := createCredential(tx, user.ID, DevTherapistPassword, now); err != nil {
			return err
		}
		if err := createTherapistProfile(tx, user.ID, th, now); err != nil {
			return err
		}
	} else if err != nil {
		return fmt.Errorf("seed therapist lookup: %w", err)
	} else {
		if err := tx.Model(&model.TherapistProfile{}).Where("user_id = ?", user.ID).Updates(map[string]any{
			"name_fa":     th.NameFa,
			"headline_fa": th.HeadlineFa,
			"bio_fa":      th.BioFa,
		}).Error; err != nil {
			return fmt.Errorf("seed therapist profile: %w", err)
		}
	}

	var profile model.TherapistProfile
	if err := tx.Where("user_id = ?", user.ID).Take(&profile).Error; err != nil {
		return fmt.Errorf("seed therapist profile lookup: %w", err)
	}
	return ensureAvailability(tx, profile.ID)
}

func createCredential(tx *gorm.DB, userID uuid.UUID, plain string, now time.Time) error {
	var existing model.Account
	err := tx.Where("user_id = ? AND provider_id = ?", userID, credentialProvider).Take(&existing).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("seed account lookup: %w", err)
	}
	hash, err := password.Hash(plain)
	if err != nil {
		return err
	}
	account := model.Account{
		ID:         uuid.New(),
		AccountID:  userID.String(),
		ProviderID: credentialProvider,
		UserID:     userID,
		Password:   &hash,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := tx.Create(&account).Error; err != nil {
		return fmt.Errorf("seed account: %w", err)
	}
	return nil
}

func createTherapistProfile(tx *gorm.DB, userID uuid.UUID, th therapist, now time.Time) error {
	specialties, err := json.Marshal(th.Specialties)
	if err != nil {
		return err
	}
	dialects, err := json.Marshal(th.Dialects)
	if err != nil {
		return err
	}
	license := "SEED-" + userID.String()[:8]
	profile := model.TherapistProfile{
		ID:                      uuid.New(),
		UserID:                  userID,
		Headline:                ptr(th.Headline),
		Bio:                     ptr(th.Bio),
		NameFa:                  ptr(th.NameFa),
		HeadlineFa:              ptr(th.HeadlineFa),
		BioFa:                   ptr(th.BioFa),
		Specialties:             datatypes.JSON(specialties),
		Dialects:                datatypes.JSON(dialects),
		LicenseCountry:          ptr(th.LicenseCountry),
		LicenseRegion:           ptr(th.LicenseRegion),
		LicenseNumber:           &license,
		SessionPriceCents:       th.SessionPriceCents,
		Currency:                "USD",
		Timezone:                th.Timezone,
		PayoutsEnabled:          false,
		VettingStatus:           "approved",
		VettingCredentials:      "passed",
		VettingCulturalReview:   "passed",
		VettingTrialSessions:    "passed",
		CancellationWindowHours: 24,
		CreatedAt:               now,
		UpdatedAt:               now,
	}
	if err := tx.Create(&profile).Error; err != nil {
		return fmt.Errorf("seed therapist profile: %w", err)
	}
	return nil
}

func ensureAvailability(tx *gorm.DB, therapistID uuid.UUID) error {
	var n int64
	if err := tx.Model(&model.Availability{}).Where("therapist_id = ?", therapistID).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	rows := make([]model.Availability, 0, 10)
	for weekday := int32(1); weekday <= 5; weekday++ {
		rows = append(rows,
			model.Availability{ID: uuid.New(), TherapistID: therapistID, Weekday: weekday, StartMinute: 540, EndMinute: 780},
			model.Availability{ID: uuid.New(), TherapistID: therapistID, Weekday: weekday, StartMinute: 900, EndMinute: 1080},
		)
	}
	if err := tx.Create(&rows).Error; err != nil {
		return fmt.Errorf("seed availability: %w", err)
	}
	return nil
}

func upsertAdmin(tx *gorm.DB, email, plain string, now time.Time) error {
	var user model.User
	err := tx.Where("email = ?", email).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		user = model.User{
			ID:               uuid.New(),
			Name:             adminName,
			Email:            email,
			EmailVerified:    true,
			Role:             "admin",
			TwoFactorEnabled: false,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if err := tx.Create(&user).Error; err != nil {
			return fmt.Errorf("seed admin user: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("seed admin lookup: %w", err)
	}
	return createCredential(tx, user.ID, plain, now)
}

func upsertSettings(tx *gorm.DB, now time.Time) error {
	for _, setting := range gatewaySettings {
		if err := tx.Exec(`
INSERT INTO system_settings ("key", value_json, value_encrypted, updated_at, updated_by)
VALUES (?, CAST(? AS jsonb), NULL, ?, NULL)
ON CONFLICT ("key") DO NOTHING`,
			setting.key, setting.value, now).Error; err != nil {
			return fmt.Errorf("seed setting: %w", err)
		}
	}
	return nil
}

func ptr(s string) *string { return &s }
