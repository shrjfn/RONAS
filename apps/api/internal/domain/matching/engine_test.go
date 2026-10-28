// Translated from src/features/matching/engine.test.ts.
// The database query is an in-memory list. The model is a Ranker fake.
// Duplicate ranked ids are kept, matching engine.ts. The Vitest file marks
// the stricter permutation as test.fails ("rejects a ranking containing duplicate ids").
package matching_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/ronas/api/internal/domain/matching"
)

type fakeRanker struct {
	blocks []matching.ContentBlock
	err    error
	calls  []matching.RankRequest
}

func (f *fakeRanker) Rank(_ context.Context, req matching.RankRequest) ([]matching.ContentBlock, error) {
	f.calls = append(f.calls, req)
	if f.err != nil {
		return nil, f.err
	}
	return f.blocks, nil
}

func textRank(body string) *fakeRanker {
	return &fakeRanker{blocks: []matching.ContentBlock{{Type: "text", Text: body}}}
}

func ranks(ids []string) *fakeRanker {
	body, _ := json.Marshal(map[string]any{"rankedIds": ids})
	return textRank(string(body))
}

type needs = matching.ClientNeeds

func baseNeeds() needs {
	return needs{
		Concerns:         []string{"anxiety"},
		PreferredDialect: "farsi",
		BudgetTier:       "standard",
		Timezone:         "Europe/London",
	}
}

func row(id string, over matching.Therapist) matching.Therapist {
	th := matching.Therapist{
		ID:                id,
		Name:              "Dr. Test",
		Specialties:       []string{"anxiety"},
		Dialects:          []string{"farsi"},
		SessionPriceCents: 5000,
		Currency:          "USD",
		Timezone:          "Europe/Berlin",
		VettingStatus:     "approved",
	}
	if over.Name != "" {
		th.Name = over.Name
	}
	if over.NameFa != nil {
		th.NameFa = over.NameFa
	}
	if over.Headline != nil {
		th.Headline = over.Headline
	}
	if over.HeadlineFa != nil {
		th.HeadlineFa = over.HeadlineFa
	}
	if over.Bio != nil {
		th.Bio = over.Bio
	}
	if over.BioFa != nil {
		th.BioFa = over.BioFa
	}
	if over.Specialties != nil {
		th.Specialties = over.Specialties
	}
	if over.Dialects != nil {
		th.Dialects = over.Dialects
	}
	if over.SessionPriceCents != 0 {
		th.SessionPriceCents = over.SessionPriceCents
	}
	if over.Currency != "" {
		th.Currency = over.Currency
	}
	if over.Timezone != "" {
		th.Timezone = over.Timezone
	}
	if over.VettingStatus != "" {
		th.VettingStatus = over.VettingStatus
	}
	return th
}

func strPtr(s string) *string { return &s }

func ids(candidates []matching.Candidate) []string {
	out := make([]string, len(candidates))
	for i, c := range candidates {
		out[i] = c.TherapistID
	}
	return out
}

func match(t *testing.T, over needs, therapists []matching.Therapist, opts matching.Options) []matching.Candidate {
	t.Helper()
	needs := baseNeeds()
	if over.Concerns != nil {
		needs.Concerns = over.Concerns
	}
	if over.PreferredDialect != "" {
		needs.PreferredDialect = over.PreferredDialect
	}
	if over.BudgetTier != "" {
		needs.BudgetTier = over.BudgetTier
	}
	if over.Timezone != "" {
		needs.Timezone = over.Timezone
	}
	return matching.FindMatches(context.Background(), needs, therapists, opts)
}

