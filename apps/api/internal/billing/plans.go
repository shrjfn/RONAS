package billing

import (
	"context"
	"encoding/json"
	"time"

	"github.com/ronas/api/internal/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PlanStore keeps the PayPal product and plan ids in system_settings, so a
// restart does not create them again. The keys are internal: the admin settings
// screen lists a closed set of keys and never shows these.
type PlanStore struct{ DB *gorm.DB }

// Get returns the stored id, or "" when the key is unknown.
func (p PlanStore) Get(ctx context.Context, key string) (string, error) {
	v, _, err := DBSettings{DB: p.DB}.String(ctx, key)
	return v, err
}

// Put stores the id unless the key already has one, and returns the stored value.
func (p PlanStore) Put(ctx context.Context, key, value string) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	err = p.DB.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoNothing: true}).
		Create(&model.SystemSetting{Key: key, ValueJSON: datatypes.JSON(raw), UpdatedAt: time.Now().UTC()}).Error
	if err != nil {
		return "", err
	}
	return p.Get(ctx, key)
}
