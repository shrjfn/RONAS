package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ronas/api/internal/platform/crypto"
)

func intakeBody(over map[string]any) map[string]any {
	return merge(map[string]any{
		"concerns":         []string{"anxiety", "migration"},
		"preferredDialect": "farsi",
		"budgetTier":       "standard",
		"timezone":         "Europe/London",
		"preferredLocale":  "en",
	}, over)
}

func profileBody(over map[string]any) map[string]any {
	return merge(map[string]any{
		"name":             "Zahra Tester",
		"phone":            "+447700900123",
		"concerns":         []string{"grief"},
		"preferredDialect": "dari",
		"budgetTier":       "reduced",
	}, over)
}

func therapistBody(over map[string]any) map[string]any {
	return merge(map[string]any{
		"headline":          "Anxiety specialist",
		"bio":               "Fifteen years of practice.",
		"specialties":       []string{"anxiety", "grief"},
		"dialects":          []string{"farsi", "english"},
		"licenseCountry":    "de",
		"licenseNumber":     "LIC-12345",
		"sessionPriceCents": 5500,
		"timezone":          "Europe/Berlin",
	}, over)
}

func testRouteGates(t *testing.T, e *env) {
	client, therapist, therapistNo2FA, admin := e.client(), e.therapist(), e.therapistNo2FA(), e.admin()

	clientRoutes := [][2]string{
		{http.MethodPatch, "/api/v1/me/profile"},
		{http.MethodPatch, "/api/v1/me/preferences"},
		{http.MethodPut, "/api/v1/me/intake"},
		{http.MethodGet, "/api/v1/me/intake"},
		{http.MethodPost, "/api/v1/me/intro-offer"},
		{http.MethodGet, "/api/v1/matches"},
		{http.MethodPost, "/api/v1/matches/selection"},
		{http.MethodDelete, "/api/v1/matches/selection"},
	}
	for _, r := range clientRoutes {
		for who, token := range map[string]string{"anonymous": "", "bad token": "nope", "therapist": therapist.token, "admin": admin.token} {
			e.expectError(e.do(r[0], r[1], token, map[string]any{}), http.StatusUnauthorized, "unauthorized", who+" "+r[0]+" "+r[1])
		}
	}
	therapistRoutes := [][2]string{
		{http.MethodPut, "/api/v1/me/therapist-profile"},
		{http.MethodGet, "/api/v1/me/therapist-profile"},
	}
	for _, r := range therapistRoutes {
		for who, token := range map[string]string{"anonymous": "", "client": client.token, "admin": admin.token, "therapist without 2FA": therapistNo2FA.token} {
			e.expectError(e.do(r[0], r[1], token, map[string]any{}), http.StatusUnauthorized, "unauthorized", who+" "+r[0]+" "+r[1])
		}
	}
	adminRoutes := [][2]string{
		{http.MethodGet, "/api/v1/admin/therapists"},
		{http.MethodPost, "/api/v1/admin/therapists/" + therapist.id.String() + "/vetting"},
	}
	for _, r := range adminRoutes {
		for who, token := range map[string]string{"anonymous": "", "client": client.token, "therapist": therapist.token, "therapist without 2FA": therapistNo2FA.token} {
			e.expectError(e.do(r[0], r[1], token, map[string]any{"step": "credentials", "outcome": "passed"}), http.StatusUnauthorized, "unauthorized", who+" "+r[0]+" "+r[1])
		}
	}
	e.expectError(e.do(http.MethodGet, "/api/v1/me", "", nil), http.StatusUnauthorized, "unauthorized", "me anonymous")
	e.expectOK(e.do(http.MethodGet, "/api/v1/me", client.token, nil), "me as client")
}

