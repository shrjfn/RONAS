package integration

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
)

func ptr(s string) *string { return &s }

func matchIDs(t *testing.T, res response) []string {
	t.Helper()
	items, ok := res.body["matches"].([]any)
	if !ok {
		t.Fatalf("matches is not a list: %s", res.raw)
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.(map[string]any)["therapistId"].(string)
	}
	return out
}

// intakeClient creates a client with an intake profile and the given answers.
func (e *env) intakeClient(over map[string]any) person {
	e.t.Helper()
	c := e.client()
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", c.token, intakeBody(over)), "client intake")
	return c
}

func testMatchesNeedsAProfile(t *testing.T, e *env) {
	c := e.client()
	e.expectError(e.do(http.MethodGet, "/api/v1/matches", c.token, nil), http.StatusNotFound, "no_profile", "before intake")
}

func testMatchFiltering(t *testing.T, e *env) {
	e.reset()

	approved, approvedRow := e.seedTherapist(therapistSpec{headline: "Approved match"})
	_, cheapRow := e.seedTherapist(therapistSpec{price: 2000})
	_, capRow := e.seedTherapist(therapistSpec{price: 6500})
	_, overCapRow := e.seedTherapist(therapistSpec{price: 6501})
	_, dariOnlyRow := e.seedTherapist(therapistSpec{dialects: []string{"dari"}})
	_, englishAlsoRow := e.seedTherapist(therapistSpec{dialects: []string{"english", "farsi"}})
	_, pendingRow := e.seedTherapist(therapistSpec{status: "pending"})
	_, inReviewRow := e.seedTherapist(therapistSpec{status: "in_review"})
	_, rejectedRow := e.seedTherapist(therapistSpec{status: "rejected"})
	// No jurisdiction filter: the license country and the client's zone play no part.
	_, foreignRow := e.seedTherapist(therapistSpec{licenseCountry: ptr("ZZ"), timezone: "Pacific/Auckland"})
	_, nullCountryRow := e.seedTherapist(therapistSpec{licenseCountry: nil})
	_ = approved

	ids := func(rows ...model.TherapistProfile) map[string]bool {
		m := map[string]bool{}
		for _, r := range rows {
			m[r.ID.String()] = true
		}
		return m
	}
	asSet := func(list []string) map[string]bool {
		m := map[string]bool{}
		for _, id := range list {
			m[id] = true
		}
		return m
	}

	// Every session is priced from the central single-session plan, so the
	// therapist's own price column plays no part: cheapRow, capRow, and
	// overCapRow all match like approvedRow.
	t.Run("standard farsi client", func(t *testing.T) {
		e.setSessionPlanPrice(5000)
		c := e.intakeClient(map[string]any{"preferredDialect": "farsi", "budgetTier": "standard", "timezone": "Europe/London"})
		res := e.do(http.MethodGet, "/api/v1/matches", c.token, nil)
		e.expectOK(res, "matches")
		got := asSet(matchIDs(t, res))
		want := ids(approvedRow, cheapRow, capRow, overCapRow, englishAlsoRow, foreignRow, nullCountryRow)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("candidates differ.\n got %v\nwant %v", got, want)
		}
		for _, excluded := range []model.TherapistProfile{dariOnlyRow, pendingRow, inReviewRow, rejectedRow} {
			if got[excluded.ID.String()] {
				t.Errorf("therapist %s must be filtered out", excluded.ID)
			}
		}
	})

	// The budget cap is checked against the price the client would pay after
	// the sliding-scale discount (standard 5000, reduced 4000, sliding 3000).
	t.Run("budget caps use the discounted price", func(t *testing.T) {
		pricesFor := func(tier string) (map[string]bool, []float64) {
			c := e.intakeClient(map[string]any{"budgetTier": tier})
			res := e.do(http.MethodGet, "/api/v1/matches", c.token, nil)
			e.expectOK(res, tier)
			var prices []float64
			for _, item := range res.body["matches"].([]any) {
				prices = append(prices, item.(map[string]any)["sessionPriceCents"].(float64))
			}
			return asSet(matchIDs(t, res)), prices
		}
		samePrice := func(tier string, prices []float64, want float64) {
			t.Helper()
			for _, p := range prices {
				if p != want {
					t.Fatalf("%s price %v, want %v", tier, prices, want)
				}
			}
		}

		// A 5000 list price is 5000 / 4000 / 3000 after the discount: every tier sees everyone.
		defer e.setSessionPlanPrice(5000)
		e.setSessionPlanPrice(5000)
		for tier, want := range map[string]float64{"standard": 5000, "reduced": 4000, "sliding": 3000} {
			got, prices := pricesFor(tier)
			if !got[approvedRow.ID.String()] || !got[overCapRow.ID.String()] || len(prices) != 7 {
				t.Fatalf("%s at 5000: %v", tier, got)
			}
			samePrice(tier, prices, want)
		}

		// At 5010 every tier's discounted price (rounded in the client's favor)
		// is over its cap: 5010, 4008, 3006.
		e.setSessionPlanPrice(5010)
		for _, tier := range []string{"standard", "reduced", "sliding"} {
			if got, _ := pricesFor(tier); len(got) != 0 {
				t.Fatalf("%s at 5010 must match nobody: %v", tier, got)
			}
		}

		// At 4500, sliding pays 2700 and reduced pays 3600.
		e.setSessionPlanPrice(4500)
		_, prices := pricesFor("sliding")
		samePrice("sliding", prices, 2700)
		_, prices = pricesFor("reduced")
		samePrice("reduced", prices, 3600)
	})

	t.Run("dialect", func(t *testing.T) {
		dari := e.intakeClient(map[string]any{"preferredDialect": "dari"})
		got := asSet(matchIDs(t, e.do(http.MethodGet, "/api/v1/matches", dari.token, nil)))
		if !reflect.DeepEqual(got, ids(dariOnlyRow)) {
			t.Fatalf("dari: %v", got)
		}
		english := e.intakeClient(map[string]any{"preferredDialect": "english"})
		got = asSet(matchIDs(t, e.do(http.MethodGet, "/api/v1/matches", english.token, nil)))
		if !reflect.DeepEqual(got, ids(englishAlsoRow)) {
			t.Fatalf("english: %v", got)
		}
	})

	t.Run("shape and order", func(t *testing.T) {
		c := e.intakeClient(map[string]any{"concerns": []string{"anxiety"}})
		res := e.do(http.MethodGet, "/api/v1/matches", c.token, nil)
		items := res.body["matches"].([]any)
		first := items[0].(map[string]any)
		for _, key := range []string{"therapistId", "name", "nameFa", "headline", "headlineFa", "bio", "bioFa", "specialties",
			"dialects", "sessionPriceCents", "currency", "timezone", "score", "sharedConcerns"} {
			if _, ok := first[key]; !ok {
				t.Errorf("match is missing %q", key)
			}
		}
		for _, banned := range []string{"licenseCountry", "licenseNumber", "vettingStatus", "userId", "email"} {
			if _, ok := first[banned]; ok {
				t.Errorf("match exposes %q", banned)
			}
		}
		prev := 1e9
		for _, item := range items {
			score := item.(map[string]any)["score"].(float64)
			if score > prev {
				t.Fatal("matches are not ordered by score")
			}
			prev = score
		}
		if res.body["selectedTherapistId"] != nil || res.body["introMode"] != "full" {
			t.Fatalf("selection and introMode: %s", res.raw)
		}
	})

}

