package migrations

import (
	"fmt"
	"gorm.io/gorm"
)

// enforceCleanCancellationConstraints dynamically drops ANY existing check constraints
// on bookings for status, payment_status, and payout_state, and re-creates the canonical
// constraints to guarantee that admin cancellations and refunds succeed without 500 errors.
func enforceCleanCancellationConstraints(tx *gorm.DB) error {
	// Dynamically query pg_constraint to find any constraint on table bookings
	// whose definition touches status or payout_state, and drop it.
	var names []string
	_ = tx.Raw(`
		SELECT conname FROM pg_constraint
		WHERE conrelid = 'bookings'::regclass
		  AND contype = 'c'
		  AND (pg_get_constraintdef(oid) LIKE '%status%' OR pg_get_constraintdef(oid) LIKE '%payout_state%')
	`).Scan(&names).Error

	for _, n := range names {
		_ = tx.Exec(fmt.Sprintf("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS %s", ident(n))).Error
	}

	// Also drop any hardcoded candidate names defensively
	_ = tx.Exec("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS bookings_status_ck").Error
	_ = tx.Exec("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS bookings_status_check").Error
	_ = tx.Exec("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS chk_bookings_status").Error
	_ = tx.Exec("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS bookings_payment_status_ck").Error
	_ = tx.Exec("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS bookings_payment_status_check").Error
	_ = tx.Exec("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS chk_bookings_payment_status").Error
	_ = tx.Exec("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS bookings_payout_state_ck").Error
	_ = tx.Exec("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS bookings_payout_state_check").Error
	_ = tx.Exec("ALTER TABLE bookings DROP CONSTRAINT IF EXISTS chk_bookings_payout_state").Error

	const statusDef = "CHECK (status IN ('pending', 'confirmed', 'completed', 'cancelled_by_client', 'cancelled_by_therapist', 'cancelled_by_admin'))"
	if err := addConstraint(tx, "bookings", "bookings_status_check", statusDef); err != nil {
		return wrap("enforce bookings status check", err)
	}

	const payDef = "CHECK (payment_status IN ('unpaid', 'paid', 'covered', 'refunded'))"
	if err := addConstraint(tx, "bookings", "bookings_payment_status_check", payDef); err != nil {
		return wrap("enforce bookings payment status check", err)
	}

	const payoutDef = "CHECK (payout_state IN ('none', 'owed', 'paid'))"
	if err := addConstraint(tx, "bookings", "bookings_payout_state_check", payoutDef); err != nil {
		return wrap("enforce bookings payout state check", err)
	}

	// Ensure all legacy seeded therapist rates match the canonical single session plan rate ($50 / 5000 cents)
	if err := tx.Exec("UPDATE therapist_profiles SET session_price_cents = 5000 WHERE session_price_cents IN (5500, 4800, 3900, 6000)").Error; err != nil {
		return wrap("align legacy therapist session prices", err)
	}

	return nil
}
