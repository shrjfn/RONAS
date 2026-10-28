package bookings

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// upcomingFrom is how far back the upcoming window reaches: a session that
// started within the hour is still listed so its join link stays reachable.
const upcomingFrom = time.Hour

// historyLimit is how many past sessions the history lists.
const historyLimit = 20

// ClientBooking is one upcoming session on the client's list.
type ClientBooking struct {
	ID                string  `json:"id"`
	StartsAt          string  `json:"startsAt"`
	StartsAtMs        int64   `json:"startsAtMs"`
	DurationMin       int32   `json:"durationMin"`
	Status            string  `json:"status"`
	PriceCents        int32   `json:"priceCents"`
	Currency          string  `json:"currency"`
	PaymentStatus     string  `json:"paymentStatus"`
	IsIntroSession    bool    `json:"isIntroSession"`
	CounterpartName   string  `json:"counterpartName"`
	CounterpartNameFa *string `json:"counterpartNameFa"`
}

// HistoryBooking is one past session on the client's history.
type HistoryBooking struct {
	ID            string `json:"id"`
	StartsAt      string `json:"startsAt"`
	StartsAtMs    int64  `json:"startsAtMs"`
	TherapistName string `json:"therapistName"`
}

// TherapistBooking is one upcoming session on the therapist's list.
type TherapistBooking struct {
	ID              string `json:"id"`
	StartsAt        string `json:"startsAt"`
	StartsAtMs      int64  `json:"startsAtMs"`
	DurationMin     int32  `json:"durationMin"`
	Status          string `json:"status"`
	PriceCents      int32  `json:"priceCents"`
	Currency        string `json:"currency"`
	IsIntroSession  bool   `json:"isIntroSession"`
	CounterpartName string `json:"counterpartName"`
}

// BookingView is GET /bookings/{id}. It omits provider charge ids.
type BookingView struct {
	ID                   string  `json:"id"`
	ClientID             string  `json:"clientId"`
	TherapistID          string  `json:"therapistId"`
	StartsAt             string  `json:"startsAt"`
	StartsAtMs           int64   `json:"startsAtMs"`
	DurationMin          int32   `json:"durationMin"`
	Format               string  `json:"format"`
	Status               string  `json:"status"`
	PriceCents           int32   `json:"priceCents"`
	Currency             string  `json:"currency"`
	IsIntroSession       bool    `json:"isIntroSession"`
	VideoRoomURL         *string `json:"videoRoomUrl"`
	PaymentStatus        string  `json:"paymentStatus"`
	GiftCreditCents      int32   `json:"giftCreditCents"`
	PlatformFeeCents     int32   `json:"platformFeeCents"`
	TherapistPayoutCents int32   `json:"therapistPayoutCents"`
	LateCancelled        bool    `json:"lateCancelled"`
	PackageID            *string `json:"packageId"`
	SubscriptionID       *string `json:"subscriptionId"`
}

// Earnings is GET /therapist/earnings. Amounts are the therapist's share in
// integer minor units, summed from what was stored on each booking.
type Earnings struct {
	DeliveredCents int64
	UpcomingCents  int64
	Currency       string
}

type clientRow struct {
	model.Booking
	CounterpartName   string  `gorm:"column:counterpart_name"`
	CounterpartNameFa *string `gorm:"column:counterpart_name_fa"`
}

type counterpartRow struct {
	model.Booking
	CounterpartName string `gorm:"column:counterpart_name"`
}

// UpcomingForClient lists pending and confirmed sessions from an hour ago on.
func (s *Service) UpcomingForClient(ctx context.Context, userID uuid.UUID) ([]ClientBooking, error) {
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	var rows []clientRow
	err = s.db.WithContext(ctx).Table("bookings AS b").
		Select(`b.*, u.name AS counterpart_name, tp.name_fa AS counterpart_name_fa`).
		Joins(`JOIN therapist_profiles AS tp ON tp.id = b.therapist_id`).
		Joins(`JOIN "user" AS u ON u.id = tp.user_id`).
		Where("b.client_id = ? AND b.status IN ? AND b.starts_at >= ?", client.ID,
			[]string{statusPending, statusConfirmed}, s.now().Add(-upcomingFrom)).
		Order("b.starts_at ASC, b.id ASC").Scan(&rows).Error
	if err != nil {
		return nil, s.store("client_upcoming", err)
	}
	out := make([]ClientBooking, 0, len(rows))
	for _, r := range rows {
		out = append(out, ClientBooking{
			ID: r.ID.String(), StartsAt: rfc3339(r.StartsAt), StartsAtMs: r.StartsAt.UnixMilli(),
			DurationMin: r.DurationMin, Status: r.Status, PriceCents: r.PriceCents, Currency: r.Currency,
			PaymentStatus: r.PaymentStatus, IsIntroSession: r.IsIntroSession,
			CounterpartName: r.CounterpartName, CounterpartNameFa: r.CounterpartNameFa,
		})
	}
	return out, nil
}

