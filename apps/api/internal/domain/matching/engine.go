// Package matching ranks an in-memory therapist list.
// Filter order is approved, then dialect, then the budget price cap, then score.
// A model id list is kept only when it passes the same check as engine.ts:
// same length as the candidate set, and every id is in that set.
// That check accepts duplicate ids. The Vitest file marks the stricter
// permutation as test.fails. This package does not tighten it.
package matching

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/ronas/api/internal/domain/onboarding"
)

// DefaultMatchingModel is used when Options.Model is empty.
const DefaultMatchingModel = "claude-sonnet-5"

const rankMaxTokens = 1024

const rankSystem = "You rank therapists for a Persian-diaspora therapy platform. Rank ONLY the given candidate ids by fit to the client's concerns, considering cultural and linguistic nuance in the profiles. Return every id exactly once."

// Therapist is one in-memory candidate. VettingStatus is filtered here because
// this package has no database query.
type Therapist struct {
	ID                string
	Name              string
	NameFa            *string
	Headline          *string
	HeadlineFa        *string
	Bio               *string
	BioFa             *string
	Specialties       []string
	Dialects          []string
	SessionPriceCents int64
	Currency          string
	Timezone          string
	VettingStatus     string
}

// ClientNeeds is the intake the filter and score read.
type ClientNeeds struct {
	Concerns         []string
	PreferredDialect string
	BudgetTier       string
	Timezone         string
}

// Candidate is a therapist who passed the filter, plus the deterministic score.
type Candidate struct {
	TherapistID       string
	Name              string
	NameFa            *string
	Headline          *string
	HeadlineFa        *string
	Bio               *string
	BioFa             *string
	Specialties       []string
	Dialects          []string
	SessionPriceCents int64
	Currency          string
	Timezone          string
	Score             float64
	SharedConcerns    []string
}

// RankRequest is the model call. No client name, timezone, or price is included.
type RankRequest struct {
	Model     string
	MaxTokens int
	System    string
	User      string
}

// ContentBlock is one model content block.
type ContentBlock struct {
	Type string
	Text string
}

// Ranker reorders candidates. Tests pass a fake. This package does not call the network.
type Ranker interface {
	Rank(ctx context.Context, req RankRequest) ([]ContentBlock, error)
}

// Options configures the optional reorder. An empty APIKey skips the model.
type Options struct {
	APIKey string
	Model  string
	Ranker Ranker
	// RequireUniqueIDs rejects a model list that repeats an id. The default
	// keeps the engine.ts check, which accepts duplicates. The HTTP API sets it
	// so only an exact permutation of the candidates is applied.
	RequireUniqueIDs bool
	// MaxPriceCents overrides the per-tier price caps (the admin pricing
	// settings). Nil uses onboarding.TierMaxPriceCents.
	MaxPriceCents map[string]int64
}

// FindMatches filters, scores, and optionally reorders therapists.
func FindMatches(ctx context.Context, needs ClientNeeds, therapists []Therapist, opts Options) []Candidate {
	caps := opts.MaxPriceCents
	if caps == nil {
		caps = onboarding.TierMaxPriceCents
	}
	maxPrice, ok := caps[needs.BudgetTier]
	if !ok {
		return []Candidate{}
	}
	candidates := make([]Candidate, 0)
	for _, th := range therapists {
		if th.VettingStatus != "approved" {
			continue
		}
		if !contains(th.Dialects, needs.PreferredDialect) {
			continue
		}
		if th.SessionPriceCents > maxPrice {
			continue
		}
		shared := make([]string, 0)
		concerns := map[string]struct{}{}
		for _, c := range needs.Concerns {
			concerns[c] = struct{}{}
		}
		for _, s := range th.Specialties {
			if _, ok := concerns[s]; ok {
				shared = append(shared, s)
			}
		}
		tzBonus := 0.0
		if th.Timezone == needs.Timezone {
			tzBonus = 0.5
		}
		priceBonus := float64(maxPrice-th.SessionPriceCents) / float64(maxPrice) / 4
		candidates = append(candidates, Candidate{
			TherapistID:       th.ID,
			Name:              th.Name,
			NameFa:            th.NameFa,
			Headline:          th.Headline,
			HeadlineFa:        th.HeadlineFa,
			Bio:               th.Bio,
			BioFa:             th.BioFa,
			Specialties:       th.Specialties,
			Dialects:          th.Dialects,
			SessionPriceCents: th.SessionPriceCents,
			Currency:          th.Currency,
			Timezone:          th.Timezone,
			Score:             float64(len(shared)) + tzBonus + priceBonus,
			SharedConcerns:    shared,
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].Score > candidates[j].Score
	})
	return rerank(ctx, needs, candidates, opts)
}