func testMatchesEmptyIsAList(t *testing.T, e *env) {
	e.reset()
	c := e.intakeClient(nil)
	res := e.do(http.MethodGet, "/api/v1/matches", c.token, nil)
	e.expectOK(res, "matches")
	if list, ok := res.body["matches"].([]any); !ok || len(list) != 0 {
		t.Fatalf("no matches must be [], got %s", res.raw)
	}
}

func testIntroMode(t *testing.T, e *env) {
	e.reset()
	_, th := e.seedTherapist(therapistSpec{})
	mode := func(c person) string {
		res := e.do(http.MethodGet, "/api/v1/matches", c.token, nil)
		e.expectOK(res, "matches")
		return res.body["introMode"].(string)
	}
	book := func(c person, status string) {
		t.Helper()
		profile := e.clientProfile(c.id)
		now := time.Now().UTC()
		err := e.db.Create(&model.Booking{
			ID: uuid.New(), ClientID: profile.ID, TherapistID: th.ID, StartsAt: now.Add(48 * time.Hour), DurationMin: 15,
			Format: "video", Status: status, PriceCents: 0, Currency: "USD", IsIntroSession: true,
			PaymentStatus: "unpaid", PaymentProvider: "none", CreatedAt: now, UpdatedAt: now,
		}).Error
		if err != nil {
			t.Fatal(err)
		}
	}

	unanswered := e.intakeClient(nil)
	if mode(unanswered) != "full" {
		t.Fatal("an unanswered offer is not opted in")
	}
	skipped := e.intakeClient(nil)
	e.expectOK(e.do(http.MethodPost, "/api/v1/me/intro-offer", skipped.token, map[string]any{"optIn": false}), "skip")
	if mode(skipped) != "full" {
		t.Fatal("a skipped offer books a full session")
	}
	opted := e.intakeClient(nil)
	e.expectOK(e.do(http.MethodPost, "/api/v1/me/intro-offer", opted.token, map[string]any{"optIn": true}), "opt in")
	if mode(opted) != "intro" {
		t.Fatal("an opted-in client books the intro")
	}
	book(opted, "cancelled_by_client")
	if mode(opted) != "intro" {
		t.Fatal("a cancelled intro does not burn the offer")
	}
	book(opted, "confirmed")
	if mode(opted) != "full" {
		t.Fatal("a live intro booking means the next one is a full session")
	}
	completed := e.intakeClient(nil)
	e.expectOK(e.do(http.MethodPost, "/api/v1/me/intro-offer", completed.token, map[string]any{"optIn": true}), "opt in")
	book(completed, "completed")
	if mode(completed) != "full" {
		t.Fatal("a completed intro is used")
	}
}

