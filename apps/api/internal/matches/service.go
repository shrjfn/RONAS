// Package matches lists the therapists a client can choose from and records the choice.
// The deterministic filter and score come from the matching domain package. There
// is no jurisdiction or license-country filter: the current app has none.
package matches

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/ronas/api/internal/pricing"
	"log/slog"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/domain/matching"
	"github.com/ronas/api/internal/domain/onboarding"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/domain/vetting"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

var (
	// ErrNoProfile means the caller has no client profile yet.
	ErrNoProfile = errors.New("no_profile")
	// ErrInvalid is a selection that is not an approved therapist.
	ErrInvalid = errors.New("invalid")
	// ErrStore is a database failure. It carries no cause.
	ErrStore = errors.New("matches store")
)

// Options configures the optional model reorder. An empty APIKey skips it.
// Ranker is the interface the Anthropic client implements; tests pass a fake.
type Options struct {
	APIKey string
	Model  string
	Ranker matching.Ranker
	Log    *slog.Logger
}

// OpenTimes answers whether a therapist has a bookable slot right now. The
// bookings service implements it; it is bound after both services exist.
type OpenTimes interface {
	HasOpenTime(ctx context.Context, therapist model.TherapistProfile) (bool, error)
}

// Service reads profiles and writes the selected therapist.
type Service struct {
	db        *gorm.DB
	opts      Options
	log       *slog.Logger
	now       func() time.Time
	openTimes OpenTimes
}

// NewService binds the database.
func NewService(gdb *gorm.DB, opts Options) (*Service, error) {
	if gdb == nil {
		return nil, errors.New("matches database is required")
	}
	log := opts.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Service{db: gdb, opts: opts, log: log, now: func() time.Time { return time.Now().UTC() }}, nil
}

// BindOpenTimes turns on the fallback list: approved therapists outside the
// client's match who have open time. Unbound, the fallback is empty.
func (s *Service) BindOpenTimes(o OpenTimes) { s.openTimes = o }

// Match is one candidate in the response.
type Match struct {
	TherapistID       string   `json:"therapistId"`
	Name              string   `json:"name"`
	NameFa            *string  `json:"nameFa"`
	Headline          *string  `json:"headline"`
	HeadlineFa        *string  `json:"headlineFa"`
	Bio               *string  `json:"bio"`
	BioFa             *string  `json:"bioFa"`
	Specialties       []string `json:"specialties"`
	Dialects          []string `json:"dialects"`
	Approaches        []string `json:"approaches"`
	SessionPriceCents int64    `json:"sessionPriceCents"`
	Currency          string   `json:"currency"`
	Timezone          string   `json:"timezone"`
	Score             float64  `json:"score"`
	SharedConcerns    []string `json:"sharedConcerns"`
}

// Result is GET /matches. Others are the approved therapists who did not pass
// the match filter but have open time, so a client is never left with nobody
// to book. They come after the matches, never reach the model, and keep the
// filter's ranking out of it: most shared concerns first, then the oldest.
type Result struct {
	Matches             []Match
	Others              []Match
	SelectedTherapistID *string
	IntroMode           string
}

type therapistRow struct {
	model.TherapistProfile
	UserName string `gorm:"column:user_name"`
}

