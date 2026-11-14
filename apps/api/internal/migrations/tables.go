package migrations

import (
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// syncSchema brings every table to the shape the models describe: tables,
// columns, defaults, and indexes from AutoMigrate, then foreign keys, CHECK
// constraints, and comments. The models declare no GORM relations, so GORM adds
// no foreign keys itself; addForeignKeys owns them.
func syncSchema(tx *gorm.DB) error {
	if err := tx.AutoMigrate(model.All()...); err != nil {
		return err
	}
	for _, step := range []struct {
		name string
		run  func(*gorm.DB) error
	}{
		{"foreign keys", addForeignKeys},
		{"check constraints", addChecks},
		{"column comments", addComments},
		{"pricing plans seed", seedDefaultPricingPlans},
	} {
		if err := step.run(tx); err != nil {
			return wrap(step.name, err)
		}
	}
	return nil
}