func testModelReorder(t *testing.T, e *env) {
	e.reset()
	_, high := e.seedTherapist(therapistSpec{price: 3000, specialties: []string{"anxiety", "grief"}, headline: "High fit"})
	_, mid := e.seedTherapist(therapistSpec{price: 3500, specialties: []string{"anxiety"}, headline: "Mid fit"})
	_, low := e.seedTherapist(therapistSpec{price: 3900, specialties: []string{"family"}, headline: "Low fit"})
	// Not eligible: the model must not be able to pull these in.
	_, pending := e.seedTherapist(therapistSpec{status: "pending", specialties: []string{"anxiety"}})
	_, dari := e.seedTherapist(therapistSpec{dialects: []string{"dari"}, specialties: []string{"anxiety"}})

	client := e.intakeClient(map[string]any{"concerns": []string{"anxiety", "grief"}, "timezone": "Europe/London"})
	e.expectOK(e.do(http.MethodPatch, "/api/v1/me/profile", client.token, profileBody(map[string]any{
		"name": "Zahra Clientsson", "phone": "+442071838750", "concerns": []string{"anxiety", "grief"},
		"preferredDialect": "farsi", "budgetTier": "standard",
	})), "profile")
	e.track("Zahra Clientsson", "+442071838750", client.email)

	e.ranker.reset()
	base := e.do(http.MethodGet, "/api/v1/matches", client.token, nil)
	e.expectOK(base, "deterministic")
	deterministic := matchIDs(t, base)
	wantOrder := []string{high.ID.String(), mid.ID.String(), low.ID.String()}
	if !reflect.DeepEqual(deterministic, wantOrder) {
		t.Fatalf("deterministic order %v, want %v", deterministic, wantOrder)
	}
	if len(e.ranker.calls) != 0 {
		t.Fatal("the model ran without an API key")
	}

	fetch := func() []string {
		res := e.call(routerWithKey, http.MethodGet, "/api/v1/matches", client.token, nil)
		e.expectOK(res, "matches with key")
		return matchIDs(t, res)
	}
	reversed := []string{low.ID.String(), mid.ID.String(), high.ID.String()}
	shuffled := []string{mid.ID.String(), low.ID.String(), high.ID.String()}

	t.Run("a permutation is applied", func(t *testing.T) {
		e.ranker.returns(reversed...)
		if got := fetch(); !reflect.DeepEqual(got, reversed) {
			t.Fatalf("got %v, want %v", got, reversed)
		}
		e.ranker.returns(shuffled...)
		if got := fetch(); !reflect.DeepEqual(got, shuffled) {
			t.Fatalf("got %v, want %v", got, shuffled)
		}
		if n := len(e.ranker.calls); n != 1 || e.ranker.calls[0].Model != "model-test" {
			t.Fatalf("calls %+v", e.ranker.calls)
		}
	})

	t.Run("any other id list is ignored", func(t *testing.T) {
		x := high.ID.String()
		cases := map[string][]string{
			"subset":                  {low.ID.String(), mid.ID.String()},
			"single":                  {low.ID.String()},
			"empty":                   {},
			"superset":                {low.ID.String(), mid.ID.String(), high.ID.String(), uuid.NewString()},
			"unknown id":              {low.ID.String(), mid.ID.String(), uuid.NewString()},
			"duplicate":               {x, x, mid.ID.String()},
			"duplicate of last":       {low.ID.String(), mid.ID.String(), mid.ID.String()},
			"pending therapist":       {pending.ID.String(), mid.ID.String(), low.ID.String()},
			"wrong dialect":           {dari.ID.String(), mid.ID.String(), low.ID.String()},
			"filtered in as a fourth": {low.ID.String(), mid.ID.String(), high.ID.String(), pending.ID.String()},
			"case changed":            {strings.ToUpper(low.ID.String()), mid.ID.String(), high.ID.String()},
		}
		for name, list := range cases {
			e.ranker.returns(list...)
			if got := fetch(); !reflect.DeepEqual(got, deterministic) {
				t.Errorf("%s: got %v, want the deterministic %v", name, got, deterministic)
			}
		}
	})

	t.Run("a malformed model reply is ignored", func(t *testing.T) {
		for name, body := range map[string]string{
			"not json":      `here you go`,
			"wrong shape":   `{"ids": ["a"]}`,
			"not an array":  `{"rankedIds": "a"}`,
			"null":          `{"rankedIds": null}`,
			"numbers":       `{"rankedIds": [1, 2, 3]}`,
			"empty message": ``,
		} {
			e.ranker.reset()
			e.ranker.blocks = textBlocks(body)
			if got := fetch(); !reflect.DeepEqual(got, deterministic) {
				t.Errorf("%s: got %v", name, got)
			}
		}
		e.ranker.reset() // no content blocks at all
		if got := fetch(); !reflect.DeepEqual(got, deterministic) {
			t.Errorf("no blocks: got %v", got)
		}
	})

	t.Run("a model error keeps the deterministic order", func(t *testing.T) {
		e.ranker.reset()
		e.ranker.err = errBoom
		res := e.call(routerWithKey, http.MethodGet, "/api/v1/matches", client.token, nil)
		e.expectOK(res, "model error")
		if got := matchIDs(t, res); !reflect.DeepEqual(got, deterministic) {
			t.Fatalf("got %v", got)
		}
		if len(e.ranker.calls) != 1 {
			t.Fatal("the model was not asked")
		}
	})

	t.Run("the request holds no name, email, or phone", func(t *testing.T) {
		e.ranker.returns(reversed...)
		fetch()
		if len(e.ranker.calls) != 1 {
			t.Fatalf("calls %d", len(e.ranker.calls))
		}
		call := e.ranker.calls[0]
		payload := call.System + "\n" + call.User + "\n" + call.Model
		for _, secret := range []string{"Zahra", "Clientsson", client.name, client.email, "@example.test", "+442071838750", "442071838750", "2071838750"} {
			if strings.Contains(payload, secret) {
				t.Fatalf("the model request contains %q", secret)
			}
		}
		for _, want := range []string{"anxiety", "grief", "farsi", high.ID.String()} {
			if !strings.Contains(call.User, want) {
				t.Errorf("the model request is missing %q", want)
			}
		}
		for _, banned := range []string{pending.ID.String(), dari.ID.String()} {
			if strings.Contains(call.User, banned) {
				t.Error("an ineligible therapist was offered to the model")
			}
		}
		if call.MaxTokens <= 0 {
			t.Fatal("max tokens")
		}
	})

	t.Run("the model is skipped for fewer than two candidates", func(t *testing.T) {
		e.reset()
		_, only := e.seedTherapist(therapistSpec{})
		c := e.intakeClient(nil)
		e.ranker.returns(only.ID.String())
		res := e.call(routerWithKey, http.MethodGet, "/api/v1/matches", c.token, nil)
		e.expectOK(res, "one candidate")
		if len(e.ranker.calls) != 0 || len(matchIDs(t, res)) != 1 {
			t.Fatalf("calls %d body %s", len(e.ranker.calls), res.raw)
		}
	})
}