func TestFindMatchesEligibility(t *testing.T) {
	t.Run("keeps only vetting-approved therapists", func(t *testing.T) {
		// engine.test.ts asserts WHERE vettingStatus = approved joined to user.
		// There is no database here. The same predicate filters the list, and the name is a field.
		got := match(t, needs{}, []matching.Therapist{
			row("pending", matching.Therapist{VettingStatus: "pending", Timezone: "Europe/London", SessionPriceCents: 100}),
			row("approved", matching.Therapist{}),
		}, matching.Options{})
		if !reflect.DeepEqual(ids(got), []string{"approved"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("excludes therapists who do not offer the preferred dialect", func(t *testing.T) {
		got := match(t, needs{}, []matching.Therapist{
			row("wrong-dialect", matching.Therapist{
				Dialects: []string{"english"}, Specialties: []string{"anxiety"},
				Timezone: "Europe/London", SessionPriceCents: 100,
			}),
			row("right-dialect", matching.Therapist{Specialties: []string{}}),
		}, matching.Options{})
		if !reflect.DeepEqual(ids(got), []string{"right-dialect"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("excludes therapists priced above the tier max; the boundary price is allowed", func(t *testing.T) {
		got := match(t, needs{BudgetTier: "standard"}, []matching.Therapist{
			row("at-max", matching.Therapist{SessionPriceCents: 6500}),
			row("over-max", matching.Therapist{SessionPriceCents: 6501}),
		}, matching.Options{})
		if !reflect.DeepEqual(ids(got), []string{"at-max"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("applies each budget tier's own price ceiling", func(t *testing.T) {
		rows := []matching.Therapist{row("mid-price", matching.Therapist{SessionPriceCents: 4500})}
		reduced := match(t, needs{BudgetTier: "reduced"}, rows, matching.Options{})
		if !reflect.DeepEqual(ids(reduced), []string{"mid-price"}) {
			t.Fatal(ids(reduced))
		}
		sliding := match(t, needs{BudgetTier: "sliding"}, rows, matching.Options{})
		if len(sliding) != 0 {
			t.Fatal(ids(sliding))
		}
	})

	t.Run("returns an empty list when there are no approved therapists", func(t *testing.T) {
		if len(match(t, needs{}, nil, matching.Options{})) != 0 {
			t.Fatal("expected empty")
		}
	})

	t.Run("returns an empty list and never calls the model when every candidate is filtered out", func(t *testing.T) {
		fake := ranks([]string{"a", "b"})
		got := match(t, needs{}, []matching.Therapist{
			row("a", matching.Therapist{Dialects: []string{"dari"}}),
			row("b", matching.Therapist{SessionPriceCents: 99_999}),
		}, matching.Options{APIKey: "test-key", Ranker: fake})
		if len(got) != 0 || len(fake.calls) != 0 {
			t.Fatalf("got %v calls %d", ids(got), len(fake.calls))
		}
	})
}

func TestFindMatchesScoring(t *testing.T) {
	t.Run("scores overlap plus timezone bonus plus price bonus", func(t *testing.T) {
		got := match(t, needs{Concerns: []string{"anxiety", "migration"}, Timezone: "Asia/Tehran"}, []matching.Therapist{
			row("t1", matching.Therapist{
				Specialties: []string{"anxiety", "migration", "grief"},
				Timezone:    "Asia/Tehran", SessionPriceCents: 5200,
			}),
		}, matching.Options{})
		if len(got) != 1 {
			t.Fatal(len(got))
		}
		if math.Abs(got[0].Score-2.55) > 5e-11 {
			t.Fatal(got[0].Score)
		}
		if !reflect.DeepEqual(got[0].SharedConcerns, []string{"anxiety", "migration"}) {
			t.Fatal(got[0].SharedConcerns)
		}
	})

	t.Run("lists sharedConcerns as the intersection only, in specialty order", func(t *testing.T) {
		got := match(t, needs{Concerns: []string{"anxiety", "migration"}}, []matching.Therapist{
			row("t1", matching.Therapist{Specialties: []string{"grief", "migration", "anxiety"}}),
		}, matching.Options{})
		if !reflect.DeepEqual(got[0].SharedConcerns, []string{"migration", "anxiety"}) {
			t.Fatal(got[0].SharedConcerns)
		}
	})

	t.Run("specialty overlap always dominates timezone and price bonuses", func(t *testing.T) {
		got := match(t, needs{Concerns: []string{"anxiety", "depression"}}, []matching.Therapist{
			row("one-overlap-perfect-bonuses", matching.Therapist{
				Specialties: []string{"anxiety"}, Timezone: "Europe/London", SessionPriceCents: 1,
			}),
			row("two-overlap-no-bonuses", matching.Therapist{
				Specialties: []string{"anxiety", "depression"}, Timezone: "Asia/Dubai", SessionPriceCents: 6500,
			}),
		}, matching.Options{})
		if !reflect.DeepEqual(ids(got), []string{"two-overlap-no-bonuses", "one-overlap-perfect-bonuses"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("breaks equal-overlap ties in favor of the client's timezone", func(t *testing.T) {
		got := match(t, needs{Timezone: "Europe/London"}, []matching.Therapist{
			row("far", matching.Therapist{Timezone: "Asia/Tehran"}),
			row("near", matching.Therapist{Timezone: "Europe/London"}),
		}, matching.Options{})
		if !reflect.DeepEqual(ids(got), []string{"near", "far"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("breaks equal-overlap, equal-timezone ties in favor of the cheaper therapist", func(t *testing.T) {
		got := match(t, needs{}, []matching.Therapist{
			row("pricey", matching.Therapist{SessionPriceCents: 6000}),
			row("cheap", matching.Therapist{SessionPriceCents: 3000}),
		}, matching.Options{})
		if !reflect.DeepEqual(ids(got), []string{"cheap", "pricey"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("keeps input order for exact score ties", func(t *testing.T) {
		got := match(t, needs{}, []matching.Therapist{
			row("t1", matching.Therapist{}),
			row("t2", matching.Therapist{}),
			row("t3", matching.Therapist{}),
		}, matching.Options{})
		if !reflect.DeepEqual(ids(got), []string{"t1", "t2", "t3"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("still returns candidates when the client lists no concerns", func(t *testing.T) {
		got := match(t, needs{Concerns: []string{}}, []matching.Therapist{
			row("far", matching.Therapist{Timezone: "Asia/Dubai", SessionPriceCents: 6500}),
			row("near", matching.Therapist{Timezone: "Europe/London", SessionPriceCents: 6500}),
		}, matching.Options{})
		if !reflect.DeepEqual(ids(got), []string{"near", "far"}) {
			t.Fatal(ids(got))
		}
		if len(got[0].SharedConcerns) != 0 || math.Abs(got[0].Score-0.5) > 5e-11 {
			t.Fatalf("%v %v", got[0].SharedConcerns, got[0].Score)
		}
	})

	t.Run("maps the full profile through, keeping money as integer minor units", func(t *testing.T) {
		got := match(t, needs{}, []matching.Therapist{
			row("t1", matching.Therapist{
				Name: "Dr. Roya", NameFa: strPtr("دکتر رؤیا"),
				Headline: strPtr("Anxiety specialist"), HeadlineFa: strPtr("متخصص اضطراب"),
				Bio: strPtr("bio-en"), BioFa: strPtr("bio-fa"),
				Specialties: []string{"anxiety", "grief"}, Dialects: []string{"farsi", "english"},
				SessionPriceCents: 5400, Currency: "EUR", Timezone: "Asia/Dubai",
			}),
		}, matching.Options{})
		only := got[0]
		if only.TherapistID != "t1" || only.Name != "Dr. Roya" || only.NameFa == nil || *only.NameFa != "دکتر رؤیا" {
			t.Fatal("name")
		}
		if only.Headline == nil || *only.Headline != "Anxiety specialist" || only.HeadlineFa == nil || *only.HeadlineFa != "متخصص اضطراب" {
			t.Fatal("headline")
		}
		if only.Bio == nil || *only.Bio != "bio-en" || only.BioFa == nil || *only.BioFa != "bio-fa" {
			t.Fatal("bio")
		}
		if !reflect.DeepEqual(only.Specialties, []string{"anxiety", "grief"}) || !reflect.DeepEqual(only.Dialects, []string{"farsi", "english"}) {
			t.Fatal("lists")
		}
		if only.SessionPriceCents != 5400 || only.Currency != "EUR" || only.Timezone != "Asia/Dubai" {
			t.Fatal("money")
		}
	})
}

func TestFindMatchesRerank(t *testing.T) {
	two := []matching.Therapist{
		row("a", matching.Therapist{Specialties: []string{"anxiety", "grief"}}),
		row("b", matching.Therapist{Specialties: []string{"anxiety"}}),
	}
	grief := needs{Concerns: []string{"anxiety", "grief"}}

	t.Run("skips the API entirely when no key is configured", func(t *testing.T) {
		fake := ranks([]string{"b", "a"})
		got := match(t, grief, two, matching.Options{Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"a", "b"}) || len(fake.calls) != 0 {
			t.Fatal(ids(got), len(fake.calls))
		}
	})

	t.Run("skips the API when fewer than two candidates remain", func(t *testing.T) {
		fake := ranks([]string{"solo"})
		got := match(t, needs{}, []matching.Therapist{row("solo", matching.Therapist{})}, matching.Options{APIKey: "test-key", Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"solo"}) || len(fake.calls) != 0 {
			t.Fatal(ids(got))
		}
	})

	t.Run("applies a valid permutation returned by the model", func(t *testing.T) {
		fake := ranks([]string{"b", "a"})
		got := match(t, grief, two, matching.Options{APIKey: "test-key", Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"b", "a"}) {
			t.Fatal(ids(got))
		}
		if !(got[0].Score < got[1].Score) {
			t.Fatal("re-sorted by score")
		}
		if !reflect.DeepEqual(got[0].SharedConcerns, []string{"anxiety"}) || !reflect.DeepEqual(got[1].SharedConcerns, []string{"anxiety", "grief"}) {
			t.Fatal(got[0].SharedConcerns, got[1].SharedConcerns)
		}
	})

	t.Run("never lets the model introduce a therapist that failed the filter", func(t *testing.T) {
		fake := ranks([]string{"unlicensed", "a"})
		got := match(t, needs{}, []matching.Therapist{
			row("a", matching.Therapist{}),
			row("b", matching.Therapist{}),
			row("unlicensed", matching.Therapist{Dialects: []string{"english"}}),
		}, matching.Options{APIKey: "test-key", Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"a", "b"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("rejects a too-long ranking even when every id in it is valid", func(t *testing.T) {
		fake := ranks([]string{"b", "a", "b"})
		got := match(t, grief, two, matching.Options{APIKey: "test-key", Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"a", "b"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("rejects a ranking that drops a candidate", func(t *testing.T) {
		fake := ranks([]string{"b"})
		got := match(t, grief, two, matching.Options{APIKey: "test-key", Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"a", "b"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("keeps duplicate ids when length and membership pass", func(t *testing.T) {
		// engine.test.ts it.fails expects ["a","b"]. engine.ts accepts ["a","a"].
		fake := ranks([]string{"a", "a"})
		got := match(t, grief, two, matching.Options{APIKey: "test-key", Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"a", "a"}) {
			t.Fatalf("current check kept %v", ids(got))
		}
	})

	t.Run("fails open to the deterministic order when the API call throws", func(t *testing.T) {
		fake := &fakeRanker{err: errors.New("network down")}
		got := match(t, grief, two, matching.Options{APIKey: "test-key", Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"a", "b"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("fails open when the response has no text block", func(t *testing.T) {
		fake := &fakeRanker{blocks: nil}
		got := match(t, grief, two, matching.Options{APIKey: "test-key", Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"a", "b"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("fails open when the response text is not valid JSON", func(t *testing.T) {
		fake := textRank("sorry, I cannot rank these")
		got := match(t, grief, two, matching.Options{APIKey: "test-key", Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"a", "b"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("fails open when rankedIds is missing or not an array", func(t *testing.T) {
		fake := textRank(`{"rankings":["b","a"]}`)
		got := match(t, grief, two, matching.Options{APIKey: "test-key", Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"a", "b"}) {
			t.Fatal(ids(got))
		}
		fake = textRank(`{"rankedIds":"ba"}`)
		got = match(t, grief, two, matching.Options{APIKey: "test-key", Ranker: fake})
		if !reflect.DeepEqual(ids(got), []string{"a", "b"}) {
			t.Fatal(ids(got))
		}
	})

	t.Run("sends only concerns and dialect, and only pre-filtered candidates", func(t *testing.T) {
		longBio := strings.Repeat("x", 1000)
		fake := ranks([]string{"a", "b"})
		rows := []matching.Therapist{
			row("a", matching.Therapist{Bio: strPtr(longBio), BioFa: strPtr(longBio)}),
			row("b", matching.Therapist{}),
			row("filtered-out", matching.Therapist{Dialects: []string{"dari"}}),
		}
		match(t, needs{Timezone: "America/Los_Angeles"}, rows, matching.Options{APIKey: "test-key", Ranker: fake})
		if len(fake.calls) != 1 {
			t.Fatal(len(fake.calls))
		}
		req := fake.calls[0]
		if req.Model != matching.DefaultMatchingModel || req.MaxTokens != 1024 {
			t.Fatalf("%+v", req)
		}
		var payload struct {
			Client     map[string]any   `json:"client"`
			Candidates []map[string]any `json:"candidates"`
		}
		if err := json.Unmarshal([]byte(req.User), &payload); err != nil {
			t.Fatal(err)
		}
		var keys []string
		for k := range payload.Client {
			keys = append(keys, k)
		}
		// sort for comparison
		if len(keys) != 2 || !containsAll(keys, "concerns", "dialect") {
			t.Fatal(keys)
		}
		if strings.Contains(req.User, "America/Los_Angeles") {
			t.Fatal("client timezone leaked")
		}
		if len(payload.Candidates) != 2 || payload.Candidates[0]["id"] != "a" || payload.Candidates[1]["id"] != "b" {
			t.Fatal(payload.Candidates)
		}
		bio, _ := payload.Candidates[0]["bio"].(string)
		bioFa, _ := payload.Candidates[0]["bioFa"].(string)
		if len(bio) != 500 || len(bioFa) != 500 {
			t.Fatalf("bio %d bioFa %d", len(bio), len(bioFa))
		}
		if _, ok := payload.Candidates[0]["name"]; ok {
			t.Fatal("name")
		}
		if _, ok := payload.Candidates[0]["sessionPriceCents"]; ok {
			t.Fatal("price")
		}
	})

	t.Run("honors the matching model override", func(t *testing.T) {
		// engine.test.ts reloads the module because MATCHING_MODEL is read at import.
		// The model is an argument here.
		fake := ranks([]string{"b", "a"})
		match(t, grief, two, matching.Options{APIKey: "test-key", Model: "claude-haiku-4-5", Ranker: fake})
		if len(fake.calls) != 1 || fake.calls[0].Model != "claude-haiku-4-5" {
			t.Fatal(fake.calls)
		}
	})
}

func containsAll(keys []string, want ...string) bool {
	have := map[string]struct{}{}
	for _, k := range keys {
		have[k] = struct{}{}
	}
	for _, w := range want {
		if _, ok := have[w]; !ok {
			return false
		}
	}
	return true
}

func TestRequireUniqueIDsRejectsDuplicates(t *testing.T) {
	two := []matching.Therapist{
		row("a", matching.Therapist{}),
		row("b", matching.Therapist{SessionPriceCents: 4000}),
	}
	opts := func(r matching.Ranker, strict bool) matching.Options {
		return matching.Options{APIKey: "test-key", Ranker: r, RequireUniqueIDs: strict}
	}
	base := matching.FindMatches(context.Background(), baseNeeds(), two, matching.Options{})
	deterministic := []string{base[0].TherapistID, base[1].TherapistID}

	got := matching.FindMatches(context.Background(), baseNeeds(), two, opts(ranks([]string{deterministic[0], deterministic[0]}), true))
	if gotIDs := []string{got[0].TherapistID, got[1].TherapistID}; !reflect.DeepEqual(gotIDs, deterministic) {
		t.Fatalf("duplicates were applied: %v", gotIDs)
	}
	swapped := []string{deterministic[1], deterministic[0]}
	got = matching.FindMatches(context.Background(), baseNeeds(), two, opts(ranks(swapped), true))
	if gotIDs := []string{got[0].TherapistID, got[1].TherapistID}; !reflect.DeepEqual(gotIDs, swapped) {
		t.Fatalf("permutation not applied: %v", gotIDs)
	}
}
