package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

var (
	ErrCannotRefund = errors.New("cannot_refund")
)

// SessionListItem represents one booking/order row.
type SessionListItem struct {
	ID                      uuid.UUID `json:"id"`
	ClientID                uuid.UUID `json:"clientId"`
	ClientName              string    `json:"clientName"`
	ClientEmail             string    `json:"clientEmail"`
	TherapistID             uuid.UUID `json:"therapistId"`
	TherapistName           string    `json:"therapistName"`
	TherapistEmail          string    `json:"therapistEmail"`
	StartsAt                time.Time `json:"startsAt"`
	DurationMin             int32     `json:"durationMin"`
	Format                  string    `json:"format"`
	Status                  string    `json:"status"`
	PriceCents              int32     `json:"priceCents"`
	Currency                string    `json:"currency"`
	PaymentStatus           string    `json:"paymentStatus"`
	PaymentProvider         string    `json:"paymentProvider"`
	PayoutState             string    `json:"payoutState"`
	StripePaymentIntentID   *string   `json:"stripePaymentIntentId,omitempty"`
	StripeCheckoutSessionID *string   `json:"stripeCheckoutSessionId,omitempty"`
	GiftCreditCents         int32     `json:"giftCreditCents"`
	PlatformFeeCents        int32     `json:"platformFeeCents"`
	TherapistPayoutCents    int32     `json:"therapistPayoutCents"`
	CreatedAt               time.Time `json:"createdAt"`
	VideoRoomURL            *string   `json:"videoRoomUrl,omitempty"`
}

// SessionFilter filters sessions.
type SessionFilter struct {
	ClientID        *uuid.UUID
	TherapistID     *uuid.UUID
	Status          string
	PaymentStatus   string
	PaymentProvider string
	Query           string
	Page            int
	Limit           int
}

// ListSessions queries sessions with filters and joins for client/therapist info.
func (s *Service) ListSessions(ctx context.Context, f SessionFilter) ([]SessionListItem, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Limit < 1 || f.Limit > 100 {
		f.Limit = 25
	}
	offset := (f.Page - 1) * f.Limit

	q := s.db.WithContext(ctx).Table("bookings AS b").
		Joins(`JOIN client_profiles cp ON cp.id = b.client_id`).
		Joins(`JOIN "user" cu ON cu.id = cp.user_id`).
		Joins(`JOIN therapist_profiles tp ON tp.id = b.therapist_id`).
		Joins(`JOIN "user" tu ON tu.id = tp.user_id`)

	if f.ClientID != nil {
		q = q.Where("b.client_id = ?", *f.ClientID)
	}
	if f.TherapistID != nil {
		q = q.Where("b.therapist_id = ?", *f.TherapistID)
	}
	if f.Status != "" {
		q = q.Where("b.status = ?", f.Status)
	}
	if f.PaymentStatus != "" {
		q = q.Where("b.payment_status = ?", f.PaymentStatus)
	}
	if f.PaymentProvider != "" {
		q = q.Where("b.payment_provider = ?", f.PaymentProvider)
	}
	if f.Query != "" {
		pattern := "%" + strings.TrimSpace(f.Query) + "%"
		q = q.Where("cu.name ILIKE ? OR cu.email ILIKE ? OR tu.name ILIKE ? OR tu.email ILIKE ? OR b.id::text ILIKE ?",
			pattern, pattern, pattern, pattern, pattern)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, s.store("list_sessions_count", err)
	}

	type rawRow struct {
		ID                      uuid.UUID
		ClientID                uuid.UUID
		ClientName              string
		ClientEmail             string
		TherapistID             uuid.UUID
		TherapistName           string
		TherapistEmail          string
		StartsAt                time.Time
		DurationMin             int32
		Format                  string
		Status                  string
		PriceCents              int32
		Currency                string
		PaymentStatus           string
		PaymentProvider         string
		PayoutState             string
		StripePaymentIntentID   *string
		StripeCheckoutSessionID *string
		GiftCreditCents         int32
		PlatformFeeCents        int32
		TherapistPayoutCents    int32
		CreatedAt               time.Time
		VideoRoomURL            *string
	}
	var rows []rawRow

	err := q.Select(`
		b.id, b.client_id, cu.name AS client_name, cu.email AS client_email,
		b.therapist_id, tu.name AS therapist_name, tu.email AS therapist_email,
		b.starts_at, b.duration_min, b.format, b.status, b.price_cents, b.currency,
		b.payment_status, b.payment_provider, b.payout_state,
		b.stripe_payment_intent_id, b.stripe_checkout_session_id,
		b.gift_credit_cents, b.platform_fee_cents, b.therapist_payout_cents,
		b.created_at, b.video_room_url
	`).
		Order("b.starts_at DESC, b.id DESC").
		Limit(f.Limit).
		Offset(offset).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, s.store("list_sessions_scan", err)
	}

	items := make([]SessionListItem, len(rows))
	for i, r := range rows {
		items[i] = SessionListItem(r)
	}
	return items, total, nil
}

