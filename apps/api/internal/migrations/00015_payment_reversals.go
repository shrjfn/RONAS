package migrations

import "gorm.io/gorm"

// addPaymentReversals widens two booking states for money the provider moves
// back outside the app (docs/security/2026-12-source-review.md, D-03):
// payment_status gains disputed (a chargeback is open) and payout_state gains
// held (the therapist's owed share waits for the dispute). A changed CHECK is a
// new migration: the old constraint is dropped and the wider one added.
func addPaymentReversals(tx *gorm.DB) error {
	for _, c := range []struct{ name, def string }{
		{"bookings_payment_status_check", "CHECK (payment_status IN ('unpaid', 'paid', 'covered', 'refunded', 'disputed'))"},
		{"bookings_payout_state_check", "CHECK (payout_state IN ('none', 'owed', 'paid', 'held'))"},
	} {
		if err := tx.Exec("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS " + ident(c.name)).Error; err != nil {
			return wrap("drop "+c.name, err)
		}
		if err := addConstraint(tx, "bookings", c.name, c.def); err != nil {
			return wrap("add "+c.name, err)
		}
	}
	return nil
}
