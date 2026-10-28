package migrations

import (
	"fmt"

	"gorm.io/gorm"
)

type comment struct {
	table  string
	column string
	text   string
}

const localDate = "Therapist-local calendar date, not a UTC day"

var comments = []comment{
	{"time_off", "start_date", localDate},
	{"time_off", "end_date", localDate},
	{"busy_blocks", "date", localDate},
}

// addComments sets column comments. COMMENT ON replaces the previous text, so
// running it again changes nothing.
func addComments(tx *gorm.DB) error {
	for _, c := range comments {
		sql := fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s", ident(c.table), ident(c.column), literal(c.text))
		if err := tx.Exec(sql).Error; err != nil {
			return fmt.Errorf("%s.%s: %w", c.table, c.column, err)
		}
	}
	return nil
}
