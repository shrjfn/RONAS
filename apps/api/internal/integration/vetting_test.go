package integration

import (
	"net/http"
	"testing"
)

func testAdminVettingQueue(t *testing.T, e *env) {
	e.reset()
	admin := e.admin()
	first, firstProfile := e.seedTherapist(therapistSpec{status: "approved"})
	second, _ := e.seedTherapist(therapistSpec{status: "pending"})
	// A client or admin account never shows up in the queue.
	e.client()

	res := e.do(http.MethodGet, "/api/v1/admin/therapists/queue", admin.token, nil)
	e.expectOK(res, "queue")
	list := res.body["therapists"].([]any)
	if len(list) != 2 {
		t.Fatalf("queue length %d", len(list))
	}
	head := list[0].(map[string]any)
	if head["id"] != firstProfile.ID.String() || head["name"] != first.name || head["email"] != first.email {
		t.Fatalf("queue is ordered by createdAt and carries name and email: %s", res.raw)
	}
	for _, key := range []string{"id", "name", "email", "headline", "licenseCountry", "licenseRegion", "licenseNumber",
		"vettingStatus", "vettingCredentials", "vettingCulturalReview", "vettingTrialSessions", "payoutsEnabled"} {
		if _, ok := head[key]; !ok {
			t.Errorf("queue item is missing %q", key)
		}
	}
	if head["vettingStatus"] != "approved" || list[1].(map[string]any)["vettingStatus"] != "pending" || list[1].(map[string]any)["email"] != second.email {
		t.Fatalf("statuses: %s", res.raw)
	}
	for _, banned := range []string{"stripeAccountId", "userId", "bio"} {
		if _, ok := head[banned]; ok {
			t.Errorf("queue item exposes %q", banned)
		}
	}

	e.reset()
	res = e.do(http.MethodGet, "/api/v1/admin/therapists/queue", e.admin().token, nil)
	e.expectOK(res, "empty queue")
	if list, ok := res.body["therapists"].([]any); !ok || len(list) != 0 {
		t.Fatalf("an empty queue is [], not null: %s", res.raw)
	}
}

func testAdminOverview(t *testing.T, e *env) {
	e.reset()
	admin := e.admin()

	// Gates: only staff reads the overview.
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/overview", "", nil), http.StatusUnauthorized, "unauthorized", "anonymous")
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/overview", e.client().token, nil), http.StatusUnauthorized, "unauthorized", "client")
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/overview", e.therapist().token, nil), http.StatusUnauthorized, "unauthorized", "therapist")

	e.seedTherapist(therapistSpec{status: "approved"})
	e.seedTherapist(therapistSpec{status: "pending"})
	e.seedTherapist(therapistSpec{status: "in_review"})
	e.client()

	res := e.do(http.MethodGet, "/api/v1/admin/overview", admin.token, nil)
	e.expectOK(res, "overview")
	section := func(key string) map[string]any {
		t.Helper()
		m, ok := res.body[key].(map[string]any)
		if !ok {
			t.Fatalf("overview has no %q object: %s", key, res.raw)
		}
		return m
	}
	therapists := section("therapists")
	if therapists["approved"] != float64(1) || therapists["pending"] != float64(1) ||
		therapists["inReview"] != float64(1) || therapists["awaiting"] != float64(2) {
		t.Fatalf("vetting counts: %s", res.raw)
	}
	accounts := section("accounts")
	// The gate probes above also created accounts, so assert a floor, not an exact count.
	if accounts["clients"].(float64) < 1 || accounts["therapists"].(float64) < 3 || accounts["staff"].(float64) < 1 {
		t.Fatalf("account counts: %s", res.raw)
	}
	for _, key := range []string{"bookings", "care", "billing"} {
		section(key)
	}
	// Counts only: no person or content field may appear.
	for _, banned := range []string{"email", "name", "body", "note"} {
		if _, ok := res.body[banned]; ok {
			t.Errorf("overview exposes %q", banned)
		}
	}
}

