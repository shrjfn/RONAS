// Package groups is facilitated therapy groups: creating one, scheduling its
// sessions, joining and leaving, and the two reads.
//
// A seat is a membership row. A free group seat is active at once. A paid seat
// is pending until its checkout completes, and a pending seat holds a place for
// 30 minutes. Money moves only through the billing registry, so this package
// names no payment provider.
package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/domain/vetting"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/validate"
	"github.com/ronas/api/internal/video"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var (
	// ErrUnauthorized means the caller may not act on this row.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrInvalid is a body or id that fails validation.
	ErrInvalid = errors.New("invalid")
	// ErrNoProfile means the profile row the call needs does not exist.
	ErrNoProfile = errors.New("no_profile")
	// ErrNotFound is a row the caller may not see, or that does not exist.
	ErrNotFound = errors.New("not_found")
	// ErrFull means every seat is taken.
	ErrFull = errors.New("full")
	// ErrPaymentFailed means the checkout could not be started.
	ErrPaymentFailed = errors.New("payment_failed")
	// ErrStore is a database failure. It carries no cause.
	ErrStore = errors.New("groups store")
)

// Tracks are the only group tracks.
var Tracks = []string{"anxiety", "depression", "relationships", "migration"}

const (
	// HoldTTL is how long an unpaid seat is held.
	HoldTTL = 30 * time.Minute
	// holdGrace matches the abandoned-hold sweep, which waits this long past the TTL.
	holdGrace = 5 * time.Minute

	minCapacity     = 2
	maxCapacity     = 12
	defaultCapacity = 8
	maxPriceCents   = 50000
	maxCurriculum   = 16
	defaultDuration = 60
)

// Options wires the collaborators. Registry is required.
type Options struct {
	Registry *billing.Registry
	// Rooms makes the group room. Nil means video is not configured.
	Rooms video.RoomProvider
	// BaseURL is the public web origin for checkout return links.
	BaseURL string
	Log     *slog.Logger
	// Now is the clock. Nil means the wall clock.
	Now func() time.Time
}

// Service holds the use cases.
type Service struct {
	db       *gorm.DB
	registry *billing.Registry
	rooms    video.RoomProvider
	baseURL  string
	log      *slog.Logger
	now      func() time.Time
}

// NewService binds the database and collaborators.
func NewService(gdb *gorm.DB, opts Options) (*Service, error) {
	if gdb == nil {
		return nil, errors.New("groups database is required")
	}
	if opts.Registry == nil {
		return nil, errors.New("groups gateway registry is required")
	}
	s := &Service{db: gdb, registry: opts.Registry, rooms: opts.Rooms, log: opts.Log, now: opts.Now}
	if s.rooms == nil {
		s.rooms = video.None{}
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if s.now == nil {
		s.now = func() time.Time { return time.Now().UTC() }
	}
	s.baseURL = strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if s.baseURL == "" {
		s.baseURL = "http://localhost:3000"
	}
	return s, nil
}

func (s *Service) store(code string, err error) error {
	_ = err // the cause can echo values; only the stable code is logged
	s.log.Error("groups", slog.String("code", code))
	return ErrStore
}

func (s *Service) clientByUser(ctx context.Context, userID uuid.UUID) (model.ClientProfile, error) {
	var p model.ClientProfile
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p, ErrNoProfile
	}
	if err != nil {
		return p, s.store("client_lookup", err)
	}
	return p, nil
}

func (s *Service) therapistByUser(ctx context.Context, userID uuid.UUID) (model.TherapistProfile, error) {
	var p model.TherapistProfile
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p, ErrNoProfile
	}
	if err != nil {
		return p, s.store("therapist_lookup", err)
	}
	return p, nil
}

// approvedTherapist is the caller's profile when vetting approved it. Anyone
// else is unauthorized, as in the source.
func (s *Service) approvedTherapist(ctx context.Context, userID uuid.UUID) (model.TherapistProfile, error) {
	p, err := s.therapistByUser(ctx, userID)
	if errors.Is(err, ErrNoProfile) || (err == nil && p.VettingStatus != vetting.StatusApproved) {
		return model.TherapistProfile{}, ErrUnauthorized
	}
	return p, err
}

// CurriculumItem is one step of a group's program outline.
type CurriculumItem struct {
	Title   string  `json:"title"`
	TitleFa *string `json:"titleFa"`
}