func testMe(t *testing.T, e *env) {

	client := e.client()
	res := e.do(http.MethodGet, "/api/v1/me", client.token, nil)
	e.expectOK(res, "me before intake")
	if res.body["contextRole"] != "onboarding" || res.body["profile"] != nil {
		t.Fatalf("new client: %s", res.raw)
	}
	user := res.body["user"].(map[string]any)
	if user["id"] != client.id.String() || user["role"] != "client" || user["email"] != client.email || user["image"] != nil || user["twoFactorEnabled"] != false {
		t.Fatalf("user: %s", res.raw)
	}
	account := res.body["account"].(map[string]any)
	if account["emailVerified"] != false || account["phone"] != nil {
		t.Fatalf("account: %s", res.raw)
	}
	if _, err := time.Parse(time.RFC3339, account["createdAt"].(string)); err != nil || !strings.HasSuffix(account["createdAt"].(string), "Z") {
		t.Fatalf("createdAt is not RFC3339 UTC: %v", account["createdAt"])
	}

	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(map[string]any{"note": "A private note about my week"})), "intake")
	res = e.do(http.MethodGet, "/api/v1/me", client.token, nil)
	e.expectOK(res, "me after intake")
	if res.body["contextRole"] != "client" {
		t.Fatalf("client: %s", res.raw)
	}
	profile := res.body["profile"].(map[string]any)
	for _, key := range []string{"note", "intakeNoteEncrypted", "stripeCustomerId", "userId"} {
		if _, ok := profile[key]; ok {
			t.Fatalf("GET /me profile exposes %q", key)
		}
	}
	if strings.Contains(res.raw, "v1:") || strings.Contains(res.raw, "private note") {
		t.Fatal("GET /me leaked the note or its ciphertext")
	}
	if got := strList(t, profile["concerns"]); strings.Join(got, ",") != "anxiety,migration" {
		t.Fatalf("concerns %v", got)
	}

	admin := e.admin()
	res = e.do(http.MethodGet, "/api/v1/me", admin.token, nil)
	e.expectOK(res, "admin me")
	if res.body["contextRole"] != "admin" || res.body["profile"] != nil || res.body["user"].(map[string]any)["role"] != "admin" {
		t.Fatalf("an admin has no profile and never onboards: %s", res.raw)
	}
	super := e.newUser("super_admin", false)
	res = e.do(http.MethodGet, "/api/v1/me", super.token, nil)
	e.expectOK(res, "super admin me")
	if res.body["contextRole"] != "admin" || res.body["profile"] != nil {
		t.Fatalf("the super admin never onboards either: %s", res.raw)
	}

	therapist := e.therapist()
	res = e.do(http.MethodGet, "/api/v1/me", therapist.token, nil)
	e.expectOK(res, "therapist me")
	if res.body["contextRole"] != "onboarding" || res.body["profile"] != nil {
		t.Fatalf("therapist without profile: %s", res.raw)
	}
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/therapist-profile", therapist.token, therapistBody(nil)), "therapist profile")
	res = e.do(http.MethodGet, "/api/v1/me", therapist.token, nil)
	if res.body["contextRole"] != "therapist" {
		t.Fatalf("therapist: %s", res.raw)
	}
	if _, ok := res.body["profile"].(map[string]any)["stripeAccountId"]; ok {
		t.Fatal("GET /me exposes stripeAccountId")
	}
}

func testIntakeValidation(t *testing.T, e *env) {
	client := e.client()
	long := func(n int) string { return strings.Repeat("a", n) }

	invalid := map[string]map[string]any{
		"no concerns":        {"concerns": []string{}},
		"concerns missing":   {"concerns": missing{}},
		"nine concerns":      {"concerns": []string{"anxiety", "depression", "relationships", "family", "migration", "identity", "grief", "stress", "anxiety"}},
		"unknown concern":    {"concerns": []string{"boredom"}},
		"concerns not array": {"concerns": "anxiety"},
		"unknown dialect":    {"preferredDialect": "klingon"},
		"unknown tier":       {"budgetTier": "free"},
		"unknown locale":     {"preferredLocale": "de"},
		"unresolved zone":    {"timezone": "Mars/Olympus"},
		"empty zone":         {"timezone": ""},
		"zone too long":      {"timezone": long(65)},
		"note too long":      {"note": long(2001)},
		"note not string":    {"note": 7},
	}
	for name, over := range invalid {
		e.expectError(e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(over)), http.StatusBadRequest, "invalid", name)
	}
	for name, raw := range map[string]string{"empty body": "", "not json": "{", "two values": "{} {}", "array": "[]"} {
		e.expectError(e.do(http.MethodPut, "/api/v1/me/intake", client.token, raw), http.StatusBadRequest, "invalid", name)
	}
	var count int64
	e.db.Table("client_profiles").Where("user_id = ?", client.id).Count(&count)
	if count != 0 {
		t.Fatal("a rejected intake created a profile")
	}

	// Boundaries that are allowed.
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(map[string]any{
		"note":     long(2000),
		"timezone": "Asia/Tehran",
		"concerns": []string{"anxiety", "depression", "relationships", "family", "migration", "identity", "grief", "stress"},
	})), "2000-character note and all eight concerns")
	// The note is trimmed before the length check, and whitespace alone is no note.
	e.classifier.reset()
	res := e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(map[string]any{"note": "   \n\t  "}))
	e.expectOK(res, "whitespace note")
	if e.clientProfile(client.id).IntakeNoteEncrypted != nil {
		t.Fatal("a whitespace-only note was stored")
	}
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(map[string]any{"note": "  " + long(2000) + "  "})), "padded 2000-character note")
}

