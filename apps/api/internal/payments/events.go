package payments

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/bookings"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/video"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// effect is work that must not run inside the fulfilment transaction because it
// calls out: a video room, a payout transfer, a series reservation. Each is
// best-effort and idempotent, and none fails a payment that already happened.
type effect func(ctx context.Context)

func parseID(s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(s)
	return id, err == nil && s != ""
}

// claim records the provider event id. It reports false when the event was
// already recorded, which means it has been handled. The insert shares the
// fulfilment transaction, so a failure rolls the claim back and the provider's
// retry is processed, while a concurrent duplicate waits and then sees the row.
func (s *Service) claim(tx *gorm.DB, ev billing.Event) (bool, error) {
	res := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "provider"}, {Name: "external_id"}}, DoNothing: true}).
		Create(&model.PaymentEvent{ID: uuid.New(), Provider: ev.Provider, ExternalID: ev.ID, CreatedAt: s.now()})
	return res.RowsAffected == 1, res.Error
}

// HandleEvent applies one verified provider event exactly once. Replaying the
// same (provider, id) changes nothing.
func (s *Service) HandleEvent(ctx context.Context, ev billing.Event) error {
	if ev.ID == "" || ev.Provider == "" {
		return ErrInvalid
	}
	switch ev.Kind {
	case billing.EventIgnored:
		return nil
	case billing.EventApproved:
		return s.handleApproved(ctx, ev)
	}
	var effects []effect
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		effects = nil
		claimed, err := s.claim(tx, ev)
		if err != nil || !claimed {
			return err
		}
		switch ev.Kind {
		case billing.EventPaid:
			effects, err = s.applyPaid(tx, ev)
		case billing.EventExpired:
			err = s.applyExpired(tx, ev)
		case billing.EventSubscription:
			effects, err = s.applySubscriptionState(tx, ev.Subscription)
		case billing.EventAccount:
			effects, err = s.applyAccount(tx, ev)
		case billing.EventReversed:
			err = s.applyReversed(tx, ev)
		}
		return err
	})
	if err != nil {
		return s.store("webhook_"+ev.Provider, err)
	}
	bg := context.WithoutCancel(ctx)
	for _, e := range effects {
		e(bg)
	}
	return nil
}

// handleApproved captures a PayPal order the buyer approved. Capture is
// idempotent at PayPal, so a redelivered approval is harmless. A booking that
// was already released is not captured: no money is taken for a slot that is gone.
func (s *Service) handleApproved(ctx context.Context, ev billing.Event) error {
	if id, ok := parseID(ev.BookingID); ok {
		var b model.Booking
		err := s.db.WithContext(ctx).Select("id", "status", "paypal_order_id").Where("id = ?", id).Take(&b).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return s.store("approved_booking", err)
		}
		if b.Status == "cancelled_by_client" || b.Status == "cancelled_by_therapist" {
			return nil
		}
		// Capture only the order this booking's checkout created: anyone can
		// make a PayPal order naming a booking id in custom_id.
		if b.PayPalOrderID != nil && *b.PayPalOrderID != ev.ProviderRef {
			s.log.Warn("payments", slog.String("code", "paypal_order_mismatch"))
			return nil
		}
	}
	if id, ok := parseID(ev.GroupMembershipID); ok {
		var m model.GroupMembership
		err := s.db.WithContext(ctx).Select("id", "status").Where("id = ?", id).Take(&m).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && m.Status != "pending") {
			return nil
		}
		if err != nil {
			return s.store("approved_group", err)
		}
	}
	gw, ok := s.registry.Get(billing.GatewayPayPal)
	capturer, isCapturer := gw.(billing.Capturer)
	if !ok || !isCapturer || ev.ProviderRef == "" {
		return s.store("approved_gateway", errors.New("no capturer"))
	}
	if err := capturer.CaptureOrder(ctx, ev.ProviderRef); err != nil {
		return s.store("paypal_capture", err)
	}
	if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "provider"}, {Name: "external_id"}}, DoNothing: true}).
		Create(&model.PaymentEvent{ID: uuid.New(), Provider: ev.Provider, ExternalID: ev.ID, CreatedAt: s.now()}).Error; err != nil {
		return s.store("approved_claim", err)
	}
	return nil
}

