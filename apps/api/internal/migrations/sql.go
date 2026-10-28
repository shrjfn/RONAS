package migrations

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// ident quotes a table or column name. "user" and "key" are reserved words.
func ident(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// literal quotes a string constant for a CHECK expression or a comment.
func literal(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

// constraintExists reports whether the table already has a constraint with this name.
func constraintExists(tx *gorm.DB, table, name string) (bool, error) {
	var n int64
	err := tx.Raw(
		"SELECT count(*) FROM pg_constraint WHERE conname = ? AND conrelid = to_regclass(?)",
		name, ident(table),
	).Scan(&n).Error
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// addConstraint adds a named constraint unless the table already has it.
func addConstraint(tx *gorm.DB, table, name, definition string) error {
	exists, err := constraintExists(tx, table, name)
	if err != nil {
		return fmt.Errorf("%s.%s: %w", table, name, err)
	}
	if exists {
		return nil
	}
	sql := fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s %s", ident(table), ident(name), definition)
	if err := tx.Exec(sql).Error; err != nil {
		return fmt.Errorf("%s.%s: %w", table, name, err)
	}
	return nil
}

// replaceConstraint drops the named constraint if it exists and adds the new
// definition. Use it when a migration changes a CHECK that an earlier one made.
func replaceConstraint(tx *gorm.DB, table, name, definition string) error {
	drop := fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT IF EXISTS %s", ident(table), ident(name))
	if err := tx.Exec(drop).Error; err != nil {
		return fmt.Errorf("%s.%s: %w", table, name, err)
	}
	return addConstraint(tx, table, name, definition)
}

// wrap names the part of a migration that failed.
func wrap(part string, err error) error {
	return fmt.Errorf("%s: %w", part, err)
}