// Find filters approved therapists by dialect and price cap, scores them, and
// lets the model reorder only when it returns an exact permutation. The model
// request carries concerns and dialect only: no name, email, or phone.
func (s *Service) Find(ctx context.Context, userID uuid.UUID) (Result, error) {
	var profile model.ClientProfile
	if err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Result{}, ErrNoProfile
		}
		return Result{}, s.store("matches_profile", err)
	}

	var rows []therapistRow
	err := s.db.WithContext(ctx).Table("therapist_profiles AS tp").
		Select(`tp.*, u.name AS user_name`).
		Joins(`JOIN "user" AS u ON u.id = tp.user_id`).
		Where("tp.vetting_status = ?", vetting.StatusApproved).
		Order("tp.created_at ASC, tp.id ASC").
		Scan(&rows).Error
	if err != nil {
		return Result{}, s.store("matches_therapists", err)
	}
	var singlePlan model.PricingPlan
	centralPrice := payments.ListSessionPriceCents
	if err := s.db.WithContext(ctx).Where("type = ? AND active = ?", "session", true).Order("created_at desc").Take(&singlePlan).Error; err == nil && singlePlan.PriceCents > 0 {
		centralPrice = int64(singlePlan.PriceCents)
	}

	// The admin pricing settings: the same discount the booking charges and the
	// same caps the intake shows.
	tiers := pricing.Tiers(ctx, s.db)
	// Approaches are shown, not scored: the engine and the model never see them.
	approaches := make(map[string][]string, len(rows))
	therapists := make([]matching.Therapist, 0, len(rows))
	for _, row := range rows {
		price := centralPrice
		if price <= 0 {
			price = int64(row.SessionPriceCents)
		}
		// The budget cap is checked against what this client would pay, after
		// the sliding-scale discount. Every therapist shares the central price,
		// so comparing the list price would hide everyone from the reduced and
		// sliding tiers whenever the list price is above their cap.
		if discounted, err := tiers.Apply(price, profile.BudgetTier); err == nil {
			price = discounted
		}
		approaches[row.ID.String()] = stringList(row.Approaches)
		therapists = append(therapists, matching.Therapist{
			ID:                row.ID.String(),
			Name:              row.UserName,
			NameFa:            row.NameFa,
			Headline:          row.Headline,
			HeadlineFa:        row.HeadlineFa,
			Bio:               row.Bio,
			BioFa:             row.BioFa,
			Specialties:       stringList(row.Specialties),
			Dialects:          stringList(row.Dialects),
			SessionPriceCents: price,
			Currency:          row.Currency,
			Timezone:          row.Timezone,
			VettingStatus:     row.VettingStatus,
		})
	}
	needs := matching.ClientNeeds{
		Concerns:         stringList(profile.Concerns),
		PreferredDialect: profile.PreferredDialect,
		BudgetTier:       profile.BudgetTier,
		Timezone:         profile.Timezone,
	}
	// The model reorder sends the client's concerns to a third party, so it
	// runs only while health-data consent is given; otherwise keywords alone.
	apiKey, ranker := s.opts.APIKey, s.opts.Ranker
	if !s.healthConsent(ctx, userID) {
		apiKey, ranker = "", nil
	}
	candidates := matching.FindMatches(ctx, needs, therapists, matching.Options{
		APIKey:           apiKey,
		Model:            s.opts.Model,
		Ranker:           ranker,
		RequireUniqueIDs: true,
		MaxPriceCents:    tiers.MaxPriceCents,
	})

	out := make([]Match, 0, len(candidates))
	for _, c := range candidates {
		clientPrice := c.SessionPriceCents // already discounted above
		out = append(out, Match{
			TherapistID: c.TherapistID, Name: c.Name, NameFa: c.NameFa,
			Headline: c.Headline, HeadlineFa: c.HeadlineFa, Bio: c.Bio, BioFa: c.BioFa,
			Specialties: nonNil(c.Specialties), Dialects: nonNil(c.Dialects), Approaches: nonNil(approaches[c.TherapistID]),
			SessionPriceCents: clientPrice, Currency: c.Currency, Timezone: c.Timezone,
			Score: c.Score, SharedConcerns: nonNil(c.SharedConcerns),
		})
	}

	others := s.others(ctx, rows, therapists, approaches, candidates, needs.Concerns)

	var used int64
	err = s.db.WithContext(ctx).Model(&model.Booking{}).
		Where("client_id = ? AND is_intro_session = ? AND status IN ?", profile.ID, true,
			[]string{"pending", "confirmed", "completed"}).
		Count(&used).Error
	if err != nil {
		return Result{}, s.store("matches_intro", err)
	}
	result := Result{
		Matches: out,
		Others:  others,
		IntroMode: onboarding.IntroBookingMode(onboarding.IntroState{
			IntroOfferAnsweredAt: profile.IntroOfferAnsweredAt,
			IntroSessionOptIn:    profile.IntroSessionOptIn,
			Used:                 used > 0,
		}, ""),
	}
	if profile.SelectedTherapistID != nil {
		id := profile.SelectedTherapistID.String()
		result.SelectedTherapistID = &id
	}
	return result, nil
}