// CreateInput is POST /groups. Pointers mark the fields with defaults.
type CreateInput struct {
	Track         string
	Title         string
	TitleFa       *string
	Description   *string
	DescriptionFa *string
	Capacity      *int
	PriceCents    *int
	Curriculum    []CurriculumItem
}

// optional trims a field and stores an empty one as null. ok is false when it is too long.
func optional(v *string, max int) (*string, bool) {
	if v == nil {
		return nil, true
	}
	t := validate.Trim(*v)
	if utf8Len(t) > max {
		return nil, false
	}
	if t == "" {
		return nil, true
	}
	return &t, true
}

func utf8Len(s string) int { return len([]rune(s)) }

// Create makes a group. Only an approved therapist facilitates, and the price
// is in the currency of that therapist's profile.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, in CreateInput) (uuid.UUID, error) {
	th, err := s.approvedTherapist(ctx, userID)
	if err != nil {
		return uuid.Nil, err
	}
	title := validate.Trim(in.Title)
	titleFa, okFa := optional(in.TitleFa, 120)
	desc, okDesc := optional(in.Description, 1000)
	descFa, okDescFa := optional(in.DescriptionFa, 1000)
	capacity, price := defaultCapacity, 0
	if in.Capacity != nil {
		capacity = *in.Capacity
	}
	if in.PriceCents != nil {
		price = *in.PriceCents
	}
	if !validate.OneOf(in.Track, Tracks) || utf8Len(title) < 3 || utf8Len(title) > 120 ||
		!okFa || !okDesc || !okDescFa ||
		capacity < minCapacity || capacity > maxCapacity || price < 0 || price > maxPriceCents ||
		len(in.Curriculum) > maxCurriculum {
		return uuid.Nil, ErrInvalid
	}
	items := make([]CurriculumItem, 0, len(in.Curriculum))
	for _, it := range in.Curriculum {
		t := validate.Trim(it.Title)
		if utf8Len(t) < 1 || utf8Len(t) > 200 {
			return uuid.Nil, ErrInvalid
		}
		fa, ok := optional(it.TitleFa, 200)
		if !ok {
			return uuid.Nil, ErrInvalid
		}
		items = append(items, CurriculumItem{Title: t, TitleFa: fa})
	}
	curriculum, err := json.Marshal(items)
	if err != nil {
		return uuid.Nil, s.store("curriculum_encode", err)
	}
	g := model.TherapyGroup{
		ID: uuid.New(), FacilitatorID: th.ID, Track: in.Track, Title: title, TitleFa: titleFa,
		Description: desc, DescriptionFa: descFa, Capacity: int32(capacity), PriceCents: int32(price),
		Currency: th.Currency, Curriculum: datatypes.JSON(curriculum), IsOpen: true, CreatedAt: s.now(),
	}
	if err := s.db.WithContext(ctx).Create(&g).Error; err != nil {
		return uuid.Nil, s.store("group_insert", err)
	}
	return g.ID, nil
}

// ScheduleInput is POST /groups/{id}/sessions.
type ScheduleInput struct {
	StartsAtMs  *int64
	DurationMin *int
}

// Schedule adds a session to a group the caller facilitates and gives it a
// room through the room provider. A room that cannot be made still leaves the
// session, with no URL; the session page then says video is unavailable.
func (s *Service) Schedule(ctx context.Context, userID uuid.UUID, groupID string, in ScheduleInput) error {
	th, err := s.approvedTherapist(ctx, userID)
	if err != nil {
		return err
	}
	id, parseErr := uuid.Parse(groupID)
	duration := defaultDuration
	if in.DurationMin != nil {
		duration = *in.DurationMin
	}
	if parseErr != nil || in.StartsAtMs == nil || *in.StartsAtMs <= 0 || duration < 30 || duration > 120 {
		return ErrInvalid
	}
	startsAt := time.UnixMilli(*in.StartsAtMs).UTC()
	if !startsAt.After(s.now()) {
		return ErrInvalid
	}
	var group model.TherapyGroup
	err = s.db.WithContext(ctx).Where("id = ? AND facilitator_id = ?", id, th.ID).Take(&group).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrUnauthorized
	}
	if err != nil {
		return s.store("group_lookup", err)
	}
	var roomURL *string
	if room, err := s.rooms.CreateRoom(ctx, video.RoomRequest{StartsAt: startsAt, DurationMin: duration, Format: video.FormatGroup}); err == nil && room != nil && room.URL != "" {
		u := room.URL
		roomURL = &u
	}
	session := model.GroupSession{
		ID: uuid.New(), GroupID: group.ID, StartsAt: startsAt, DurationMin: int32(duration),
		VideoRoomURL: roomURL, Status: "scheduled", CreatedAt: s.now(),
	}
	if err := s.db.WithContext(ctx).Create(&session).Error; err != nil {
		return s.store("session_insert", err)
	}
	return nil
}