func testSelection(t *testing.T, e *env) {
	e.reset()
	_, approved := e.seedTherapist(therapistSpec{})
	_, pending := e.seedTherapist(therapistSpec{status: "pending"})
	_, inReview := e.seedTherapist(therapistSpec{status: "in_review"})
	_, rejected := e.seedTherapist(therapistSpec{status: "rejected"})
	client := e.intakeClient(nil)
	pick := func(token string, body any) response {
		return e.do(http.MethodPost, "/api/v1/matches/selection", token, body)
	}
	selected := func() any {
		res := e.do(http.MethodGet, "/api/v1/matches", client.token, nil)
		e.expectOK(res, "matches")
		return res.body["selectedTherapistId"]
	}

	for name, body := range map[string]any{
		"missing":        map[string]any{},
		"not a uuid":     map[string]any{"therapistId": "abc"},
		"empty":          map[string]any{"therapistId": ""},
		"number":         map[string]any{"therapistId": 5},
		"unknown":        map[string]any{"therapistId": uuid.NewString()},
		"pending":        map[string]any{"therapistId": pending.ID.String()},
		"in review":      map[string]any{"therapistId": inReview.ID.String()},
		"rejected":       map[string]any{"therapistId": rejected.ID.String()},
		"a user id":      map[string]any{"therapistId": client.id.String()},
		"malformed body": "{",
	} {
		e.expectError(pick(client.token, body), http.StatusBadRequest, "invalid", name)
	}
	if selected() != nil {
		t.Fatal("a rejected selection was stored")
	}

	e.expectOK(pick(client.token, map[string]any{"therapistId": approved.ID.String()}), "approved therapist")
	if selected() != approved.ID.String() {
		t.Fatal("selection not stored")
	}
	if got := e.do(http.MethodGet, "/api/v1/me/intake", client.token, nil).body["profile"].(map[string]any)["selectedTherapistId"]; got != approved.ID.String() {
		t.Fatalf("intake read selectedTherapistId %v", got)
	}

	// Rematch is penalty-free: clearing succeeds, twice.
	e.expectOK(e.do(http.MethodDelete, "/api/v1/matches/selection", client.token, nil), "clear")
	if selected() != nil {
		t.Fatal("selection not cleared")
	}
	e.expectOK(e.do(http.MethodDelete, "/api/v1/matches/selection", client.token, nil), "clear again")

	// Without a profile row the update matches nothing and still succeeds, as today.
	noProfile := e.client()
	e.expectOK(pick(noProfile.token, map[string]any{"therapistId": approved.ID.String()}), "select without profile")
	e.expectOK(e.do(http.MethodDelete, "/api/v1/matches/selection", noProfile.token, nil), "clear without profile")
	var n int64
	e.db.Table("client_profiles").Where("user_id = ?", noProfile.id).Count(&n)
	if n != 0 {
		t.Fatal("selecting created a profile")
	}
}