func (s *Service) applyPaid(tx *gorm.DB, ev billing.Event) ([]effect, error) {
	var fx []effect
	now := s.now()
	coveredByPackage := ev.PackageID != ""
	// A package is activated before its first session is confirmed: that session
	// settles against the credits this charge just bought.
	if id, ok := parseID(ev.PackageID); ok {
		if err := s.activatePackage(tx, id, ev, now); err != nil {
			return nil, err
		}
	}
	if id, ok := parseID(ev.BookingID); ok {
		f, err := s.confirmPaid(tx, id, ev, coveredByPackage, now)
		if err != nil {
			return nil, err
		}
		fx = append(fx, f...)
	}
	if id, ok := parseID(ev.GroupMembershipID); ok {
		updates := map[string]any{"status": "active"}
		if ev.Provider == billing.GatewayPayPal && ev.ProviderRef != "" {
			updates["paypal_order_id"] = ev.ProviderRef
		}
		if err := tx.Model(&model.GroupMembership{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return nil, err
		}
	}
	if ev.Subscription != nil {
		f, err := s.applySubscriptionState(tx, ev.Subscription)
		if err != nil {
			return nil, err
		}
		fx = append(fx, f...)
	}
	return fx, nil
}

// activatePackage makes a paid package spendable and records the auto-renew
// consent the client ticked at purchase, on the paid package only.
func (s *Service) activatePackage(tx *gorm.DB, id uuid.UUID, ev billing.Event, now time.Time) error {
	var pkg model.SessionPackage
	err := tx.Clauses(forUpdate).Where("id = ?", id).Take(&pkg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if pkg.Status == "active" {
		return nil
	}
	updates := map[string]any{"status": "active", "updated_at": now}
	switch ev.Provider {
	case billing.GatewayStripe:
		if ev.PaymentRef != "" {
			updates["stripe_payment_intent_id"] = ev.PaymentRef
		}
	case billing.GatewayPayPal:
		if ev.PaymentRef != "" {
			updates["paypal_capture_id"] = ev.PaymentRef
		}
		if ev.ProviderRef != "" {
			updates["paypal_order_id"] = ev.ProviderRef
		}
	}
	if err := tx.Model(&model.SessionPackage{}).Where("id = ? AND status = ?", id, "pending").Updates(updates).Error; err != nil {
		return err
	}
	if pkg.AutoRenew {
		return tx.Model(&model.ClientProfile{}).Where("id = ?", pkg.ClientID).
			Updates(map[string]any{"auto_renew_opt_in": true, "updated_at": now}).Error
	}
	return nil
}

// confirmPaid settles the session a payment covered. A package checkout
// settles the booking as covered: the money bought the credits and this session
// spends the first, so the therapist is paid by payout rather than from a
// destination charge. Money that arrived in PayPal is recorded as owed.
func (s *Service) confirmPaid(tx *gorm.DB, id uuid.UUID, ev billing.Event, covered bool, now time.Time) ([]effect, error) {
	var b model.Booking
	err := tx.Clauses(forUpdate).Where("id = ?", id).Take(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if b.PaymentStatus == "paid" || b.PaymentStatus == "covered" {
		return nil, nil
	}
	if ev.Provider == billing.GatewayPayPal && b.PayPalOrderID != nil && ev.ProviderRef != "" && *b.PayPalOrderID != ev.ProviderRef {
		s.log.Warn("payments", slog.String("code", "paypal_order_mismatch"))
		return nil, nil
	}
	if strings.HasPrefix(b.Status, "cancelled") {
		return s.paidAfterCancel(tx, b, ev, now)
	}
	status := "paid"
	if covered {
		status = "covered"
	}
	updates := map[string]any{"status": "confirmed", "payment_status": status, "updated_at": now}
	switch ev.Provider {
	case billing.GatewayStripe:
		updates["payment_provider"] = billing.GatewayStripe
		if ev.PaymentRef != "" {
			updates["stripe_payment_intent_id"] = ev.PaymentRef
		}
	case billing.GatewayPayPal:
		updates["payment_provider"] = billing.GatewayPayPal
		if ev.PaymentRef != "" {
			updates["paypal_capture_id"] = ev.PaymentRef
		}
		if ev.ProviderRef != "" {
			updates["paypal_order_id"] = ev.ProviderRef
		}
		if b.TherapistPayoutCents > 0 {
			// Recorded, not sent. No payout rail exists for PayPal yet.
			updates["payout_state"] = "owed"
		}
	}
	if err := tx.Model(&model.Booking{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return nil, err
	}
	var fx []effect
	// A part-gifted session was charged to the platform, and the credit the gift
	// code was holding is now spent for good.
	if b.GiftCreditCents > 0 {
		if err := s.ledger.SettleIn(tx, id); err != nil {
			return nil, err
		}
	}
	if b.VideoRoomURL == nil {
		fx = append(fx, func(ctx context.Context) { s.provisionRoom(ctx, b) })
	}
	fx = append(fx, func(ctx context.Context) { s.calendar.Sync(ctx, id) })
	if ev.Provider == billing.GatewayStripe && (covered || b.GiftCreditCents > 0) && b.TherapistPayoutCents > 0 {
		fx = append(fx, func(ctx context.Context) { s.PayCovered(ctx, id.String()) })
	}
	return fx, nil
}

// paidAfterCancel handles money for a booking that was cancelled while its
// checkout was still open (the client paid the saved checkout page later).
// The booking stays cancelled: its slot and any gift credit were released,
// so confirming it would double-book the slot and pay the therapist a share
// the client's discount no longer covers. The payment is recorded and given
// back; if the refund fails, the row stays cancelled and paid for an admin.
func (s *Service) paidAfterCancel(tx *gorm.DB, b model.Booking, ev billing.Event, now time.Time) ([]effect, error) {
	updates := map[string]any{"payment_status": "paid", "payment_provider": ev.Provider, "updated_at": now}
	switch ev.Provider {
	case billing.GatewayStripe:
		if ev.PaymentRef != "" {
			updates["stripe_payment_intent_id"] = ev.PaymentRef
		}
	case billing.GatewayPayPal:
		if ev.PaymentRef != "" {
			updates["paypal_capture_id"] = ev.PaymentRef
		}
	}
	if err := tx.Model(&model.Booking{}).Where("id = ?", b.ID).Updates(updates).Error; err != nil {
		return nil, err
	}
	s.log.Warn("payments", slog.String("code", "paid_after_cancel"))
	id, provider, ref, currency := b.ID, ev.Provider, ev.PaymentRef, b.Currency
	return []effect{func(ctx context.Context) {
		gw, ok := s.registry.Get(billing.RefundGateway(provider, false))
		if !ok || ref == "" {
			s.log.Error("payments", slog.String("code", "paid_after_cancel_refund_failed"))
			return
		}
		if err := gw.Refund(ctx, billing.RefundRequest{BookingID: id.String(), PaymentRef: ref, Currency: currency}); err != nil {
			s.log.Error("payments", slog.String("code", "paid_after_cancel_refund_failed"))
			return
		}
		if err := s.db.WithContext(ctx).Model(&model.Booking{}).Where("id = ? AND payment_status = ?", id, "paid").
			Updates(map[string]any{"payment_status": "refunded", "updated_at": s.now()}).Error; err != nil {
			_ = s.store("paid_after_cancel_mark", err)
		}
	}}, nil
}

// applyReversed records money the provider moved back outside the app's own
// refund flow: a refund made in the provider's dashboard, or a chargeback. It
// changes only the money state, never the session: a refunded or disputed
// session cannot be joined (care.SessionToken) and the admin overview counts it
// for staff, who decide whether it still runs. No money moves here.
//
// Our own refunds (cancellation, admin refund, paid_after_cancel) also send a
// refund event; the booking already reads refunded by then, or is about to, so
// the update below is a no-op or the same write.
func (s *Service) applyReversed(tx *gorm.DB, ev billing.Event) error {
	col := ""
	switch ev.Provider {
	case billing.GatewayStripe:
		col = "stripe_payment_intent_id"
	case billing.GatewayPayPal:
		col = "paypal_capture_id"
	}
	if col == "" || ev.PaymentRef == "" {
		return nil
	}
	var bookings []model.Booking
	if err := tx.Clauses(forUpdate).Where(col+" = ?", ev.PaymentRef).Find(&bookings).Error; err != nil {
		return err
	}
	var pkg *model.SessionPackage
	var rows []model.SessionPackage
	if err := tx.Clauses(forUpdate).Where(col+" = ?", ev.PaymentRef).Limit(1).Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 1 {
		pkg = &rows[0]
	}
	if len(bookings) == 0 && pkg == nil {
		s.log.Warn("payments", slog.String("code", "reversal_unmatched"))
		return nil
	}

	// What the charge was: the package price, else the booking's cash part.
	charged := int64(0)
	if pkg != nil {
		charged = int64(pkg.PriceCents)
	} else {
		charged = int64(bookings[0].PriceCents) - int64(bookings[0].GiftCreditCents)
	}
	reversal := ev.Reversal
	if reversal == billing.ReversalRefund && !ev.RefundedInFull && ev.AmountCents < charged {
		s.log.Warn("payments", slog.String("code", "provider_partial_refund"))
		return nil
	}

	now := s.now()
	for _, b := range bookings {
		updates := map[string]any{"updated_at": now}
		switch reversal {
		case billing.ReversalRefund, billing.ReversalDisputeLost:
			if b.PaymentStatus == "refunded" || b.PaymentStatus == "unpaid" {
				continue
			}
			updates["payment_status"] = "refunded"
			if b.PayoutState == "owed" || b.PayoutState == "held" {
				updates["payout_state"] = "none"
			}
		case billing.ReversalDispute:
			if b.PaymentStatus != "paid" && b.PaymentStatus != "covered" {
				continue
			}
			updates["payment_status"] = "disputed"
			if b.PayoutState == "owed" {
				updates["payout_state"] = "held"
			}
		case billing.ReversalDisputeWon:
			if b.PaymentStatus != "disputed" {
				continue
			}
			updates["payment_status"] = "paid"
			if pkg != nil {
				updates["payment_status"] = "covered"
			}
			if b.PayoutState == "held" {
				updates["payout_state"] = "owed"
			}
		default:
			continue
		}
		if reversal != billing.ReversalDisputeWon && (b.PayoutState == "paid" || b.StripeTransferID != nil) {
			// The therapist's share already left: staff recover it by hand.
			s.log.Error("payments", slog.String("code", "reversal_after_payout"))
		}
		if err := tx.Model(&model.Booking{}).Where("id = ?", b.ID).Updates(updates).Error; err != nil {
			return err
		}
	}
	if pkg != nil && (reversal == billing.ReversalRefund || reversal == billing.ReversalDisputeLost) && pkg.Status == "active" {
		// The credits were bought with money that went back: none are left to spend.
		if err := tx.Model(&model.SessionPackage{}).Where("id = ?", pkg.ID).
			Updates(map[string]any{"status": "refunded", "updated_at": now}).Error; err != nil {
			return err
		}
	}
	s.log.Info("payments", slog.String("code", "provider_"+string(reversal)))
	return nil
}

// provisionRoom gives a booking a room. A provider failure never fails a
// payment; the session page retries and shows a localized fallback.
func (s *Service) provisionRoom(ctx context.Context, b model.Booking) {
	room, err := s.rooms.CreateRoom(ctx, video.RoomRequest{StartsAt: b.StartsAt, DurationMin: int(b.DurationMin), Format: b.Format})
	if err != nil || room == nil || room.URL == "" {
		return
	}
	if err := s.db.WithContext(ctx).Model(&model.Booking{}).Where("id = ? AND video_room_url IS NULL", b.ID).
		Updates(map[string]any{"video_room_url": room.URL, "updated_at": s.now()}).Error; err != nil {
		_ = s.store("room_store", err)
	}
}

// releaseBooking cancels a booking that is still unpaid and gives back the gift
// credit held for it. A paid booking is never touched. It reports whether the
// booking was released.
func (s *Service) releaseBooking(tx *gorm.DB, id uuid.UUID, now time.Time) (bool, error) {
	res := tx.Model(&model.Booking{}).Where("id = ? AND status = ? AND payment_status = ?", id, "pending", "unpaid").
		Updates(map[string]any{"status": "cancelled_by_client", "gift_credit_cents": 0, "updated_at": now})
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected == 0 {
		return false, nil
	}
	return true, s.ledger.ReleaseIn(tx, id)
}

func (s *Service) applyExpired(tx *gorm.DB, ev billing.Event) error {
	now := s.now()
	if id, ok := parseID(ev.GroupMembershipID); ok {
		if err := tx.Where("id = ? AND status = ?", id, "pending").Delete(&model.GroupMembership{}).Error; err != nil {
			return err
		}
	}
	if id, ok := parseID(ev.BookingID); ok {
		if _, err := s.releaseBooking(tx, id, now); err != nil {
			return err
		}
	}
	if id, ok := parseID(ev.PackageID); ok {
		// An unpaid package drops its held credits; they were never bought.
		if err := tx.Model(&model.SessionPackage{}).Where("id = ? AND status = ?", id, "pending").
			Updates(map[string]any{"status": "cancelled", "updated_at": now}).Error; err != nil {
			return err
		}
	}
	return nil
}

// applySubscriptionState syncs a plan row from the provider. The weekly series
// the client picked is reserved once the plan is active, never before.
func (s *Service) applySubscriptionState(tx *gorm.DB, st *billing.SubscriptionState) ([]effect, error) {
	if st == nil {
		return nil, nil
	}
	clientID, ok := parseID(st.ClientProfileID)
	if !ok || st.ExternalID == "" {
		return nil, nil
	}
	var known int64
	if err := tx.Model(&model.ClientProfile{}).Where("id = ?", clientID).Count(&known).Error; err != nil {
		return nil, err
	}
	if known == 0 {
		return nil, nil
	}
	now := s.now()
	price, currency := st.PriceCents, st.Currency
	if price <= 0 {
		price = payments.CarePlan.PriceCents
	}
	if currency == "" {
		currency = payments.CarePlan.Currency
	}
	row := model.Subscription{
		ID: uuid.New(), ClientID: clientID, Provider: st.Provider, Plan: payments.CarePlan.ID, Status: st.Status,
		SessionsPerPeriod: int32(payments.CarePlan.SessionsPerPeriod), PriceCents: clamp32(price), Currency: currency,
		CurrentPeriodStart: st.PeriodStart, CurrentPeriodEnd: st.PeriodEnd, CreatedAt: now, UpdatedAt: now,
	}
	update := []string{"status", "price_cents", "currency", "current_period_start", "current_period_end", "updated_at"}
	var column string
	switch st.Provider {
	case billing.GatewayStripe:
		column = "stripe_subscription_id"
		ext := st.ExternalID
		row.StripeSubscriptionID = &ext
		if st.CustomerID != "" {
			cust := st.CustomerID
			row.StripeCustomerID = &cust
			update = append(update, "stripe_customer_id")
		}
	case billing.GatewayPayPal:
		column = "paypal_subscription_id"
		ext := st.ExternalID
		row.PayPalSubscriptionID = &ext
	default:
		return nil, nil
	}
	if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: column}}, DoUpdates: clause.AssignmentColumns(update)}).
		Create(&row).Error; err != nil {
		return nil, err
	}
	var got model.Subscription
	if err := tx.Where(column+" = ?", st.ExternalID).Take(&got).Error; err != nil {
		return nil, err
	}
	if got.Status != "active" || st.Recurring == nil {
		return nil, nil
	}
	rec, subID := *st.Recurring, got.ID
	return []effect{func(ctx context.Context) { s.reserveSeries(ctx, subID, clientID, rec) }}, nil
}