func testSetVettingStep(t *testing.T, e *env) {
	admin, second := e.admin(), e.admin()
	_, profile := e.seedTherapist(therapistSpec{status: "pending"})
	if err := e.db.Exec("UPDATE therapist_profiles SET vetting_credentials = 'pending', vetting_cultural_review = 'pending', vetting_trial_sessions = 'pending' WHERE id = ?", profile.ID).Error; err != nil {
		t.Fatal(err)
	}
	e.licenseDocument(profile.ID)
	path := "/api/v1/admin/therapists/" + profile.ID.String() + "/vetting"
	set := func(step, outcome string) response {
		return e.do(http.MethodPost, path, admin.token, map[string]any{"step": step, "outcome": outcome})
	}
	// approve is the second reviewer's decision on the last step.
	approve := func(outcome string) response {
		return e.do(http.MethodPost, path, second.token, map[string]any{"step": "trialSessions", "outcome": outcome})
	}
	state := func() [4]string {
		var row [4]string
		got := e.therapistProfile(profile.UserID)
		row[0], row[1], row[2], row[3] = got.VettingCredentials, got.VettingCulturalReview, got.VettingTrialSessions, got.VettingStatus
		return row
	}
	expect := func(want [4]string, what string) {
		t.Helper()
		if got := state(); got != want {
			t.Fatalf("%s: credentials/culturalReview/trialSessions/status = %v, want %v", what, got, want)
		}
	}

	t.Run("invalid input", func(t *testing.T) {
		bad := map[string]any{
			"unknown step":    map[string]any{"step": "interview", "outcome": "passed"},
			"unknown outcome": map[string]any{"step": "credentials", "outcome": "approved"},
			"missing step":    map[string]any{"outcome": "passed"},
			"missing outcome": map[string]any{"step": "credentials"},
			"empty":           map[string]any{},
		}
		for name, body := range bad {
			e.expectError(e.do(http.MethodPost, path, admin.token, body), http.StatusBadRequest, "invalid", name)
		}
		e.expectError(e.do(http.MethodPost, "/api/v1/admin/therapists/not-a-uuid/vetting", admin.token, map[string]any{"step": "credentials", "outcome": "passed"}),
			http.StatusBadRequest, "invalid", "bad id")
		e.expectError(e.do(http.MethodPost, "/api/v1/admin/therapists/00000000-0000-4000-8000-000000000000/vetting", admin.token, map[string]any{"step": "credentials", "outcome": "passed"}),
			http.StatusBadRequest, "invalid", "unknown therapist")
		expect([4]string{"pending", "pending", "pending", "pending"}, "after rejected input")
	})

	t.Run("steps are locked until the earlier ones pass", func(t *testing.T) {
		e.expectError(set("culturalReview", "passed"), http.StatusConflict, "step_locked", "culturalReview first")
		e.expectError(set("trialSessions", "passed"), http.StatusConflict, "step_locked", "trialSessions first")
		e.expectError(set("trialSessions", "failed"), http.StatusConflict, "step_locked", "a failure is locked too")
		expect([4]string{"pending", "pending", "pending", "pending"}, "after locked attempts")
	})

	t.Run("status is derived at each step", func(t *testing.T) {
		e.expectOK(set("credentials", "passed"), "credentials")
		expect([4]string{"passed", "pending", "pending", "in_review"}, "credentials passed")
		e.expectError(set("trialSessions", "passed"), http.StatusConflict, "step_locked", "still locked")
		e.expectOK(set("culturalReview", "passed"), "culturalReview")
		expect([4]string{"passed", "passed", "pending", "in_review"}, "two passed")
		e.expectError(set("trialSessions", "passed"), http.StatusConflict, "second_reviewer_required", "one reviewer alone")
		e.expectOK(approve("passed"), "trialSessions")
		expect([4]string{"passed", "passed", "passed", "approved"}, "all passed")
	})

	t.Run("a step that is not passed resets later steps", func(t *testing.T) {
		e.expectOK(set("culturalReview", "failed"), "fail the middle step")
		expect([4]string{"passed", "failed", "pending", "rejected"}, "middle failed")
		e.expectError(set("trialSessions", "passed"), http.StatusConflict, "step_locked", "behind a failed step")

		e.expectOK(set("culturalReview", "passed"), "retry")
		e.expectOK(approve("passed"), "approve again")
		expect([4]string{"passed", "passed", "passed", "approved"}, "approved again")

		e.expectOK(set("credentials", "pending"), "re-open the first step")
		expect([4]string{"pending", "pending", "pending", "pending"}, "re-open resets every later step")

		e.expectOK(set("credentials", "passed"), "pass first")
		e.expectOK(set("culturalReview", "passed"), "pass second")
		e.expectOK(approve("passed"), "pass third")
		e.expectOK(set("credentials", "failed"), "fail the first step")
		expect([4]string{"failed", "pending", "pending", "rejected"}, "first failed resets the rest")
	})

	t.Run("a posted status is ignored", func(t *testing.T) {
		e.expectOK(set("credentials", "pending"), "reset")
		e.expectOK(e.do(http.MethodPost, path, admin.token, map[string]any{
			"step": "credentials", "outcome": "passed", "status": "approved", "vettingStatus": "approved",
		}), "extra fields")
		expect([4]string{"passed", "pending", "pending", "in_review"}, "derived, not posted")
	})

	t.Run("the queue shows the derived state", func(t *testing.T) {
		res := e.do(http.MethodGet, "/api/v1/admin/therapists/queue", admin.token, nil)
		for _, item := range res.body["therapists"].([]any) {
			row := item.(map[string]any)
			if row["id"] == profile.ID.String() && (row["vettingStatus"] != "in_review" || row["vettingCredentials"] != "passed") {
				t.Fatalf("queue row: %v", row)
			}
		}
	})
}

func testSetVettingStepConcurrentWrites(t *testing.T, e *env) {
	admin := e.admin()
	_, profile := e.seedTherapist(therapistSpec{status: "pending"})
	if err := e.db.Exec("UPDATE therapist_profiles SET vetting_credentials = 'pending', vetting_cultural_review = 'pending', vetting_trial_sessions = 'pending' WHERE id = ?", profile.ID).Error; err != nil {
		t.Fatal(err)
	}
	e.licenseDocument(profile.ID)
	path := "/api/v1/admin/therapists/" + profile.ID.String() + "/vetting"
	done := make(chan response, 6)
	for i := 0; i < 6; i++ {
		go func() {
			done <- e.do(http.MethodPost, path, admin.token, map[string]any{"step": "credentials", "outcome": "passed"})
		}()
	}
	for i := 0; i < 6; i++ {
		if res := <-done; res.code != http.StatusOK {
			t.Fatalf("concurrent write: %d %s", res.code, res.raw)
		}
	}
	got := e.therapistProfile(profile.UserID)
	if got.VettingCredentials != "passed" || got.VettingStatus != "in_review" {
		t.Fatalf("%+v", got)
	}
}