func testSelectionRequiresApprovalAtTheMoment(t *testing.T, e *env) {
	e.reset()
	th, row := e.seedTherapist(therapistSpec{})
	admin := e.admin()
	e.credentialsPassedBy(row.ID, e.admin())
	client := e.intakeClient(nil)
	path := "/api/v1/matches/selection"

	// Walk the real flow: an admin sends the therapist back, then the therapist edits the profile.
	e.expectOK(e.do(http.MethodPost, "/api/v1/admin/therapists/"+row.ID.String()+"/vetting", admin.token,
		map[string]any{"step": "trialSessions", "outcome": "failed"}), "fail the last step")
	e.expectError(e.do(http.MethodPost, path, client.token, map[string]any{"therapistId": row.ID.String()}), http.StatusBadRequest, "invalid", "rejected therapist")
	e.expectOK(e.do(http.MethodPost, "/api/v1/admin/therapists/"+row.ID.String()+"/vetting", admin.token,
		map[string]any{"step": "trialSessions", "outcome": "passed"}), "pass again")
	e.expectOK(e.do(http.MethodPost, path, client.token, map[string]any{"therapistId": row.ID.String()}), "approved again")

	e.expectOK(e.do(http.MethodPut, "/api/v1/me/therapist-profile", th.token, therapistBody(nil)), "therapist edits the profile")
	e.expectError(e.do(http.MethodPost, path, e.intakeClient(nil).token, map[string]any{"therapistId": row.ID.String()}), http.StatusBadRequest, "invalid", "after the edit reset vetting")
	// And the edited therapist drops out of the matches.
	res := e.do(http.MethodGet, "/api/v1/matches", e.intakeClient(nil).token, nil)
	if len(matchIDs(t, res)) != 0 {
		t.Fatalf("an unapproved therapist is still matched: %s", res.raw)
	}
}