// HistoryForClient lists confirmed and completed sessions already started,
// newest first, at most 20.
func (s *Service) HistoryForClient(ctx context.Context, userID uuid.UUID) ([]HistoryBooking, error) {
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	var rows []counterpartRow
	err = s.db.WithContext(ctx).Table("bookings AS b").
		Select(`b.*, u.name AS counterpart_name`).
		Joins(`JOIN therapist_profiles AS tp ON tp.id = b.therapist_id`).
		Joins(`JOIN "user" AS u ON u.id = tp.user_id`).
		Where("b.client_id = ? AND b.status IN ? AND b.starts_at < ?", client.ID,
			[]string{statusConfirmed, "completed"}, s.now()).
		Order("b.starts_at DESC, b.id ASC").Limit(historyLimit).Scan(&rows).Error
	if err != nil {
		return nil, s.store("client_history", err)
	}
	out := make([]HistoryBooking, 0, len(rows))
	for _, r := range rows {
		out = append(out, HistoryBooking{
			ID: r.ID.String(), StartsAt: rfc3339(r.StartsAt), StartsAtMs: r.StartsAt.UnixMilli(), TherapistName: r.CounterpartName,
		})
	}
	return out, nil
}

// UpcomingForTherapist lists pending and confirmed sessions from an hour ago on.
func (s *Service) UpcomingForTherapist(ctx context.Context, userID uuid.UUID) ([]TherapistBooking, error) {
	t, err := s.therapistByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	var rows []counterpartRow
	err = s.db.WithContext(ctx).Table("bookings AS b").
		Select(`b.*, u.name AS counterpart_name`).
		Joins(`JOIN client_profiles AS cp ON cp.id = b.client_id`).
		Joins(`JOIN "user" AS u ON u.id = cp.user_id`).
		Where("b.therapist_id = ? AND b.status IN ? AND b.starts_at >= ?", t.ID,
			[]string{statusPending, statusConfirmed}, s.now().Add(-upcomingFrom)).
		Order("b.starts_at ASC, b.id ASC").Scan(&rows).Error
	if err != nil {
		return nil, s.store("therapist_upcoming", err)
	}
	out := make([]TherapistBooking, 0, len(rows))
	for _, r := range rows {
		out = append(out, TherapistBooking{
			ID: r.ID.String(), StartsAt: rfc3339(r.StartsAt), StartsAtMs: r.StartsAt.UnixMilli(),
			DurationMin: r.DurationMin, Status: r.Status, PriceCents: r.PriceCents, Currency: r.Currency,
			IsIntroSession: r.IsIntroSession, CounterpartName: r.CounterpartName,
		})
	}
	return out, nil
}

// EarningsFor sums the therapist's stored payout cents for confirmed or
// completed bookings that are paid or covered. Delivered is completed or
// already started. The sum is integer arithmetic on stored cents; nothing is
// recomputed from a price.
func (s *Service) EarningsFor(ctx context.Context, userID uuid.UUID) (Earnings, error) {
	t, err := s.therapistByUser(ctx, userID)
	if err != nil {
		return Earnings{}, err
	}
	var rows []model.Booking
	err = s.db.WithContext(ctx).Select("starts_at", "status", "therapist_payout_cents", "currency").
		Where("therapist_id = ? AND status IN ? AND payment_status IN ?", t.ID,
			[]string{statusConfirmed, "completed"}, []string{"paid", "covered"}).
		Order("starts_at ASC, id ASC").Find(&rows).Error
	if err != nil {
		return Earnings{}, s.store("earnings", err)
	}
	now := s.now()
	out := Earnings{Currency: "USD"}
	if len(rows) > 0 {
		out.Currency = rows[0].Currency
	}
	for _, r := range rows {
		if r.Status == "completed" || !r.StartsAt.After(now) {
			out.DeliveredCents += int64(r.TherapistPayoutCents)
		} else {
			out.UpcomingCents += int64(r.TherapistPayoutCents)
		}
	}
	return out, nil
}

// Booking returns one booking to a participant: its client, or its therapist.
// Anyone else, including an admin, gets not_found.
func (s *Service) Booking(ctx context.Context, userID uuid.UUID, role, id string) (BookingView, error) {
	bookingID, err := uuid.Parse(id)
	if err != nil {
		return BookingView{}, ErrNotFound
	}
	var b model.Booking
	if err := s.db.WithContext(ctx).Where("id = ?", bookingID).Take(&b).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return BookingView{}, ErrNotFound
		}
		return BookingView{}, s.store("booking_read", err)
	}
	var owner struct{ UserID uuid.UUID }
	var table string
	var profileID uuid.UUID
	switch role {
	case "client":
		table, profileID = "client_profiles", b.ClientID
	case "therapist":
		table, profileID = "therapist_profiles", b.TherapistID
	default:
		return BookingView{}, ErrNotFound
	}
	if err := s.db.WithContext(ctx).Table(table).Select("user_id").Where("id = ?", profileID).Take(&owner).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return BookingView{}, ErrNotFound
		}
		return BookingView{}, s.store("booking_owner", err)
	}
	if owner.UserID != userID {
		return BookingView{}, ErrNotFound
	}
	view := BookingView{
		ID: b.ID.String(), ClientID: b.ClientID.String(), TherapistID: b.TherapistID.String(),
		StartsAt: rfc3339(b.StartsAt), StartsAtMs: b.StartsAt.UnixMilli(), DurationMin: b.DurationMin,
		Format: b.Format, Status: b.Status, PriceCents: b.PriceCents, Currency: b.Currency,
		IsIntroSession: b.IsIntroSession, VideoRoomURL: b.VideoRoomURL, PaymentStatus: b.PaymentStatus,
		GiftCreditCents: b.GiftCreditCents, PlatformFeeCents: b.PlatformFeeCents,
		TherapistPayoutCents: b.TherapistPayoutCents, LateCancelled: b.LateCancelled,
	}
	if b.PackageID != nil {
		v := b.PackageID.String()
		view.PackageID = &v
	}
	if b.SubscriptionID != nil {
		v := b.SubscriptionID.String()
		view.SubscriptionID = &v
	}
	return view, nil
}