// GetSessionDetail returns full details of a session.
func (s *Service) GetSessionDetail(ctx context.Context, id uuid.UUID) (*SessionListItem, error) {
	var r SessionListItem
	err := s.db.WithContext(ctx).Table("bookings AS b").
		Joins(`JOIN client_profiles cp ON cp.id = b.client_id`).
		Joins(`JOIN "user" cu ON cu.id = cp.user_id`).
		Joins(`JOIN therapist_profiles tp ON tp.id = b.therapist_id`).
		Joins(`JOIN "user" tu ON tu.id = tp.user_id`).
		Where("b.id = ?", id).
		Select(`
			b.id, b.client_id, cu.name AS client_name, cu.email AS client_email,
			b.therapist_id, tu.name AS therapist_name, tu.email AS therapist_email,
			b.starts_at, b.duration_min, b.format, b.status, b.price_cents, b.currency,
			b.payment_status, b.payment_provider, b.payout_state,
			b.stripe_payment_intent_id, b.stripe_checkout_session_id,
			b.gift_credit_cents, b.platform_fee_cents, b.therapist_payout_cents,
			b.created_at, b.video_room_url
		`).Scan(&r).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, s.store("get_session", err)
	}
	if r.ID == uuid.Nil {
		return nil, ErrNotFound
	}
	return &r, nil
}

// UpdateSessionInput is input to update a session.
type UpdateSessionInput struct {
	StartsAt      *time.Time `json:"startsAt"`
	Status        *string    `json:"status"`
	PaymentStatus *string    `json:"paymentStatus"`
	Format        *string    `json:"format"`
}

// UpdateSession updates session attributes.
func (s *Service) UpdateSession(ctx context.Context, id uuid.UUID, in UpdateSessionInput) error {
	updates := map[string]any{"updated_at": s.now()}
	if in.StartsAt != nil {
		updates["starts_at"] = *in.StartsAt
	}
	if in.Status != nil {
		updates["status"] = *in.Status
	}
	if in.PaymentStatus != nil {
		updates["payment_status"] = *in.PaymentStatus
	}
	if in.Format != nil {
		updates["format"] = *in.Format
	}

	res := s.db.WithContext(ctx).Model(&model.Booking{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return s.store("update_session", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// CancelSession cancels a session as admin.
func (s *Service) CancelSession(ctx context.Context, id uuid.UUID, reason string) error {
	now := s.now()
	var b model.Booking
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&b).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	if b.Status == "cancelled_by_admin" {
		return nil // already cancelled
	}
	res := s.db.WithContext(ctx).Model(&model.Booking{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":     "cancelled_by_admin",
			"updated_at": now,
		})
	if res.Error != nil {
		s.log.Error("admin_cancel_session_error", slog.String("booking_id", id.String()), slog.String("error", res.Error.Error()))
		return fmt.Errorf("cancel session failed: %w", res.Error)
	}
	return nil
}

// RefundSession triggers a return/refund of a session payment via Stripe or gateway registry.
func (s *Service) RefundSession(ctx context.Context, id uuid.UUID, reason string) error {
	var b model.Booking
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&b).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}

	if b.PaymentStatus == "refunded" {
		return nil // already refunded
	}

	now := s.now()

	// Execute Stripe / Gateway refund if registry is present
	moved := false
	if s.registry != nil {
		ref := billing.PaymentRef(b.PaymentProvider, b.StripePaymentIntentID, b.PayPalCaptureID)
		charged := b.PaymentStatus == "paid" && (ref != "" || b.PaymentProvider == billing.GatewayManual || b.PaymentProvider == billing.GatewayDev)
		transfer := ""
		if b.StripeTransferID != nil && (b.PaymentStatus == "covered" || b.GiftCreditCents > 0) {
			transfer = *b.StripeTransferID
		}

		if charged || transfer != "" {
			target := billing.RefundGateway(b.PaymentProvider, transfer != "")
			gw, ok := s.registry.Get(target)
			if !ok {
				return billing.ErrGatewayUnavailable
			}
			req := billing.RefundRequest{
				BookingID:   b.ID.String(),
				PaymentRef:  ref,
				TransferRef: transfer,
				Currency:    b.Currency,
			}
			if err := gw.Refund(ctx, req); err != nil {
				return fmt.Errorf("gateway refund failed: %w", err)
			}
			moved = true
		}
	}

	// Release any ledger hold/gift credit if ledger is present
	if s.ledger != nil {
		_ = s.ledger.Release(ctx, b.ID)
	}

	// Mark booking as refunded and cancelled by admin
	res := s.db.WithContext(ctx).Model(&model.Booking{}).Where("id = ?", id).Updates(map[string]any{
		"status":         "cancelled_by_admin",
		"payment_status": "refunded",
		"payout_state":   "none",
		"updated_at":     now,
	})
	if res.Error != nil {
		if moved {
			// The money went back but the booking still reads paid: a retry
			// would refund again, so staff must reconcile by hand.
			s.log.Error("admin_refund_unrecorded", slog.String("booking_id", id.String()))
			return ErrRefundUnrecorded
		}
		s.log.Error("admin_refund_session_error", slog.String("booking_id", id.String()))
		return fmt.Errorf("refund session failed: %w", res.Error)
	}
	return nil
}
