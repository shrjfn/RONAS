package groups

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// GroupView is a group as its facilitator and members see it.
type GroupView struct {
	ID            string           `json:"id"`
	Track         string           `json:"track"`
	Title         string           `json:"title"`
	TitleFa       *string          `json:"titleFa"`
	Description   *string          `json:"description"`
	DescriptionFa *string          `json:"descriptionFa"`
	Capacity      int32            `json:"capacity"`
	PriceCents    int32            `json:"priceCents"`
	Currency      string           `json:"currency"`
	IsOpen        bool             `json:"isOpen"`
	Curriculum    []CurriculumItem `json:"curriculum"`
	CreatedAt     string           `json:"createdAt"`
}

// OpenGroup is a row of the browse list.
type OpenGroup struct {
	ID                string           `json:"id"`
	Track             string           `json:"track"`
	Title             string           `json:"title"`
	TitleFa           *string          `json:"titleFa"`
	Description       *string          `json:"description"`
	DescriptionFa     *string          `json:"descriptionFa"`
	Capacity          int32            `json:"capacity"`
	PriceCents        int32            `json:"priceCents"`
	Currency          string           `json:"currency"`
	Curriculum        []CurriculumItem `json:"curriculum"`
	MemberCount       int64            `json:"memberCount"`
	FacilitatorName   string           `json:"facilitatorName"`
	FacilitatorNameFa *string          `json:"facilitatorNameFa"`
	IsMember          bool             `json:"isMember"`
	NextSessionAt     *string          `json:"nextSessionAt"`
}

// SessionView is one upcoming group session.
type SessionView struct {
	ID           string  `json:"id"`
	StartsAt     string  `json:"startsAt"`
	StartsAtMs   int64   `json:"startsAtMs"`
	DurationMin  int32   `json:"durationMin"`
	Status       string  `json:"status"`
	VideoRoomURL *string `json:"videoRoomUrl"`
}

// Listing is GET /groups. Facilitated is empty for a client.
type Listing struct {
	Open        []OpenGroup
	Facilitated []GroupView
}

// Detail is GET /groups/{id}.
type Detail struct {
	Group         GroupView
	Sessions      []SessionView
	IsMember      bool
	IsFacilitator bool
}

func curriculumOf(raw []byte) []CurriculumItem {
	items := []CurriculumItem{}
	if len(raw) == 0 || json.Unmarshal(raw, &items) != nil || items == nil {
		return []CurriculumItem{}
	}
	return items
}

func viewOf(g model.TherapyGroup) GroupView {
	return GroupView{
		ID: g.ID.String(), Track: g.Track, Title: g.Title, TitleFa: g.TitleFa, Description: g.Description,
		DescriptionFa: g.DescriptionFa, Capacity: g.Capacity, PriceCents: g.PriceCents, Currency: g.Currency,
		IsOpen: g.IsOpen, Curriculum: curriculumOf(g.Curriculum), CreatedAt: rfc3339(g.CreatedAt),
	}
}

