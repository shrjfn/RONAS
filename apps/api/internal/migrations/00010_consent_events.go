package migrations

import (
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// addConsentEvents adds the append-only consent record.
func addConsentEvents(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&model.ConsentEvent{}); err != nil {
		return wrap("consent events table", err)
	}
	if err := addForeignKey(tx, foreignKey{"consent_events", "user_id", "user", cascade}); err != nil {
		return wrap("consent fk", err)
	}
	for _, c := range []check{
		oneOf("consent_events", "kind", "terms", "age_18", "health_data"),
		oneOf("consent_events", "action", "granted", "withdrawn"),
	} {
		if err := addConstraint(tx, c.table, c.name, "CHECK ("+c.expr+")"); err != nil {
			return wrap("consent check "+c.name, err)
		}
	}
	return nil
}