func contains(ss []string, v string) bool {
	for _, s := range ss {
		if s == v {
			return true
		}
	}
	return false
}

func rerank(ctx context.Context, needs ClientNeeds, candidates []Candidate, opts Options) []Candidate {
	if opts.APIKey == "" || len(candidates) < 2 || opts.Ranker == nil {
		return candidates
	}
	model := opts.Model
	if model == "" {
		model = DefaultMatchingModel
	}
	blocks, err := opts.Ranker.Rank(ctx, RankRequest{
		Model:     model,
		MaxTokens: rankMaxTokens,
		System:    rankSystem,
		User:      rankUserJSON(needs, candidates),
	})
	if err != nil {
		return candidates
	}
	var text string
	found := false
	for _, b := range blocks {
		if b.Type == "text" {
			text = b.Text
			found = true
			break
		}
	}
	if !found {
		return candidates
	}
	var envelope struct {
		RankedIDs json.RawMessage `json:"rankedIds"`
	}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		return candidates
	}
	if len(envelope.RankedIDs) == 0 {
		return candidates
	}
	var rankedIDs []string
	if err := json.Unmarshal(envelope.RankedIDs, &rankedIDs); err != nil {
		return candidates
	}
	// Same check as engine.ts: length equals the set size, and every id is known.
	// Duplicate ids pass this check. Do not require uniqueness here.
	ids := map[string]struct{}{}
	for _, c := range candidates {
		ids[c.TherapistID] = struct{}{}
	}
	if len(rankedIDs) != len(ids) {
		return candidates
	}
	seen := map[string]struct{}{}
	for _, id := range rankedIDs {
		if _, ok := ids[id]; !ok {
			return candidates
		}
		if opts.RequireUniqueIDs {
			if _, dup := seen[id]; dup {
				return candidates
			}
			seen[id] = struct{}{}
		}
	}
	byID := map[string]Candidate{}
	for _, c := range candidates {
		byID[c.TherapistID] = c
	}
	out := make([]Candidate, 0, len(rankedIDs))
	for _, id := range rankedIDs {
		out = append(out, byID[id])
	}
	return out
}

func rankUserJSON(needs ClientNeeds, candidates []Candidate) string {
	concerns := needs.Concerns
	if concerns == nil {
		concerns = []string{}
	}
	client := map[string]any{
		"concerns": concerns,
		"dialect":  needs.PreferredDialect,
	}
	rows := make([]any, 0, len(candidates))
	for _, c := range candidates {
		specialties := c.Specialties
		if specialties == nil {
			specialties = []string{}
		}
		dialects := c.Dialects
		if dialects == nil {
			dialects = []string{}
		}
		row := map[string]any{
			"id":          c.TherapistID,
			"headline":    c.Headline,
			"headlineFa":  c.HeadlineFa,
			"specialties": specialties,
			"dialects":    dialects,
		}
		if c.Bio != nil {
			cut := truncate(*c.Bio, 500)
			row["bio"] = cut
		}
		if c.BioFa != nil {
			cut := truncate(*c.BioFa, 500)
			row["bioFa"] = cut
		}
		rows = append(rows, row)
	}
	body, err := json.Marshal(map[string]any{
		"client":     client,
		"candidates": rows,
	})
	if err != nil {
		return ""
	}
	return string(body)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
