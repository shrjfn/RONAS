package migrations

import (
	"gorm.io/gorm"
)

// addAdminCancelledBookingStatus updates the bookings status CHECK constraint
// to allow 'cancelled_by_admin'.
func addAdminCancelledBookingStatus(tx *gorm.DB) error {
	const definition = "CHECK (status IN ('pending', 'confirmed', 'completed', 'cancelled_by_client', 'cancelled_by_therapist', 'cancelled_by_admin'))"
	if err := replaceConstraint(tx, "bookings", "bookings_status_ck", definition); err != nil {
		return wrap("bookings status check", err)
	}
	return nil
}
