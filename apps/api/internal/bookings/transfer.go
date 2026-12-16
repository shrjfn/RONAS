package bookings

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// Bank transfer confirms a session before any money arrives, so it has limits
// (docs/security/2026-12-source-review.md, D-01):
//
//   - a client holds at most MaxUnpaidTransfers upcoming unpaid sessions;
//   - a session paid by transfer starts at least TransferLeadTime ahead, so the
//     client has a day to pay before the deadline;
//   - a session still unpaid TransferReleaseBefore its start is released
//     (payments.SweepUnpaidTransfers), and an unpaid one never opens its room.
const (
	MaxUnpaidTransfers    = 2
	TransferLeadTime      = 72 * time.Hour
	TransferReleaseBefore = 48 * time.Hour
)

// UnpaidTransfers counts the client's upcoming sessions confirmed by bank
// transfer whose money has not arrived.
func UnpaidTransfers(ctx context.Context, db *gorm.DB, clientID uuid.UUID, now time.Time) (int, error) {
	var n int64
	err := db.WithContext(ctx).Model(&model.Booking{}).
		Where("client_id = ? AND payment_provider = ? AND payment_status = ? AND status = ? AND starts_at > ?",
			clientID, billing.GatewayManual, "unpaid", statusConfirmed, now).
		Count(&n).Error
	return int(n), err
}

// TransferPayBy is when a transfer for a session starting at startsAt must
// have arrived.
func TransferPayBy(startsAt time.Time) time.Time { return startsAt.Add(-TransferReleaseBefore) }

// noChargeExtra is what a gateway that confirms without a charge records: the
// manual path names itself so its limits can find it, and the dev path counts
// as paid so a laptop can join its own sessions.
func noChargeExtra(gateway string) map[string]any {
	switch gateway {
	case billing.GatewayManual:
		return map[string]any{"payment_provider": billing.GatewayManual}
	case billing.GatewayDev:
		return map[string]any{"payment_status": "paid"}
	}
	return nil
}