// JoinRequest is POST /groups/{id}/join.
type JoinRequest struct {
	Gateway *string
	Locale  string
}

// JoinResult is the outcome of a join. CheckoutURL is empty when the seat is
// active already.
type JoinResult struct {
	CheckoutURL string
	Gateway     string
}

// seatCutoff is the oldest pending seat that still holds a place. A hold older
// than this lost its checkout, whether or not a webhook or sweep has deleted it yet.
func (s *Service) seatCutoff() time.Time { return s.now().Add(-(HoldTTL + holdGrace)) }

// seatsTaken counts the places in use: active members and fresh pending seats,
// not counting the caller's own row.
func (s *Service) seatsTaken(tx *gorm.DB, groupID, exceptClient uuid.UUID) (int64, error) {
	var n int64
	err := tx.Model(&model.GroupMembership{}).
		Where("group_id = ? AND client_id <> ? AND (status = ? OR joined_at > ?)", groupID, exceptClient, "active", s.seatCutoff()).
		Count(&n).Error
	return n, err
}

// Join gives the client a seat. Capacity is judged under a per-group lock, and
// a pending paid seat counts against it. A price of 0 activates at once with
// payment_provider none. A priced group holds the seat pending and returns the
// gateway's checkout URL; a gateway that takes no charge activates it.
func (s *Service) Join(ctx context.Context, userID uuid.UUID, groupID string, req JoinRequest) (JoinResult, error) {
	gid, parseErr := uuid.Parse(groupID)
	if parseErr != nil {
		return JoinResult{}, ErrInvalid
	}
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return JoinResult{}, err
	}
	var group model.TherapyGroup
	err = s.db.WithContext(ctx).Where("id = ? AND is_open = ?", gid, true).Take(&group).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return JoinResult{}, ErrInvalid
	}
	if err != nil {
		return JoinResult{}, s.store("group_lookup", err)
	}

	var gw billing.Gateway
	provider := "none"
	if group.PriceCents > 0 {
		requested := ""
		if req.Gateway != nil {
			requested = *req.Gateway
		}
		gw, err = s.registry.Resolve(ctx, requested)
		if errors.Is(err, billing.ErrGatewayUnavailable) {
			return JoinResult{}, billing.ErrGatewayUnavailable
		}
		if err != nil {
			return JoinResult{}, s.store("gateway_resolve", err)
		}
		provider = billing.StoredProvider(gw.ID())
	}

	var membership model.GroupMembership
	created, already := false, false
	var verdict error
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "group:"+gid.String()).Error; err != nil {
			return err
		}
		err := tx.Where("group_id = ? AND client_id = ?", gid, client.ID).Take(&membership).Error
		exists := err == nil
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if exists && membership.Status == "active" {
			already = true
			return nil
		}
		taken, err := s.seatsTaken(tx, gid, client.ID)
		if err != nil {
			return err
		}
		if taken >= int64(group.Capacity) {
			verdict = ErrFull
			return nil
		}
		now := s.now()
		if group.PriceCents == 0 {
			if exists {
				return tx.Model(&membership).Updates(map[string]any{"status": "active", "payment_provider": "none", "joined_at": now}).Error
			}
			membership = model.GroupMembership{ID: uuid.New(), GroupID: gid, ClientID: client.ID, Status: "active", PaymentProvider: "none", JoinedAt: now}
			return tx.Create(&membership).Error
		}
		if exists {
			// A fresh checkout is about to start, so the hold starts over.
			return tx.Model(&membership).Updates(map[string]any{"payment_provider": provider, "joined_at": now}).Error
		}
		created = true
		membership = model.GroupMembership{ID: uuid.New(), GroupID: gid, ClientID: client.ID, Status: "pending", PaymentProvider: provider, JoinedAt: now}
		return tx.Create(&membership).Error
	})
	if err != nil {
		return JoinResult{}, s.store("join_tx", err)
	}
	if verdict != nil {
		return JoinResult{}, verdict
	}
	if already || group.PriceCents == 0 {
		return JoinResult{}, nil
	}
	return s.checkout(ctx, gw, group, membership, client, userID, req, created)
}