func rfc3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// List is the browse list of open groups and, for a therapist, their own. A
// therapist is passed as no client, so no row is marked as joined. A caller with
// neither role is unauthorized.
func (s *Service) List(ctx context.Context, userID uuid.UUID, role string) (Listing, error) {
	var clientID *uuid.UUID
	out := Listing{Open: []OpenGroup{}, Facilitated: []GroupView{}}
	var th *model.TherapistProfile
	switch role {
	case "client":
		c, err := s.clientByUser(ctx, userID)
		if err != nil {
			return out, err
		}
		clientID = &c.ID
	case "therapist":
		p, err := s.therapistByUser(ctx, userID)
		if err != nil {
			return out, err
		}
		th = &p
	default:
		return out, ErrUnauthorized
	}

	var rows []struct {
		model.TherapyGroup
		FacilitatorName   string
		FacilitatorNameFa *string
	}
	err := s.db.WithContext(ctx).Table("therapy_groups AS g").
		Select("g.*, u.name AS facilitator_name, t.name_fa AS facilitator_name_fa").
		Joins("JOIN therapist_profiles t ON t.id = g.facilitator_id").
		Joins(`JOIN "user" u ON u.id = t.user_id`).
		Where("g.is_open = ?", true).Order("g.created_at DESC, g.id DESC").Scan(&rows).Error
	if err != nil {
		return out, s.store("groups_list", err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	counts, joined, next, err := s.listFacts(ctx, ids, clientID)
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		item := OpenGroup{
			ID: r.ID.String(), Track: r.Track, Title: r.Title, TitleFa: r.TitleFa, Description: r.Description,
			DescriptionFa: r.DescriptionFa, Capacity: r.Capacity, PriceCents: r.PriceCents, Currency: r.Currency,
			Curriculum: curriculumOf(r.Curriculum), MemberCount: counts[r.ID],
			FacilitatorName: r.FacilitatorName, FacilitatorNameFa: r.FacilitatorNameFa, IsMember: joined[r.ID],
		}
		if at, ok := next[r.ID]; ok {
			v := rfc3339(at)
			item.NextSessionAt = &v
		}
		out.Open = append(out.Open, item)
	}
	if th != nil {
		var own []model.TherapyGroup
		if err := s.db.WithContext(ctx).Where("facilitator_id = ?", th.ID).Order("created_at DESC, id DESC").Find(&own).Error; err != nil {
			return out, s.store("facilitated_list", err)
		}
		for _, g := range own {
			out.Facilitated = append(out.Facilitated, viewOf(g))
		}
	}
	return out, nil
}

// listFacts gathers, for a set of groups, the seats in use, which ones the
// client is an active member of, and each group's next scheduled session.
func (s *Service) listFacts(ctx context.Context, ids []uuid.UUID, clientID *uuid.UUID) (map[uuid.UUID]int64, map[uuid.UUID]bool, map[uuid.UUID]time.Time, error) {
	counts, joined, next := map[uuid.UUID]int64{}, map[uuid.UUID]bool{}, map[uuid.UUID]time.Time{}
	if len(ids) == 0 {
		return counts, joined, next, nil
	}
	var seats []struct {
		GroupID uuid.UUID
		N       int64
	}
	if err := s.db.WithContext(ctx).Model(&model.GroupMembership{}).Select("group_id, COUNT(*) AS n").
		Where("group_id IN ? AND (status = ? OR joined_at > ?)", ids, "active", s.seatCutoff()).
		Group("group_id").Scan(&seats).Error; err != nil {
		return nil, nil, nil, s.store("seat_counts", err)
	}
	for _, r := range seats {
		counts[r.GroupID] = r.N
	}
	if clientID != nil {
		var mine []uuid.UUID
		if err := s.db.WithContext(ctx).Model(&model.GroupMembership{}).
			Where("group_id IN ? AND client_id = ? AND status = ?", ids, *clientID, "active").Pluck("group_id", &mine).Error; err != nil {
			return nil, nil, nil, s.store("my_seats", err)
		}
		for _, id := range mine {
			joined[id] = true
		}
	}
	var upcoming []struct {
		GroupID uuid.UUID
		FirstAt time.Time
	}
	if err := s.db.WithContext(ctx).Model(&model.GroupSession{}).Select("group_id, MIN(starts_at) AS first_at").
		Where("group_id IN ? AND status = ? AND starts_at >= ?", ids, "scheduled", s.now()).
		Group("group_id").Scan(&upcoming).Error; err != nil {
		return nil, nil, nil, s.store("next_sessions", err)
	}
	for _, r := range upcoming {
		next[r.GroupID] = r.FirstAt
	}
	return counts, joined, next, nil
}

// Group is the detail page's read. Only an active member or the facilitator may
// see a group; anyone else, including a signed-in non-member, gets not_found.
// Sessions are scheduled ones from one hour ago forward.
func (s *Service) Group(ctx context.Context, userID uuid.UUID, role, groupID string) (Detail, error) {
	gid, parseErr := uuid.Parse(groupID)
	if parseErr != nil {
		return Detail{}, ErrNotFound
	}
	var g model.TherapyGroup
	if err := s.db.WithContext(ctx).Where("id = ?", gid).Take(&g).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Detail{}, ErrNotFound
		}
		return Detail{}, s.store("group_lookup", err)
	}
	var isMember, isFacilitator bool
	switch role {
	case "therapist":
		p, err := s.therapistByUser(ctx, userID)
		if errors.Is(err, ErrNoProfile) {
			return Detail{}, ErrNotFound
		}
		if err != nil {
			return Detail{}, err
		}
		isFacilitator = p.ID == g.FacilitatorID
	case "client":
		c, err := s.clientByUser(ctx, userID)
		if errors.Is(err, ErrNoProfile) {
			return Detail{}, ErrNotFound
		}
		if err != nil {
			return Detail{}, err
		}
		var n int64
		if err := s.db.WithContext(ctx).Model(&model.GroupMembership{}).
			Where("group_id = ? AND client_id = ? AND status = ?", g.ID, c.ID, "active").Count(&n).Error; err != nil {
			return Detail{}, s.store("membership_lookup", err)
		}
		isMember = n > 0
	}
	if !isMember && !isFacilitator {
		return Detail{}, ErrNotFound
	}
	var rows []model.GroupSession
	if err := s.db.WithContext(ctx).
		Where("group_id = ? AND status = ? AND starts_at >= ?", g.ID, "scheduled", s.now().Add(-time.Hour)).
		Order("starts_at ASC, id ASC").Find(&rows).Error; err != nil {
		return Detail{}, s.store("sessions_list", err)
	}
	sessions := make([]SessionView, len(rows))
	for i, r := range rows {
		sessions[i] = SessionView{
			ID: r.ID.String(), StartsAt: rfc3339(r.StartsAt), StartsAtMs: r.StartsAt.UnixMilli(),
			DurationMin: r.DurationMin, Status: r.Status, VideoRoomURL: r.VideoRoomURL,
		}
	}
	return Detail{Group: viewOf(g), Sessions: sessions, IsMember: isMember, IsFacilitator: isFacilitator}, nil
}