func testIntakeEncryptionRoundTrip(t *testing.T, e *env) {
	client := e.client()
	const note = "  I have been sleeping badly since the move to Toronto.  "
	e.track("sleeping badly", "Toronto")

	res := e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(map[string]any{"note": note}))
	e.expectOK(res, "save")
	if res.body["crisisFlagged"] != false {
		t.Fatalf("crisisFlagged: %s", res.raw)
	}

	stored := e.clientProfile(client.id)
	if stored.IntakeNoteEncrypted == nil || !strings.HasPrefix(*stored.IntakeNoteEncrypted, "v1:") {
		t.Fatal("the note was not stored as v1 ciphertext")
	}
	if strings.Contains(*stored.IntakeNoteEncrypted, "sleeping") {
		t.Fatal("plaintext in the stored value")
	}
	// An independent cipher with the known key reads what the API wrote.
	independent, err := crypto.New(fixtureKey, true)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := independent.Decrypt(*stored.IntakeNoteEncrypted)
	if err != nil || plain != strings.TrimSpace(note) {
		t.Fatalf("stored note does not decrypt to the trimmed input: %v", err)
	}

	res = e.do(http.MethodGet, "/api/v1/me/intake", client.token, nil)
	e.expectOK(res, "read")
	profile := res.body["profile"].(map[string]any)
	if profile["note"] != strings.TrimSpace(note) {
		t.Fatalf("note round trip: %v", profile["note"])
	}
	if _, ok := profile["intakeNoteEncrypted"]; ok || strings.Contains(res.raw, "v1:") {
		t.Fatal("ciphertext in the response")
	}
	for _, key := range []string{"id", "concerns", "preferredDialect", "budgetTier", "timezone", "preferredLocale", "note",
		"intakeCrisisFlagged", "introOfferAnsweredAt", "introSessionOptIn", "shareProgressWithTherapist",
		"autoRenewOptIn", "autoSubscriptionActivatedAt", "selectedTherapistId"} {
		if _, ok := profile[key]; !ok {
			t.Errorf("GET /me/intake is missing %q", key)
		}
	}

	// A second save replaces the note with fresh ciphertext. Saving without a note clears it.
	first := *stored.IntakeNoteEncrypted
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(map[string]any{"note": strings.TrimSpace(note)})), "resave")
	if *e.clientProfile(client.id).IntakeNoteEncrypted == first {
		t.Fatal("the IV was reused")
	}
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(map[string]any{"preferredDialect": "dari"})), "save without note")
	cleared := e.clientProfile(client.id)
	if cleared.IntakeNoteEncrypted != nil || cleared.PreferredDialect != "dari" {
		t.Fatal("saving without a note kept the old note")
	}
	res = e.do(http.MethodGet, "/api/v1/me/intake", client.token, nil)
	if res.body["profile"].(map[string]any)["note"] != nil {
		t.Fatalf("note after clear: %s", res.raw)
	}
}

func testIntakeReadsNodeFixture(t *testing.T, e *env) {
	client := e.client()
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(nil)), "create profile")
	// A ciphertext made by the body of encrypt() in src/lib/crypto.ts.
	if err := e.db.Exec("UPDATE client_profiles SET intake_note_encrypted = ? WHERE user_id = ?", fixtureCiphertext, client.id).Error; err != nil {
		t.Fatal(err)
	}
	res := e.do(http.MethodGet, "/api/v1/me/intake", client.token, nil)
	e.expectOK(res, "read fixture")
	if res.body["profile"].(map[string]any)["note"] != fixturePlaintext {
		t.Fatalf("fixture note: %v", res.body["profile"])
	}

	// A row that cannot be decrypted does not take the page down and does not leak.
	if err := e.db.Exec("UPDATE client_profiles SET intake_note_encrypted = 'v1:AAAA' WHERE user_id = ?", client.id).Error; err != nil {
		t.Fatal(err)
	}
	res = e.do(http.MethodGet, "/api/v1/me/intake", client.token, nil)
	e.expectOK(res, "read corrupt")
	if res.body["profile"].(map[string]any)["note"] != nil {
		t.Fatalf("corrupt note: %s", res.raw)
	}
}

