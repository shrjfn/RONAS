package bookings

import (
	"context"
	"errors"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/pricing"
	"time"

	"github.com/google/uuid"
	domain "github.com/ronas/api/internal/domain/booking"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/validate"
	"gorm.io/gorm"
)

// FulfillRequest reserves a weekly series for a client with their therapist.
type FulfillRequest struct {
	ClientID    uuid.UUID
	TherapistID uuid.UUID
	// FirstStartsAtMs is the first occurrence; the rest repeat weekly.
	FirstStartsAtMs int64
	Format          string
	// SubscriptionID is the plan paying for the series. Nil books the series
	// unpaid, which is how a machine with no payment provider confirms.
	SubscriptionID *uuid.UUID
	// Limit caps how many sessions are reserved. Zero means the whole series.
	Limit int
	// Gateway is the no-charge gateway an unpaid series came through (manual
	// or dev), recorded the way a single booking records it.
	Gateway string
}

// Fulfilment is what a series reservation did.
type Fulfilment struct {
	BookingIDs []uuid.UUID
	// Skipped counts occurrences that were no longer open, or beyond Limit.
	Skipped int
}

// FulfillRecurring reserves the client's chosen weekday and time for
// consecutive weeks. The whole series is judged against the therapist's
// availability under the same locks a single booking takes, so two requests, or a
// webhook delivered twice, cannot double-book a week. A week that is no longer
// open is skipped, not an error. Rooms and prepaid payouts follow the commit.
func (s *Service) FulfillRecurring(ctx context.Context, req FulfillRequest) (Fulfilment, error) {
	if req.FirstStartsAtMs <= 0 {
		return Fulfilment{}, ErrInvalid
	}
	format := req.Format
	if !validate.OneOf(format, formats) {
		format = "video"
	}
	var client model.ClientProfile
	if err := s.db.WithContext(ctx).Where("id = ?", req.ClientID).Take(&client).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Fulfilment{}, nil
		}
		return Fulfilment{}, s.store("recurring_client", err)
	}
	therapist, err := s.approvedTherapist(ctx, req.TherapistID)
	if errors.Is(err, ErrNotFound) {
		return Fulfilment{}, nil
	}
	if err != nil {
		return Fulfilment{}, err
	}
	rate := int64(therapist.SessionPriceCents)
	var singlePlan model.PricingPlan
	if err := s.db.WithContext(ctx).Where("type = ? AND active = ?", "session", true).Order("created_at desc").Take(&singlePlan).Error; err == nil && singlePlan.PriceCents > 0 {
		rate = int64(singlePlan.PriceCents)
	} else if rate <= 0 {
		rate = payments.ListSessionPriceCents
	}
	price, err := pricing.Tiers(ctx, s.db).Apply(rate, client.BudgetTier)
	if err != nil {
		return Fulfilment{}, s.store("recurring_price", err)
	}
	split, err := payments.ComputePayoutSplit(price, payments.PlatformFeeBps)
	if err != nil {
		return Fulfilment{}, s.store("recurring_split", err)
	}

	weeks := domain.RecurringWeeks
	limit := weeks
	if req.Limit > 0 && req.Limit < weeks {
		limit = req.Limit
	}
	if req.Limit < 0 {
		limit = 0
	}
	now := s.now()
	var out Fulfilment
	var created []model.Booking
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lock(tx, "client", client.ID); err != nil {
			return err
		}
		if err := lock(tx, "therapist", therapist.ID); err != nil {
			return err
		}
		sc, err := loadScheduling(ctx, tx, therapist, now)
		if err != nil {
			return err
		}
		series, err := domain.ComputeRecurringSeries(sc, time.UnixMilli(req.FirstStartsAtMs).UTC(), weeks)
		if err != nil {
			return err
		}
		for _, occ := range series {
			if !occ.Available || len(created) >= limit {
				out.Skipped++
				continue
			}
			b, err := newBooking(client, therapist, occ.StartsAt.UTC(), format, domain.SessionDurationMin, price, split, now)
			if err != nil {
				return err
			}
			b.Status = statusConfirmed
			if req.SubscriptionID != nil {
				id := *req.SubscriptionID
				b.PaymentStatus, b.SubscriptionID = "covered", &id
			} else {
				switch req.Gateway {
				case billing.GatewayManual:
					b.PaymentProvider = billing.GatewayManual
				case billing.GatewayDev:
					b.PaymentStatus = "paid"
				}
			}
			if err := tx.Create(&b).Error; err != nil {
				return err
			}
			created = append(created, b)
		}
		return nil
	})
	if err != nil {
		return Fulfilment{}, s.store("recurring_tx", err)
	}
	for _, b := range created {
		out.BookingIDs = append(out.BookingIDs, b.ID)
		s.provisionRoom(ctx, b.ID, b.StartsAt, int(b.DurationMin), b.Format)
		s.calendar.Sync(ctx, b.ID)
		if req.SubscriptionID != nil {
			s.payouts.PayCovered(ctx, b.ID.String())
		}
	}
	return out, nil
}