// otherIDs reads the fallback list: approved therapists outside the match.
func otherIDs(t *testing.T, res response) []string {
	t.Helper()
	items, ok := res.body["others"].([]any)
	if !ok {
		t.Fatalf("others is not a list: %s", res.raw)
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.(map[string]any)["therapistId"].(string)
	}
	return out
}

// openWeekRows gives a therapist every hour of the week straight in the table,
// so a therapist the availability route would refuse can still have open time.
func (e *env) openWeekRows(th model.TherapistProfile) {
	e.t.Helper()
	for d := int32(0); d < 7; d++ {
		row := model.Availability{ID: uuid.New(), TherapistID: th.ID, Weekday: d, StartMinute: 0, EndMinute: 1440}
		if err := e.db.Create(&row).Error; err != nil {
			e.t.Fatal(err)
		}
	}
}

// A client whose match is short or empty can still book: every approved
// therapist outside the match who has open time is listed after the matches,
// most shared concerns first, and can be chosen and booked.
func testMatchOthers(t *testing.T, e *env) {
	e.reset()
	e.setSessionPlanPrice(5000)
	matchP, match := e.seedTherapist(therapistSpec{})
	dariP, dari := e.seedTherapist(therapistSpec{dialects: []string{"dari"}, specialties: []string{"grief"}})
	dariBothP, dariBoth := e.seedTherapist(therapistSpec{dialects: []string{"dari"}, specialties: []string{"anxiety", "depression"}})
	_, dariClosed := e.seedTherapist(therapistSpec{dialects: []string{"dari"}})
	_, pending := e.seedTherapist(therapistSpec{dialects: []string{"dari"}, status: "pending"})
	for _, p := range []person{matchP, dariP, dariBothP} {
		e.openAllWeek(p)
	}
	e.openWeekRows(pending)

	client := e.intakeClient(map[string]any{"preferredDialect": "farsi", "concerns": []string{"anxiety", "depression"}})
	res := e.do(http.MethodGet, "/api/v1/matches", client.token, nil)
	e.expectOK(res, "matches")
	if got := matchIDs(t, res); !reflect.DeepEqual(got, []string{match.ID.String()}) {
		t.Fatalf("matches %v, want only %s", got, match.ID)
	}
	// dariBoth shares two concerns, dari none; the closed and pending ones are absent.
	want := []string{dariBoth.ID.String(), dari.ID.String()}
	if got := otherIDs(t, res); !reflect.DeepEqual(got, want) {
		t.Fatalf("others %v, want %v (closed %s, pending %s)", got, want, dariClosed.ID, pending.ID)
	}
	first := res.body["others"].([]any)[0].(map[string]any)
	if first["sessionPriceCents"].(float64) != 5000 {
		t.Fatalf("an other is priced like a match: %v", first["sessionPriceCents"])
	}

	// A client nobody matches still gets the open therapists.
	nobody := e.intakeClient(map[string]any{"preferredDialect": "dari", "concerns": []string{"grief"}})
	res = e.do(http.MethodGet, "/api/v1/matches", nobody.token, nil)
	e.expectOK(res, "matches")
	if got := otherIDs(t, res); !reflect.DeepEqual(got, []string{match.ID.String()}) {
		t.Fatalf("dari client's others %v, want the farsi therapist only", got)
	}

	// An other can be chosen and booked like a match.
	e.expectOK(e.do(http.MethodPost, "/api/v1/matches/selection", client.token,
		map[string]any{"therapistId": dari.ID.String()}), "choose an other")
	if got := e.clientProfile(client.id).SelectedTherapistID; got == nil || *got != dari.ID {
		t.Fatalf("selection %v, want %s", got, dari.ID)
	}
	slots := e.do(http.MethodGet, "/api/v1/therapists/"+dari.ID.String()+"/slots", client.token, nil)
	e.expectOK(slots, "an other's slots")
	if list, _ := slots.body["startsAtMs"].([]any); len(list) == 0 {
		t.Fatalf("an other with open time lists no slots: %s", slots.raw)
	}
}