func testIntakeNoteIsOwnerOnly(t *testing.T, e *env) {
	owner, other := e.client(), e.client()
	therapist, admin := e.therapist(), e.admin()
	e.track("only the owner reads this")
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", owner.token, intakeBody(map[string]any{"note": "only the owner reads this"})), "owner saves")
	e.seedTherapist(therapistSpec{})

	e.expectError(e.do(http.MethodGet, "/api/v1/me/intake", other.token, nil), http.StatusNotFound, "no_profile", "other client without a profile")
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", other.token, intakeBody(map[string]any{"note": "another person's note"})), "other saves")
	res := e.do(http.MethodGet, "/api/v1/me/intake", other.token, nil)
	if res.body["profile"].(map[string]any)["note"] != "another person's note" {
		t.Fatalf("other client read: %s", res.raw)
	}
	e.expectError(e.do(http.MethodGet, "/api/v1/me/intake", therapist.token, nil), http.StatusUnauthorized, "unauthorized", "therapist")
	e.expectError(e.do(http.MethodGet, "/api/v1/me/intake", admin.token, nil), http.StatusUnauthorized, "unauthorized", "admin")

	// No other response in this phase carries the note or ciphertext.
	for _, r := range []response{
		e.do(http.MethodGet, "/api/v1/me", owner.token, nil),
		e.do(http.MethodGet, "/api/v1/matches", owner.token, nil),
		e.do(http.MethodGet, "/api/v1/admin/therapists", admin.token, nil),
	} {
		if strings.Contains(r.raw, "v1:") || strings.Contains(r.raw, "owner reads this") {
			t.Fatal("a response other than the owner's intake read carries the note")
		}
	}
}

func testCrisisFlagOnIntake(t *testing.T, e *env) {
	save := func(router string, token string, note any) response {
		return e.call(router, http.MethodPut, "/api/v1/me/intake", token, intakeBody(map[string]any{"note": note}))
	}

	t.Run("keyword hit flags and still saves", func(t *testing.T) {
		client := e.client()
		e.classifier.reset()
		res := save(routerNoKey, client.token, "Some days I want to kill myself")
		e.expectOK(res, "save")
		if res.body["crisisFlagged"] != true {
			t.Fatalf("crisisFlagged: %s", res.raw)
		}
		stored := e.clientProfile(client.id)
		if !stored.IntakeCrisisFlagged || stored.IntakeNoteEncrypted == nil {
			t.Fatal("a flagged note must be stored with the flag and the ciphertext")
		}
		if len(e.classifier.calls) != 0 {
			t.Fatal("the classifier ran after a keyword hit")
		}
		read := e.do(http.MethodGet, "/api/v1/me/intake", client.token, nil)
		if read.body["profile"].(map[string]any)["intakeCrisisFlagged"] != true {
			t.Fatalf("flag not returned: %s", read.raw)
		}
		if m := e.do(http.MethodGet, "/api/v1/me", client.token, nil); m.body["profile"].(map[string]any)["intakeCrisisFlagged"] != true {
			t.Fatal("flag missing from /me")
		}
	})

	t.Run("persian keyword", func(t *testing.T) {
		client := e.client()
		res := save(routerNoKey, client.token, "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645 \u062e\u0648\u062f\u06a9\u0634\u06cc \u06a9\u0646\u0645")
		e.expectOK(res, "save")
		if res.body["crisisFlagged"] != true {
			t.Fatalf("persian keyword missed: %s", res.raw)
		}
	})

	t.Run("no api key does not fail open after keywords miss", func(t *testing.T) {
		client := e.client()
		e.classifier.says(`{"crisis": true}`)
		res := save(routerNoKey, client.token, "I am a bit tired this month")
		e.expectOK(res, "save")
		if res.body["crisisFlagged"] != false || e.clientProfile(client.id).IntakeCrisisFlagged {
			t.Fatalf("a missing key flagged the note: %s", res.raw)
		}
		if len(e.classifier.calls) != 0 {
			t.Fatal("the classifier ran without an API key")
		}
	})

	t.Run("classifier outcomes with a key", func(t *testing.T) {
		cases := []struct {
			name  string
			setup func()
			want  bool
		}{
			{"exact crisis false", func() { e.classifier.says(`{"crisis": false}`) }, false},
			{"crisis true", func() { e.classifier.says(`{"crisis": true}`) }, true},
			{"error fails open", func() { e.classifier.reset(); e.classifier.err = errBoom }, true},
			{"not json fails open", func() { e.classifier.says(`probably fine`) }, true},
			{"missing field fails open", func() { e.classifier.says(`{}`) }, true},
			{"no content fails open", func() { e.classifier.reset() }, true},
		}
		for _, tc := range cases {
			client := e.client()
			tc.setup()
			res := save(routerWithKey, client.token, "Work has been stressful lately")
			e.expectOK(res, tc.name)
			if res.body["crisisFlagged"] != tc.want || e.clientProfile(client.id).IntakeCrisisFlagged != tc.want {
				t.Errorf("%s: want %v, got %s", tc.name, tc.want, res.raw)
			}
			if len(e.classifier.calls) != 1 || e.classifier.calls[0].Model != "classifier-test" {
				t.Errorf("%s: classifier calls %+v", tc.name, e.classifier.calls)
			}
		}
	})

	t.Run("empty note skips detection and clears an earlier flag", func(t *testing.T) {
		client := e.client()
		e.expectOK(save(routerNoKey, client.token, "I want to end it all"), "flagged save")
		if !e.clientProfile(client.id).IntakeCrisisFlagged {
			t.Fatal("setup")
		}
		e.classifier.reset()
		res := save(routerWithKey, client.token, "")
		e.expectOK(res, "empty note")
		if res.body["crisisFlagged"] != false || e.clientProfile(client.id).IntakeCrisisFlagged || len(e.classifier.calls) != 0 {
			t.Fatalf("empty note: %s", res.raw)
		}
	})
}