// reserveSeries reserves the weekly series the client chose before paying for the
// plan. It runs only while the plan has no sessions yet, so a redelivered event,
// or a second event for the same plan, reserves nothing twice.
func (s *Service) reserveSeries(ctx context.Context, subID, clientID uuid.UUID, rec billing.Recurring) {
	if s.series == nil {
		return
	}
	var existing int64
	if err := s.db.WithContext(ctx).Model(&model.Booking{}).Where("subscription_id = ?", subID).Count(&existing).Error; err != nil {
		_ = s.store("series_guard", err)
		return
	}
	therapistID, ok := parseID(rec.TherapistID)
	if existing > 0 || !ok {
		return
	}
	_, err := s.series.FulfillRecurring(ctx, bookings.FulfillRequest{
		ClientID: clientID, TherapistID: therapistID, FirstStartsAtMs: rec.StartsAtMs, Format: rec.Format,
		SubscriptionID: &subID, Limit: payments.CarePlan.SessionsPerPeriod,
	})
	if err != nil {
		s.log.Error("payments", slog.String("code", "series_reserve"))
	}
}

// applyAccount records Connect onboarding progress. Payouts switch on only when
// Stripe says so, and owed shares are then sent.
func (s *Service) applyAccount(tx *gorm.DB, ev billing.Event) ([]effect, error) {
	if ev.AccountID == "" {
		return nil, nil
	}
	if err := tx.Model(&model.TherapistProfile{}).Where("stripe_account_id = ?", ev.AccountID).
		Updates(map[string]any{"payouts_enabled": ev.PayoutsEnabled, "updated_at": s.now()}).Error; err != nil {
		return nil, err
	}
	if !ev.PayoutsEnabled {
		return nil, nil
	}
	account := ev.AccountID
	return []effect{func(ctx context.Context) { s.settleOwedPayouts(ctx, account) }}, nil
}
