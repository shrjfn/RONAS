package care

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/video"
	"gorm.io/gorm"
)

// JoinResult is the body of a token route. Token is nil when video is not
// configured, the room has no URL, or minting failed; the page then says video
// is unavailable and does not treat it as an error. Dev is true when the
// provider has no credentials.
type JoinResult struct {
	Token   *string
	RoomURL *string
	Dev     bool
}

// SessionToken mints a token for a confirmed 1:1 booking. Only the booking's
// client or its therapist may ask. A caller who is neither, or a booking that is
// not confirmed, is not_found. Outside the join window is outside_window.
func (s *Service) SessionToken(ctx context.Context, userID uuid.UUID, role, bookingID string) (JoinResult, error) {
	id, err := uuid.Parse(bookingID)
	if err != nil {
		return JoinResult{}, ErrNotFound
	}
	var b model.Booking
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&b).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return JoinResult{}, ErrNotFound
		}
		return JoinResult{}, s.store("booking_lookup", err)
	}
	owner := role == "therapist"
	switch role {
	case "client":
		p, err := s.clientByUser(ctx, userID)
		if err != nil || p.ID != b.ClientID {
			return JoinResult{}, notFoundOr(err)
		}
	case "therapist":
		p, err := s.therapistByUser(ctx, userID)
		if err != nil || p.ID != b.TherapistID {
			return JoinResult{}, notFoundOr(err)
		}
	default:
		return JoinResult{}, ErrNotFound
	}
	if b.Status != "confirmed" {
		return JoinResult{}, ErrNotFound
	}
	if !video.InJoinWindow(b.StartsAt, int(b.DurationMin), s.now()) {
		return JoinResult{}, ErrOutsideWindow
	}
	// Only a session whose money is in may start: an unpaid bank transfer, a
	// refund, or an open chargeback keeps the room closed for both sides.
	if b.PaymentStatus != "paid" && b.PaymentStatus != "covered" {
		return JoinResult{}, ErrPaymentRequired
	}
	name, err := s.userName(ctx, userID)
	if err != nil {
		return JoinResult{}, err
	}
	join := video.Mint(ctx, s.rooms, b.VideoRoomURL, name, owner, video.TokenExpiry(b.StartsAt, int(b.DurationMin)))
	return JoinResult{Token: join.Token, RoomURL: b.VideoRoomURL, Dev: join.Dev}, nil
}

// notFoundOr turns a missing profile into not_found, since a caller with no
// profile is not a participant. A store failure stays one.
func notFoundOr(err error) error {
	if err == nil || errors.Is(err, ErrNoProfile) {
		return ErrNotFound
	}
	return err
}

func (s *Service) userName(ctx context.Context, userID uuid.UUID) (string, error) {
	var u model.User
	if err := s.db.WithContext(ctx).Select("name").Where("id = ?", userID).Take(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrUnauthorized
		}
		return "", s.store("user_lookup", err)
	}
	return u.Name, nil
}

// GroupSessionToken mints a token for a scheduled group session. Only an active
// member or the group's facilitator may ask; the facilitator is the room owner.
func (s *Service) GroupSessionToken(ctx context.Context, userID uuid.UUID, role, sessionID string) (JoinResult, error) {
	id, err := uuid.Parse(sessionID)
	if err != nil {
		return JoinResult{}, ErrNotFound
	}
	var gs model.GroupSession
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&gs).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return JoinResult{}, ErrNotFound
		}
		return JoinResult{}, s.store("group_session_lookup", err)
	}
	var group model.TherapyGroup
	if err := s.db.WithContext(ctx).Where("id = ?", gs.GroupID).Take(&group).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return JoinResult{}, ErrNotFound
		}
		return JoinResult{}, s.store("group_lookup", err)
	}
	owner := false
	switch role {
	case "therapist":
		p, err := s.therapistByUser(ctx, userID)
		if err != nil || p.ID != group.FacilitatorID {
			return JoinResult{}, notFoundOr(err)
		}
		owner = true
	case "client":
		p, err := s.clientByUser(ctx, userID)
		if err != nil {
			return JoinResult{}, notFoundOr(err)
		}
		var n int64
		if err := s.db.WithContext(ctx).Model(&model.GroupMembership{}).
			Where("group_id = ? AND client_id = ? AND status = ?", group.ID, p.ID, "active").Count(&n).Error; err != nil {
			return JoinResult{}, s.store("membership_lookup", err)
		}
		if n == 0 {
			return JoinResult{}, ErrNotFound
		}
	default:
		return JoinResult{}, ErrNotFound
	}
	if gs.Status != "scheduled" {
		return JoinResult{}, ErrNotFound
	}
	if !video.InJoinWindow(gs.StartsAt, int(gs.DurationMin), s.now()) {
		return JoinResult{}, ErrOutsideWindow
	}
	name, err := s.userName(ctx, userID)
	if err != nil {
		return JoinResult{}, err
	}
	join := video.Mint(ctx, s.rooms, gs.VideoRoomURL, name, owner, video.TokenExpiry(gs.StartsAt, int(gs.DurationMin)))
	return JoinResult{Token: join.Token, RoomURL: gs.VideoRoomURL, Dev: join.Dev}, nil
}
