package payments

import (
	"context"
	"errors"
	"github.com/ronas/api/internal/bookings"
	"github.com/ronas/api/internal/pricing"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// AutoResult is what an activation attempt did.
type AutoResult string

// Activation outcomes.
const (
	AutoActivated       AutoResult = "activated"
	AutoNotEligible     AutoResult = "not_eligible"
	AutoNoCustomer      AutoResult = "no_customer"
	AutoNoPaymentMethod AutoResult = "no_payment_method"
	AutoNotConfigured   AutoResult = "not_configured"
	AutoFailed          AutoResult = "failed"
)

// SetAutoRenew records the client's own switch for "continue as a monthly plan
// once my package is delivered". Turning it on is the consent that lets the
// step-up charge happen at all. Switching on when the client is already past the
// threshold activates the plan at once. It reports whether that happened.
func (s *Service) SetAutoRenew(ctx context.Context, userID uuid.UUID, enabled bool) (bool, error) {
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return false, err
	}
	if err := s.db.WithContext(ctx).Model(&model.ClientProfile{}).Where("id = ?", client.ID).
		Updates(map[string]any{"auto_renew_opt_in": enabled, "updated_at": s.now()}).Error; err != nil {
		return false, s.store("auto_renew_save", err)
	}
	if !enabled {
		return false, nil
	}
	res, err := s.MaybeActivateAuto(ctx, client.ID, s.now())
	if err != nil {
		return false, err
	}
	return res == AutoActivated, nil
}

// MaybeActivateAuto starts the monthly plan for one client when the rules allow
// it. It is safe to call repeatedly: every precondition is re-checked here.
//
// Two invariants hold. Consent comes first: auto_renew_opt_in is a hard gate, and
// a threshold alone never starts a recurring charge. And it happens at most once:
// auto_subscription_activated_at is claimed with a conditional update before the
// provider is called, so overlapping passes cannot create two plans, and the claim
// is released if the provider fails. The plan row itself is written by the webhook.
func (s *Service) MaybeActivateAuto(ctx context.Context, clientID uuid.UUID, now time.Time) (AutoResult, error) {
	gw, ok := s.registry.Get(billing.GatewayStripe)
	off, isOff := gw.(billing.OffSessionGateway)
	if !ok || !isOff || !gw.Enabled(ctx) {
		return AutoNotConfigured, nil
	}
	var client model.ClientProfile
	if err := s.db.WithContext(ctx).Where("id = ?", clientID).Take(&client).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return AutoNotEligible, nil
		}
		return AutoFailed, s.store("auto_client", err)
	}
	delivered, err := s.deliveredSessions(ctx, clientID, now)
	if err != nil {
		return AutoFailed, err
	}
	pkgs, err := s.packageCredits(ctx, clientID, now)
	if err != nil {
		return AutoFailed, err
	}
	sub, err := s.clientSubscription(ctx, clientID)
	if err != nil {
		return AutoFailed, err
	}
	if !payments.IsAutoSubscriptionEligible(payments.AutoSubscriptionInput{
		DeliveredSessions: delivered, OptedIn: client.AutoRenewOptIn, HasSubscription: sub != nil,
		PrepaidRemaining: pkgs.Remaining, AlreadyActivated: client.AutoSubscriptionActivatedAt != nil,
	}) {
		return AutoNotEligible, nil
	}
	if client.StripeCustomerID == nil {
		return AutoNoCustomer, nil
	}
	carePlan := s.ActiveCarePlan(ctx)
	price, err := pricing.Tiers(ctx, s.db).Apply(int64(carePlan.PriceCents), client.BudgetTier)
	if err != nil {
		return AutoFailed, s.store("auto_price", err)
	}
	var stripePriceID string
	if client.BudgetTier == "standard" && carePlan.StripePriceID != nil {
		stripePriceID = *carePlan.StripePriceID
	}
	// Claim the one activation before charging. A concurrent pass that loses the
	// race updates zero rows and stops here.
	claim := s.db.WithContext(ctx).Model(&model.ClientProfile{}).
		Where("id = ? AND auto_subscription_activated_at IS NULL", clientID).
		Updates(map[string]any{"auto_subscription_activated_at": now, "updated_at": now})
	if claim.Error != nil {
		return AutoFailed, s.store("auto_claim", claim.Error)
	}
	if claim.RowsAffected == 0 {
		return AutoNotEligible, nil
	}
	err = off.ActivateOffSession(ctx, billing.ActivateRequest{
		ClientID: clientID.String(), CustomerID: *client.StripeCustomerID, PriceCents: price, PriceID: stripePriceID, Currency: carePlan.Currency,
	})
	if err == nil {
		return AutoActivated, nil
	}
	// Release the claim so a later attempt, or the client, can retry. Nothing
	// identifying is logged.
	if rerr := s.db.WithContext(context.WithoutCancel(ctx)).Model(&model.ClientProfile{}).Where("id = ?", clientID).
		Updates(map[string]any{"auto_subscription_activated_at": nil, "updated_at": s.now()}).Error; rerr != nil {
		return AutoFailed, s.store("auto_release", rerr)
	}
	if errors.Is(err, billing.ErrNoPaymentMethod) {
		return AutoNoPaymentMethod, nil
	}
	return AutoFailed, nil
}

