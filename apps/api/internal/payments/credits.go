package payments

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// creditConsumed is true for a booking that has used its prepaid credit. A late
// client cancellation keeps it spent because the therapist is still paid.
const creditConsumed = `(status IN ('pending', 'confirmed', 'completed') OR (status = 'cancelled_by_client' AND late_cancelled))`

// SubscriptionCredits is the active plan with its current-period balance.
type SubscriptionCredits struct {
	Subscription model.Subscription
	Used         int
	Remaining    int
}

func (s *Service) subscriptionCredits(ctx context.Context, clientID uuid.UUID) (*SubscriptionCredits, error) {
	var sub model.Subscription
	err := s.db.WithContext(ctx).Where("client_id = ? AND status = ?", clientID, "active").Take(&sub).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, s.store("subscription_credits", err)
	}
	var used int64
	if err := s.db.WithContext(ctx).Model(&model.Booking{}).
		Where("subscription_id = ? AND "+creditConsumed+" AND created_at >= ?", sub.ID, sub.CurrentPeriodStart).
		Count(&used).Error; err != nil {
		return nil, s.store("subscription_used", err)
	}
	remaining := int(sub.SessionsPerPeriod) - int(used)
	if remaining < 0 {
		remaining = 0
	}
	return &SubscriptionCredits{Subscription: sub, Used: int(used), Remaining: remaining}, nil
}

// clientSubscription is the plan a client holds, active or past due.
func (s *Service) clientSubscription(ctx context.Context, clientID uuid.UUID) (*model.Subscription, error) {
	var sub model.Subscription
	err := s.db.WithContext(ctx).Where("client_id = ? AND status IN ?", clientID, []string{"active", "past_due"}).
		Order("created_at DESC").Take(&sub).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, s.store("client_subscription", err)
	}
	return &sub, nil
}

// PackageCreditView is one live package.
type PackageCreditView struct {
	ID                string    `json:"id"`
	SessionsTotal     int       `json:"sessionsTotal"`
	Used              int       `json:"used"`
	Remaining         int       `json:"remaining"`
	SessionPriceCents int64     `json:"sessionPriceCents"`
	Currency          string    `json:"currency"`
	ExpiresAt         time.Time `json:"expiresAt"`
}

// PackageCredits is every live package, the unspent total, and the one a new
// booking draws from.
type PackageCredits struct {
	Packages  []PackageCreditView `json:"packages"`
	Remaining int                 `json:"remaining"`
	Next      *PackageCreditView  `json:"next"`
}

func (s *Service) packageCredits(ctx context.Context, clientID uuid.UUID, now time.Time) (PackageCredits, error) {
	out := PackageCredits{Packages: []PackageCreditView{}}
	var rows []model.SessionPackage
	if err := s.db.WithContext(ctx).Where("client_id = ? AND status = ? AND expires_at > ?", clientID, "active", now).
		Find(&rows).Error; err != nil {
		return out, s.store("package_credits", err)
	}
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	var counts []struct {
		PackageID uuid.UUID
		N         int
	}
	if err := s.db.WithContext(ctx).Raw(
		`SELECT package_id, COUNT(*) AS n FROM bookings WHERE package_id IN ? AND `+creditConsumed+` GROUP BY package_id`, ids).
		Scan(&counts).Error; err != nil {
		return out, s.store("package_used", err)
	}
	used := map[uuid.UUID]int{}
	for _, c := range counts {
		used[c.PackageID] = c.N
	}
	credits := make([]payments.PackageCredit, len(rows))
	for i, r := range rows {
		u := used[r.ID]
		rem := payments.RemainingCredits(int(r.SessionsTotal), u)
		credits[i] = payments.PackageCredit{
			ID: r.ID.String(), SessionsTotal: int(r.SessionsTotal), Used: u, Remaining: rem,
			SessionPriceCents: int64(r.SessionPriceCents), Currency: r.Currency, ExpiresAt: r.ExpiresAt,
		}
		out.Packages = append(out.Packages, view(credits[i]))
		out.Remaining += rem
	}
	if next := payments.PickPackageForBooking(credits, now); next != nil {
		v := view(*next)
		out.Next = &v
	}
	return out, nil
}

func view(c payments.PackageCredit) PackageCreditView {
	return PackageCreditView{
		ID: c.ID, SessionsTotal: c.SessionsTotal, Used: c.Used, Remaining: c.Remaining,
		SessionPriceCents: c.SessionPriceCents, Currency: c.Currency, ExpiresAt: c.ExpiresAt,
	}
}

// deliveredSessions counts sessions the client has sat through, all-time.
// Only paid or prepaid sessions count; an unpaid hold is not a delivered session.
func (s *Service) deliveredSessions(ctx context.Context, clientID uuid.UUID, now time.Time) (int, error) {
	var rows []model.Booking
	if err := s.db.WithContext(ctx).Select("starts_at", "duration_min", "status").
		Where("client_id = ? AND status IN ? AND payment_status IN ?", clientID,
			[]string{"confirmed", "completed"}, []string{"paid", "covered"}).Find(&rows).Error; err != nil {
		return 0, s.store("delivered_count", err)
	}
	items := make([]payments.DeliverableBooking, len(rows))
	for i, r := range rows {
		items[i] = payments.DeliverableBooking{StartsAt: r.StartsAt, DurationMin: int(r.DurationMin), Status: r.Status}
	}
	return payments.CountDeliveredSessions(items, now), nil
}