func testUpdateProfile(t *testing.T, e *env) {
	client := e.client()
	e.expectError(e.do(http.MethodPatch, "/api/v1/me/profile", client.token, profileBody(nil)), http.StatusNotFound, "no_profile", "before intake")

	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(nil)), "intake")
	long := func(n int) string { return strings.Repeat("a", n) }
	invalid := map[string]map[string]any{
		"empty name":        {"name": ""},
		"blank name":        {"name": "   "},
		"name too long":     {"name": long(81)},
		"phone no plus":     {"phone": "447700900123"},
		"phone leading 0":   {"phone": "+0447700900123"},
		"phone too short":   {"phone": "+1234567"},
		"phone too long":    {"phone": "+" + strings.Repeat("1", 21)},
		"phone has spaces":  {"phone": "+44 7700 900123"},
		"phone fifteen+1":   {"phone": "+1234567890123456"},
		"no concerns":       {"concerns": []string{}},
		"unknown concern":   {"concerns": []string{"anger"}},
		"nine concerns":     {"concerns": []string{"anxiety", "anxiety", "anxiety", "anxiety", "anxiety", "anxiety", "anxiety", "anxiety", "anxiety"}},
		"unknown dialect":   {"preferredDialect": "arabic"},
		"unknown tier":      {"budgetTier": "premium"},
		"concerns required": {"concerns": missing{}},
	}
	for name, over := range invalid {
		e.expectError(e.do(http.MethodPatch, "/api/v1/me/profile", client.token, profileBody(over)), http.StatusBadRequest, "invalid", name)
	}

	e.track("+447700900123", "Zahra Tester")
	e.expectOK(e.do(http.MethodPatch, "/api/v1/me/profile", client.token, profileBody(map[string]any{"name": "  Zahra Tester  "})), "update")
	user := e.userRow(client.id)
	if user.Name != "Zahra Tester" || user.Phone == nil || *user.Phone != "+447700900123" {
		t.Fatalf("user row: %+v", user)
	}
	profile := e.clientProfile(client.id)
	if profile.PreferredDialect != "dari" || profile.BudgetTier != "reduced" || string(profile.Concerns) != `["grief"]` {
		t.Fatalf("profile row: %+v", profile)
	}

	// An empty phone clears the number; an omitted phone defaults to empty.
	e.expectOK(e.do(http.MethodPatch, "/api/v1/me/profile", client.token, profileBody(map[string]any{"phone": ""})), "clear phone")
	if e.userRow(client.id).Phone != nil {
		t.Fatal("an empty phone did not clear the number")
	}
	e.expectOK(e.do(http.MethodPatch, "/api/v1/me/profile", client.token, profileBody(nil)), "set phone again")
	e.expectOK(e.do(http.MethodPatch, "/api/v1/me/profile", client.token, profileBody(map[string]any{"phone": missing{}})), "omit phone")
	if e.userRow(client.id).Phone != nil {
		t.Fatal("an omitted phone kept the old number")
	}
	// The intake answers the profile form does not own are left alone.
	if got := e.clientProfile(client.id); got.Timezone != "Europe/London" || got.PreferredLocale != "en" {
		t.Fatalf("profile update touched intake-only fields: %+v", got)
	}
}