// checkout starts payment for a pending seat. A failure frees a seat this call
// made; a seat that was already pending is left for its own checkout to settle.
func (s *Service) checkout(ctx context.Context, gw billing.Gateway, group model.TherapyGroup, m model.GroupMembership, client model.ClientProfile, userID uuid.UUID, req JoinRequest, created bool) (JoinResult, error) {
	release := func() {
		if !created {
			return
		}
		bg := context.WithoutCancel(ctx)
		if err := s.db.WithContext(bg).Where("id = ? AND status = ?", m.ID, "pending").Delete(&model.GroupMembership{}).Error; err != nil {
			_ = s.store("release_seat", err)
		}
	}
	var user model.User
	if err := s.db.WithContext(ctx).Select("email").Where("id = ?", userID).Take(&user).Error; err != nil {
		release()
		return JoinResult{}, s.store("user_lookup", err)
	}
	var facilitator model.TherapistProfile
	if err := s.db.WithContext(ctx).Where("id = ?", group.FacilitatorID).Take(&facilitator).Error; err != nil {
		release()
		return JoinResult{}, s.store("facilitator_lookup", err)
	}
	split, err := payments.ComputePayoutSplit(int64(group.PriceCents), payments.PlatformFeeBps)
	if err != nil {
		release()
		return JoinResult{}, s.store("group_split", err)
	}
	locale := req.Locale
	if locale != "en" {
		locale = "fa"
	}
	checkout := billing.Checkout{
		Kind: billing.KindGroup, GroupMembershipID: m.ID.String(), ClientID: client.ID.String(),
		CustomerID: derefStr(client.StripeCustomerID), ClientEmail: user.Email,
		Description: "Group program enrollment", AmountCents: int64(group.PriceCents), Currency: group.Currency,
		PlatformFeeCents: split.PlatformFeeCents, TherapistPayoutCents: split.TherapistPayoutCents,
		Locale:     locale,
		SuccessURL: fmt.Sprintf("%s/%s/groups/%s?enrolled=1", s.baseURL, locale, group.ID),
		CancelURL:  fmt.Sprintf("%s/%s/groups", s.baseURL, locale),
		ExpiresAt:  s.now().Add(HoldTTL),
	}
	if facilitator.PayoutsEnabled && facilitator.StripeAccountID != nil {
		checkout.PayoutAccountID = *facilitator.StripeAccountID
	}
	res, err := gw.CreateCheckout(ctx, checkout)
	if err != nil {
		release()
		if errors.Is(err, billing.ErrGatewayUnavailable) {
			return JoinResult{}, billing.ErrGatewayUnavailable
		}
		return JoinResult{}, ErrPaymentFailed
	}
	if res.Confirmed {
		// No charge is taken: the seat is active now.
		if err := s.db.WithContext(ctx).Model(&model.GroupMembership{}).Where("id = ?", m.ID).
			Update("status", "active").Error; err != nil {
			return JoinResult{}, s.store("confirm_seat", err)
		}
		return JoinResult{}, nil
	}
	if res.CheckoutURL == "" {
		release()
		return JoinResult{}, ErrPaymentFailed
	}
	if col, _ := billing.ProviderColumns(gw.ID()); col != "" && res.ProviderRef != "" {
		if err := s.db.WithContext(ctx).Model(&model.GroupMembership{}).Where("id = ?", m.ID).Update(col, res.ProviderRef).Error; err != nil {
			release()
			return JoinResult{}, s.store("checkout_ref", err)
		}
	}
	return JoinResult{CheckoutURL: res.CheckoutURL, Gateway: gw.ID()}, nil
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Leave deletes the caller's seat, active or pending, which frees the place.
// It succeeds when there was no seat.
func (s *Service) Leave(ctx context.Context, userID uuid.UUID, groupID string) error {
	gid, parseErr := uuid.Parse(groupID)
	if parseErr != nil {
		return ErrInvalid
	}
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Where("group_id = ? AND client_id = ?", gid, client.ID).Delete(&model.GroupMembership{}).Error; err != nil {
		return s.store("leave", err)
	}
	return nil
}