// SweepResult is what one pass of the auto-subscription sweep did.
type SweepResult struct {
	Checked   int
	Activated int
}

// SweepAutoSubscriptions tries every opted-in client who has not been activated.
// The scheduler calls it after the reminder pass; the HTTP cron route arrives in
// phase 9.
func (s *Service) SweepAutoSubscriptions(ctx context.Context, now time.Time) (SweepResult, error) {
	gw, ok := s.registry.Get(billing.GatewayStripe)
	if !ok || !gw.Enabled(ctx) {
		return SweepResult{}, nil
	}
	var ids []uuid.UUID
	if err := s.db.WithContext(ctx).Model(&model.ClientProfile{}).
		Where("auto_renew_opt_in = ? AND auto_subscription_activated_at IS NULL", true).Pluck("id", &ids).Error; err != nil {
		return SweepResult{}, s.store("auto_candidates", err)
	}
	out := SweepResult{Checked: len(ids)}
	for _, id := range ids {
		res, err := s.MaybeActivateAuto(ctx, id, now)
		if err != nil {
			continue
		}
		if res == AutoActivated {
			out.Activated++
		}
	}
	return out, nil
}

// abandonedGrace is how long past the checkout hold a PayPal order is left alone.
// SweepUnpaidTransfers releases sessions confirmed by bank transfer whose
// money has not arrived bookings.TransferReleaseBefore their start: the slot
// goes back to the therapist, any gift credit held for it returns, and a
// package still waiting for the same transfer is cancelled. Staff who received
// a transfer late mark the session paid before this runs, or rebook it. It
// returns how many sessions were released.
func (s *Service) SweepUnpaidTransfers(ctx context.Context) (int, error) {
	now := s.now()
	var rows []model.Booking
	if err := s.db.WithContext(ctx).Select("id", "package_id").
		Where("payment_provider = ? AND payment_status = ? AND status = ? AND starts_at <= ?",
			billing.GatewayManual, "unpaid", "confirmed", now.Add(bookings.TransferReleaseBefore)).
		Find(&rows).Error; err != nil {
		return 0, s.store("unpaid_transfer_list", err)
	}
	released := 0
	for _, b := range rows {
		done := false
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			res := tx.Model(&model.Booking{}).
				Where("id = ? AND status = ? AND payment_status = ?", b.ID, "confirmed", "unpaid").
				Updates(map[string]any{"status": "cancelled_by_admin", "gift_credit_cents": 0, "updated_at": now})
			if res.Error != nil || res.RowsAffected == 0 {
				return res.Error
			}
			done = true
			if b.PackageID != nil {
				if err := tx.Model(&model.SessionPackage{}).Where("id = ? AND status = ?", *b.PackageID, "pending").
					Updates(map[string]any{"status": "cancelled", "updated_at": now}).Error; err != nil {
					return err
				}
			}
			return s.ledger.ReleaseIn(tx, b.ID)
		})
		if err != nil {
			return released, s.store("unpaid_transfer_release", err)
		}
		if done {
			released++
			s.calendar.Remove(ctx, b.ID)
		}
	}
	if released > 0 {
		s.log.Info("payments", slog.String("code", "unpaid_transfers_released"), slog.Int("count", released))
	}
	return released, nil
}

// PayPal sends no checkout-expired event, so unpaid holds are released by sweep.
const abandonedGrace = 5 * time.Minute

// SweepAbandonedHolds releases PayPal checkouts that were never paid: the
// booking slot, the gift credit held for it, the pending package, and the pending
// group seat. Stripe holds end with a checkout.session.expired webhook instead.
// It returns how many bookings were released.
func (s *Service) SweepAbandonedHolds(ctx context.Context, holdTTL time.Duration) (int, error) {
	now := s.now()
	cutoff := now.Add(-(holdTTL + abandonedGrace))
	var ids []uuid.UUID
	if err := s.db.WithContext(ctx).Model(&model.Booking{}).
		Where("payment_provider = ? AND status = ? AND payment_status = ? AND created_at < ?", billing.GatewayPayPal, "pending", "unpaid", cutoff).
		Pluck("id", &ids).Error; err != nil {
		return 0, s.store("abandoned_list", err)
	}
	released := 0
	for _, id := range ids {
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			ok, err := s.releaseBooking(tx, id, now)
			if ok {
				released++
			}
			return err
		})
		if err != nil {
			return released, s.store("abandoned_release", err)
		}
	}
	if err := s.db.WithContext(ctx).Model(&model.SessionPackage{}).
		Where("status = ? AND paypal_order_id IS NOT NULL AND created_at < ?", "pending", cutoff).
		Updates(map[string]any{"status": "cancelled", "updated_at": now}).Error; err != nil {
		return released, s.store("abandoned_packages", err)
	}
	if err := s.db.WithContext(ctx).
		Where("status = ? AND paypal_order_id IS NOT NULL AND joined_at < ?", "pending", cutoff).
		Delete(&model.GroupMembership{}).Error; err != nil {
		return released, s.store("abandoned_groups", err)
	}
	return released, nil
}