func testUpdatePreferences(t *testing.T, e *env) {
	client := e.client()
	body := func(over map[string]any) map[string]any {
		return merge(map[string]any{"timezone": "Asia/Dubai", "preferredLocale": "fa", "shareProgressWithTherapist": true}, over)
	}
	e.expectError(e.do(http.MethodPatch, "/api/v1/me/preferences", client.token, body(nil)), http.StatusNotFound, "no_profile", "before intake")
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(nil)), "intake")

	invalid := map[string]map[string]any{
		"unresolved zone": {"timezone": "Nowhere/Land"},
		"empty zone":      {"timezone": ""},
		"zone too long":   {"timezone": strings.Repeat("z", 65)},
		"local":           {"timezone": "Local"},
		"bad locale":      {"preferredLocale": "fr"},
		"share missing":   {"shareProgressWithTherapist": missing{}},
		"share not bool":  {"shareProgressWithTherapist": "yes"},
	}
	for name, over := range invalid {
		e.expectError(e.do(http.MethodPatch, "/api/v1/me/preferences", client.token, body(over)), http.StatusBadRequest, "invalid", name)
	}
	e.expectOK(e.do(http.MethodPatch, "/api/v1/me/preferences", client.token, body(nil)), "update")
	got := e.clientProfile(client.id)
	if got.Timezone != "Asia/Dubai" || got.PreferredLocale != "fa" || !got.ShareProgressWithTherapist {
		t.Fatalf("preferences: %+v", got)
	}
	e.expectOK(e.do(http.MethodPatch, "/api/v1/me/preferences", client.token, body(map[string]any{"shareProgressWithTherapist": false})), "turn sharing off")
	if e.clientProfile(client.id).ShareProgressWithTherapist {
		t.Fatal("sharing stayed on")
	}
}

func testIntroOffer(t *testing.T, e *env) {
	client := e.client()
	e.expectError(e.do(http.MethodPost, "/api/v1/me/intro-offer", client.token, map[string]any{"optIn": true}), http.StatusNotFound, "no_profile", "before intake")
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/intake", client.token, intakeBody(nil)), "intake")
	if e.clientProfile(client.id).IntroOfferAnsweredAt != nil {
		t.Fatal("setup: the offer starts unanswered")
	}
	for name, body := range map[string]any{"missing": map[string]any{}, "string": map[string]any{"optIn": "true"}, "null": map[string]any{"optIn": nil}} {
		e.expectError(e.do(http.MethodPost, "/api/v1/me/intro-offer", client.token, body), http.StatusBadRequest, "invalid", name)
	}
	if e.clientProfile(client.id).IntroOfferAnsweredAt != nil {
		t.Fatal("a rejected answer stamped the offer")
	}

	// Skipping is an answer: it stamps the offer and does not opt in.
	e.expectOK(e.do(http.MethodPost, "/api/v1/me/intro-offer", client.token, map[string]any{"optIn": false}), "skip")
	got := e.clientProfile(client.id)
	if got.IntroOfferAnsweredAt == nil || got.IntroSessionOptIn {
		t.Fatalf("skip: %+v", got)
	}
	e.expectOK(e.do(http.MethodPost, "/api/v1/me/intro-offer", client.token, map[string]any{"optIn": true}), "change mind")
	got = e.clientProfile(client.id)
	if got.IntroOfferAnsweredAt == nil || !got.IntroSessionOptIn {
		t.Fatalf("opt in: %+v", got)
	}
	res := e.do(http.MethodGet, "/api/v1/me/intake", client.token, nil)
	profile := res.body["profile"].(map[string]any)
	if profile["introSessionOptIn"] != true || profile["introOfferAnsweredAt"] == nil {
		t.Fatalf("intake read: %s", res.raw)
	}
	if ts, err := time.Parse(time.RFC3339, profile["introOfferAnsweredAt"].(string)); err != nil || time.Since(ts) > time.Minute {
		t.Fatalf("introOfferAnsweredAt: %v", profile["introOfferAnsweredAt"])
	}
}

