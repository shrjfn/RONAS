package migrations

import (
	"gorm.io/gorm"
)

// fixCancellationConstraints ensures bookings status, payment_status, and payout_state
// constraints properly allow admin cancellation and refunds on existing databases.
func fixCancellationConstraints(tx *gorm.DB) error {
	const statusDef = "CHECK (status IN ('pending', 'confirmed', 'completed', 'cancelled_by_client', 'cancelled_by_therapist', 'cancelled_by_admin'))"
	_ = tx.Exec("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS bookings_status_ck").Error
	if err := replaceConstraint(tx, "bookings", "bookings_status_check", statusDef); err != nil {
		return wrap("fix bookings status check", err)
	}

	const payDef = "CHECK (payment_status IN ('unpaid', 'paid', 'covered', 'refunded'))"
	if err := replaceConstraint(tx, "bookings", "bookings_payment_status_check", payDef); err != nil {
		return wrap("fix bookings payment status check", err)
	}

	const payoutDef = "CHECK (payout_state IN ('none', 'owed', 'paid'))"
	if err := replaceConstraint(tx, "bookings", "bookings_payout_state_check", payoutDef); err != nil {
		return wrap("fix bookings payout state check", err)
	}

	// Align existing seeded therapist profiles to centralized single session rate ($50 / 5000 cents)
	if err := tx.Exec("UPDATE therapist_profiles SET session_price_cents = 5000 WHERE session_price_cents IN (5500, 4800, 3900, 6000)").Error; err != nil {
		return wrap("align therapist session prices", err)
	}

	return nil
}