// others lists the approved therapists outside the candidates who have open
// time. rows and therapists are parallel; prices are already discounted. A
// failed availability read leaves that therapist out: the fallback is a
// convenience and never fails the matches list.
func (s *Service) others(ctx context.Context, rows []therapistRow, therapists []matching.Therapist,
	approaches map[string][]string, candidates []matching.Candidate, concerns []string) []Match {
	out := []Match{}
	if s.openTimes == nil {
		return out
	}
	matched := make(map[string]bool, len(candidates))
	for _, c := range candidates {
		matched[c.TherapistID] = true
	}
	wanted := make(map[string]bool, len(concerns))
	for _, c := range concerns {
		wanted[c] = true
	}
	for i, row := range rows {
		th := therapists[i]
		if matched[th.ID] {
			continue
		}
		open, err := s.openTimes.HasOpenTime(ctx, row.TherapistProfile)
		if err != nil {
			s.log.Error("matches", slog.String("code", "others_open_time"))
			continue
		}
		if !open {
			continue
		}
		shared := []string{}
		for _, sp := range th.Specialties {
			if wanted[sp] {
				shared = append(shared, sp)
			}
		}
		out = append(out, Match{
			TherapistID: th.ID, Name: th.Name, NameFa: th.NameFa,
			Headline: th.Headline, HeadlineFa: th.HeadlineFa, Bio: th.Bio, BioFa: th.BioFa,
			Specialties: nonNil(th.Specialties), Dialects: nonNil(th.Dialects), Approaches: nonNil(approaches[th.ID]),
			SessionPriceCents: th.SessionPriceCents, Currency: th.Currency, Timezone: th.Timezone,
			SharedConcerns: shared,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i].SharedConcerns) > len(out[j].SharedConcerns) })
	return out
}

// Select records the chosen therapist. The id must be an approved therapist;
// client input alone is never trusted. A caller with no profile row still gets
// success, because the update matches no row, as in the current app.
func (s *Service) Select(ctx context.Context, userID uuid.UUID, therapistID string) error {
	id, err := uuid.Parse(therapistID)
	if err != nil {
		return ErrInvalid
	}
	var therapist model.TherapistProfile
	err = s.db.WithContext(ctx).
		Where("id = ? AND vetting_status = ?", id, vetting.StatusApproved).
		Take(&therapist).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalid
		}
		return s.store("select_lookup", err)
	}
	// Progress sharing was agreed for one therapist: choosing another turns it
	// off (the CASE reads the selection before this update).
	if err := s.db.WithContext(ctx).Model(&model.ClientProfile{}).Where("user_id = ?", userID).
		Updates(map[string]any{
			"selected_therapist_id": therapist.ID,
			"share_progress_with_therapist": gorm.Expr(
				"CASE WHEN selected_therapist_id = ? THEN share_progress_with_therapist ELSE false END", therapist.ID),
			"updated_at": s.now(),
		}).Error; err != nil {
		return s.store("select_update", err)
	}
	return nil
}

// healthConsent reports whether the client's latest health_data consent
// event is a grant. A read failure counts as no consent.
func (s *Service) healthConsent(ctx context.Context, userID uuid.UUID) bool {
	var action string
	err := s.db.WithContext(ctx).Model(&model.ConsentEvent{}).Select("action").
		Where("user_id = ? AND kind = ?", userID, "health_data").
		Order("created_at DESC, id DESC").Limit(1).Scan(&action).Error
	return err == nil && action == "granted"
}

// Clear removes the selection. Rematching is one click and penalty-free.
func (s *Service) Clear(ctx context.Context, userID uuid.UUID) error {
	if err := s.db.WithContext(ctx).Model(&model.ClientProfile{}).Where("user_id = ?", userID).
		Updates(map[string]any{"selected_therapist_id": nil, "share_progress_with_therapist": false, "updated_at": s.now()}).Error; err != nil {
		return s.store("select_clear", err)
	}
	return nil
}

func (s *Service) store(code string, err error) error {
	_ = err // the cause can echo values; only the stable code is logged
	s.log.Error("matches", slog.String("code", code))
	return ErrStore
}

func stringList(raw []byte) []string {
	var out []string
	if len(raw) == 0 || json.Unmarshal(raw, &out) != nil {
		return []string{}
	}
	return out
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