func testTherapistProfile(t *testing.T, e *env) {
	th := e.therapist()
	e.expectError(e.do(http.MethodGet, "/api/v1/me/therapist-profile", th.token, nil), http.StatusNotFound, "no_profile", "before save")

	long := func(n int) string { return strings.Repeat("a", n) }
	invalid := map[string]map[string]any{
		"empty headline":       {"headline": ""},
		"headline too long":    {"headline": long(121)},
		"empty bio":            {"bio": ""},
		"bio too long":         {"bio": long(2001)},
		"nameFa too long":      {"nameFa": long(121)},
		"headlineFa too long":  {"headlineFa": long(121)},
		"bioFa too long":       {"bioFa": long(2001)},
		"no specialties":       {"specialties": []string{}},
		"unknown specialty":    {"specialties": []string{"astrology"}},
		"no dialects":          {"dialects": []string{}},
		"unknown dialect":      {"dialects": []string{"latin"}},
		"unknown approach":     {"approaches": []string{"astrology"}},
		"duplicate approach":   {"approaches": []string{"cbt", "cbt"}},
		"too many approaches":  {"approaches": []string{"cbt", "act", "emdr", "dbt", "schema", "mindfulness", "integrative"}},
		"approaches string":    {"approaches": "cbt"},
		"country one letter":   {"licenseCountry": "d"},
		"country three":        {"licenseCountry": "deu"},
		"country empty":        {"licenseCountry": ""},
		"region too long":      {"licenseRegion": long(65)},
		"empty license number": {"licenseNumber": ""},
		"license too long":     {"licenseNumber": long(65)},
		"price below range":    {"sessionPriceCents": 999},
		"price above range":    {"sessionPriceCents": 50001},
		"price fractional":     {"sessionPriceCents": 1500.5},
		"price string":         {"sessionPriceCents": "5500"},
		"unresolved zone":      {"timezone": "Atlantis/Deep"},
		"empty zone":           {"timezone": ""},
		"zone too long":        {"timezone": long(65)},
	}
	for name, over := range invalid {
		e.expectError(e.do(http.MethodPut, "/api/v1/me/therapist-profile", th.token, therapistBody(over)), http.StatusBadRequest, "invalid", name)
	}
	var count int64
	e.db.Table("therapist_profiles").Where("user_id = ?", th.id).Count(&count)
	if count != 0 {
		t.Fatal("a rejected profile was stored")
	}

	// Limits that are allowed, including the price edges.
	for _, price := range []int{1000, 50000} {
		e.expectOK(e.do(http.MethodPut, "/api/v1/me/therapist-profile", th.token, therapistBody(map[string]any{
			"sessionPriceCents": price, "headline": long(120), "bio": long(2000), "nameFa": long(120), "bioFa": long(2000), "licenseRegion": long(64), "licenseNumber": long(64),
		})), "price edge")
	}
	// No price: the platform's session price is stored (audit F-40).
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/therapist-profile", th.token, therapistBody(map[string]any{
		"sessionPriceCents": missing{},
	})), "no price")
	var planPrice int32
	e.db.Raw(`SELECT price_cents FROM pricing_plans WHERE type = 'session' AND active ORDER BY created_at DESC LIMIT 1`).Scan(&planPrice)
	if row := e.therapistProfile(th.id); planPrice == 0 || row.SessionPriceCents != planPrice {
		t.Fatalf("a profile with no price takes the session plan price %d, got %d", planPrice, row.SessionPriceCents)
	}
	for name, code := range map[string]string{"retired code": "SU", "not a country": "ZZ", "region code": "EU"} {
		e.expectError(e.do(http.MethodPut, "/api/v1/me/therapist-profile", th.token, therapistBody(map[string]any{"licenseCountry": code})),
			http.StatusBadRequest, "invalid", name)
	}
	e.track("LIC-12345")
	res := e.do(http.MethodPut, "/api/v1/me/therapist-profile", th.token, therapistBody(map[string]any{
		"currency": "EUR", "nameFa": "", "licenseRegion": "", "sessionPriceCents": 5500.0,
		"approaches": []string{"cbt", "emdr"},
	}))
	e.expectOK(res, "save")
	row := e.therapistProfile(th.id)
	if row.LicenseCountry == nil || *row.LicenseCountry != "DE" {
		t.Fatalf("licenseCountry must be stored uppercased, got %v", row.LicenseCountry)
	}
	if row.Currency != "USD" {
		t.Fatalf("currency %q: the body must not choose it", row.Currency)
	}
	if row.NameFa != nil {
		t.Fatal("an empty nameFa is stored as null")
	}
	if row.LicenseRegion == nil || *row.LicenseRegion != "" {
		t.Fatal("an empty licenseRegion is kept as an empty string, as in the current app")
	}
	if row.SessionPriceCents != 5500 || row.VettingStatus != "pending" || row.CancellationWindowHours != 24 || row.PayoutsEnabled {
		t.Fatalf("defaults: %+v", row)
	}

	res = e.do(http.MethodGet, "/api/v1/me/therapist-profile", th.token, nil)
	e.expectOK(res, "read")
	profile := res.body["profile"].(map[string]any)
	if got, _ := profile["approaches"].([]any); len(got) != 2 || got[0] != "cbt" || got[1] != "emdr" {
		t.Fatalf("approaches read back as %v", profile["approaches"])
	}
	for _, key := range []string{"id", "headline", "bio", "nameFa", "headlineFa", "bioFa", "specialties", "dialects", "licenseCountry",
		"licenseRegion", "licenseNumber", "sessionPriceCents", "currency", "timezone", "payoutsEnabled", "vettingStatus",
		"vettingCredentials", "vettingCulturalReview", "vettingTrialSessions", "cancellationWindowHours"} {
		if _, ok := profile[key]; !ok {
			t.Errorf("therapist profile read is missing %q", key)
		}
	}
	if _, ok := profile["stripeAccountId"]; ok {
		t.Fatal("stripeAccountId is exposed")
	}
	if profile["licenseCountry"] != "DE" || profile["sessionPriceCents"] != float64(5500) || profile["currency"] != "USD" {
		t.Fatalf("read: %s", res.raw)
	}
}

