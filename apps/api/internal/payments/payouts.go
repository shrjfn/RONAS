package payments

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

var _ billing.PayoutService = (*Service)(nil)

// fundedByPayPal says whether the money behind a booking arrived in PayPal. A
// PayPal charge, a PayPal plan, and a PayPal package all count. Anything else,
// including a session a gift code paid for outright, is Stripe-side money.
func (s *Service) fundedByPayPal(ctx context.Context, b model.Booking) (bool, error) {
	if b.PaymentProvider == billing.GatewayPayPal {
		return true, nil
	}
	if b.SubscriptionID != nil {
		var sub model.Subscription
		if err := s.db.WithContext(ctx).Select("id", "provider").Where("id = ?", *b.SubscriptionID).Take(&sub).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return false, nil
			}
			return false, err
		}
		return sub.Provider == billing.GatewayPayPal, nil
	}
	if b.PackageID != nil {
		var n int64
		if err := s.db.WithContext(ctx).Model(&model.SessionPackage{}).
			Where("id = ? AND paypal_order_id IS NOT NULL", *b.PackageID).Count(&n).Error; err != nil {
			return false, err
		}
		return n > 0, nil
	}
	return false, nil
}

// PayCovered pays a therapist for a session a prepaid credit or a gift code
// covered. Prepaid money lands on the platform balance up front, so the share
// moves per delivered booking.
//
// A Stripe-funded share goes out as a Connect transfer, once: a booking that
// already holds a transfer is skipped, and the transfer carries an idempotency
// key. If the therapist has not finished onboarding the share stays owed and is
// sent when account.updated reports payouts enabled.
//
// A PayPal-funded share is only recorded as owed. Stripe Connect never moves
// PayPal money, and no PayPal payout rail exists yet.
//
// It never fails the booking and logs nothing that identifies it.
func (s *Service) PayCovered(ctx context.Context, bookingID string) {
	id, err := uuid.Parse(bookingID)
	if err != nil {
		return
	}
	var b model.Booking
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&b).Error; err != nil {
		return
	}
	if b.StripeTransferID != nil || b.PayoutState != "none" || b.TherapistPayoutCents <= 0 {
		return
	}
	paypal, err := s.fundedByPayPal(ctx, b)
	if err != nil {
		_ = s.store("payout_funding", err)
		return
	}
	if paypal {
		if err := s.db.WithContext(ctx).Model(&model.Booking{}).Where("id = ? AND payout_state = ?", id, "none").
			Updates(map[string]any{"payout_state": "owed", "updated_at": s.now()}).Error; err != nil {
			_ = s.store("payout_owed", err)
		}
		return
	}
	gw, ok := s.registry.Get(billing.GatewayStripe)
	connect, isConnect := gw.(billing.ConnectGateway)
	if !ok || !isConnect || !gw.Enabled(ctx) {
		return
	}
	var t model.TherapistProfile
	if err := s.db.WithContext(ctx).Select("id", "payouts_enabled", "stripe_account_id").Where("id = ?", b.TherapistID).Take(&t).Error; err != nil {
		return
	}
	if !t.PayoutsEnabled || t.StripeAccountID == nil {
		return
	}
	s.transfer(ctx, connect, b, *t.StripeAccountID)
}

func (s *Service) transfer(ctx context.Context, connect billing.ConnectGateway, b model.Booking, account string) {
	ref, err := connect.Transfer(ctx, billing.TransferRequest{
		BookingID: b.ID.String(), AccountID: account, AmountCents: int64(b.TherapistPayoutCents), Currency: b.Currency,
	})
	if err != nil {
		// Left owed; the next account.updated retries. Nothing identifying is logged.
		s.log.Warn("payments", slog.String("code", "payout_transfer"))
		return
	}
	if err := s.db.WithContext(ctx).Model(&model.Booking{}).Where("id = ? AND stripe_transfer_id IS NULL", b.ID).
		Updates(map[string]any{"stripe_transfer_id": ref, "updated_at": s.now()}).Error; err != nil {
		_ = s.store("payout_store", err)
	}
}

// settleOwedPayouts sends the shares a therapist earned before Connect
// onboarding finished. Covered and gift-paid bookings are always owed by
// transfer; a card-paid one only if it was charged without a destination.
// PayPal-funded bookings are excluded: their share is owed, not transferable here.
func (s *Service) settleOwedPayouts(ctx context.Context, account string) {
	var t model.TherapistProfile
	if err := s.db.WithContext(ctx).Where("stripe_account_id = ?", account).Take(&t).Error; err != nil {
		return
	}
	gw, ok := s.registry.Get(billing.GatewayStripe)
	connect, isConnect := gw.(billing.ConnectGateway)
	if !ok || !isConnect {
		return
	}
	var owed []model.Booking
	if err := s.db.WithContext(ctx).
		Where("therapist_id = ? AND status IN ? AND payment_status IN ? AND stripe_transfer_id IS NULL AND payout_state = ? AND payment_provider <> ? AND therapist_payout_cents > 0",
			t.ID, []string{"confirmed", "completed"}, []string{"paid", "covered"}, "none", billing.GatewayPayPal).
		Find(&owed).Error; err != nil {
		_ = s.store("owed_list", err)
		return
	}
	for _, b := range owed {
		if paypal, err := s.fundedByPayPal(ctx, b); err != nil || paypal {
			continue
		}
		// A session a gift paid for outright had no charge of its own. A card-paid
		// one is checked: a destination charge already paid the therapist.
		if b.PaymentStatus == "paid" && b.GiftCreditCents < b.PriceCents {
			ref := billing.PaymentRef(b.PaymentProvider, b.StripePaymentIntentID, b.PayPalCaptureID)
			if ref == "" {
				continue
			}
			destination, err := connect.DestinationCharge(ctx, ref)
			if err != nil || destination {
				continue
			}
		}
		s.transfer(ctx, connect, b, account)
	}
}
