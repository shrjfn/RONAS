package payments

import (
	"context"
	"errors"
	"fmt"
	"github.com/ronas/api/internal/bookings"
	"github.com/ronas/api/internal/pricing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// ManualQuote is what a client needs to pay by bank transfer: the bank details
// and the reference, shown in the app, and an email link for questions. It carries a
// reference and, when there is an amount, integer minor units and currency. They
// carry no name, no session time, and nothing from the client's record.
type ManualQuote struct {
	Kind        string  `json:"kind"`
	Reference   string  `json:"reference"`
	AmountCents *int64  `json:"amountCents"`
	Currency    *string `json:"currency"`
	ItemKey     string  `json:"itemKey"`
	Email       string  `json:"email"`
	Details     *string `json:"details"`
	Mailto      string  `json:"mailto"`
	// PayBy is when a session's transfer must arrive (RFC3339 UTC); an unpaid
	// session is released then. Only a booking quote carries it.
	PayBy *string `json:"payBy,omitempty"`
}

func (s *Service) manualQuote(ctx context.Context, kind billing.ManualKind, id uuid.UUID, amount *int64, currency, item string) (ManualQuote, error) {
	channels, err := s.settings.ManualChannels(ctx)
	if err != nil {
		return ManualQuote{}, s.store("manual_channels", err)
	}
	ref := billing.PaymentReference(kind, id.String())
	text := "Payment reference: " + ref
	q := ManualQuote{
		Kind: string(kind), Reference: ref, ItemKey: item, Email: channels.Email, Details: channels.Details,
	}
	if amount != nil {
		a, c := *amount, currency
		q.AmountCents, q.Currency = &a, &c
		text += fmt.Sprintf("\nAmount: %d %s (minor units)", a, c)
	}
	q.Mailto = billing.MailtoHref(channels.Email, "RONAS payment "+ref, text)
	return q, nil
}

// PlanManualQuote quotes the Care plan at the client's sliding-scale price.
// plan is "" for a general quote, or care / care_monthly.
func (s *Service) PlanManualQuote(ctx context.Context, userID uuid.UUID, plan string) (ManualQuote, error) {
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return ManualQuote{}, err
	}
	switch plan {
	case "":
		return s.manualQuote(ctx, billing.ManualGeneral, client.ID, nil, "", "itemGeneral")
	case "care", "care_monthly":
		carePlan := s.ActiveCarePlan(ctx)
		price, err := pricing.Tiers(ctx, s.db).Apply(int64(carePlan.PriceCents), client.BudgetTier)
		if err != nil {
			return ManualQuote{}, s.store("manual_plan_price", err)
		}
		return s.manualQuote(ctx, billing.ManualPlan, client.ID, &price, carePlan.Currency, "itemPlan")
	}
	return ManualQuote{}, ErrInvalid
}

// BookingManualQuote quotes what an unpaid booking owes. A booking that is not
// the caller's, not unpaid, or not pending or confirmed gets the general quote,
// not a not_found. A session booked as part of a still-pending package is quoted,
// and referenced, as the package: the client buys the sessions up front, and the
// single-session price would leave the package unmatchable when the transfer arrives.
func (s *Service) BookingManualQuote(ctx context.Context, userID uuid.UUID, rawID string) (ManualQuote, error) {
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return ManualQuote{}, err
	}
	general := func() (ManualQuote, error) {
		return s.manualQuote(ctx, billing.ManualGeneral, client.ID, nil, "", "itemGeneral")
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		return general()
	}
	var b model.Booking
	err = s.db.WithContext(ctx).Where("id = ?", id).Take(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return general()
	}
	if err != nil {
		return ManualQuote{}, s.store("manual_booking", err)
	}
	if b.ClientID != client.ID || b.PaymentStatus != "unpaid" || (b.Status != "pending" && b.Status != "confirmed") {
		return general()
	}
	if b.PackageID != nil {
		var pkg model.SessionPackage
		err := s.db.WithContext(ctx).Where("id = ?", *b.PackageID).Take(&pkg).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return ManualQuote{}, s.store("manual_package", err)
		}
		if err == nil && pkg.Status == "pending" {
			total := int64(pkg.PriceCents)
			q, err := s.manualQuote(ctx, billing.ManualPackage, pkg.ID, &total, pkg.Currency, "itemPackage")
			return withPayBy(q, b), err
		}
	}
	price := int64(b.PriceCents)
	q, err := s.manualQuote(ctx, billing.ManualSession, b.ID, &price, b.Currency, "itemSession")
	return withPayBy(q, b), err
}

// withPayBy adds the transfer deadline for a session booked by bank transfer.
func withPayBy(q ManualQuote, b model.Booking) ManualQuote {
	if b.PaymentProvider == billing.GatewayManual {
		by := bookings.TransferPayBy(b.StartsAt).UTC().Format(time.RFC3339)
		q.PayBy = &by
	}
	return q
}