func testTherapistProfileUpdateResetsVetting(t *testing.T, e *env) {
	th := e.therapist()
	admin := e.admin()
	e.expectOK(e.do(http.MethodPut, "/api/v1/me/therapist-profile", th.token, therapistBody(nil)), "create")
	profile := e.therapistProfile(th.id)
	e.licenseDocument(profile.ID)
	second := e.admin()
	for i, step := range []string{"credentials", "culturalReview", "trialSessions"} {
		reviewer := admin
		if i == 2 {
			reviewer = second
		}
		e.expectOK(e.do(http.MethodPost, "/api/v1/admin/therapists/"+profile.ID.String()+"/vetting", reviewer.token,
			map[string]any{"step": step, "outcome": "passed"}), step)
	}
	if got := e.therapistProfile(th.id); got.VettingStatus != "approved" {
		t.Fatalf("setup: %s", got.VettingStatus)
	}
	// Fields the profile form does not own survive an edit.
	if err := e.db.Exec("UPDATE therapist_profiles SET payouts_enabled = true, cancellation_window_hours = 48, stripe_account_id = 'acct_test' WHERE id = ?", profile.ID).Error; err != nil {
		t.Fatal(err)
	}

	e.expectOK(e.do(http.MethodPut, "/api/v1/me/therapist-profile", th.token, therapistBody(map[string]any{"headline": "Edited headline"})), "edit")
	got := e.therapistProfile(th.id)
	if got.ID != profile.ID {
		t.Fatal("an edit replaced the row")
	}
	if got.VettingStatus != "pending" || got.VettingCredentials != "pending" || got.VettingCulturalReview != "pending" || got.VettingTrialSessions != "pending" {
		t.Fatalf("an edit must send every step back to pending: %+v", got)
	}
	if got.Headline == nil || *got.Headline != "Edited headline" {
		t.Fatal("the edit was not saved")
	}
	if !got.PayoutsEnabled || got.CancellationWindowHours != 48 || got.StripeAccountID == nil || !got.CreatedAt.Equal(profile.CreatedAt) {
		t.Fatalf("an edit touched payout or policy fields: %+v", got)
	}
}
