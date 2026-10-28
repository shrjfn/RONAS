package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
)

func (e *env) mood(token string, body map[string]any) response {
	return e.do(http.MethodPost, "/api/v1/progress/mood", token, body)
}

func (e *env) progress(token string) response {
	e.t.Helper()
	res := e.do(http.MethodGet, "/api/v1/progress", token, nil)
	e.expectOK(res, "progress")
	return res
}

func (e *env) goalRow(id string) model.Goal {
	e.t.Helper()
	var g model.Goal
	if err := e.db.Where("id = ?", id).Take(&g).Error; err != nil {
		e.t.Fatal(err)
	}
	return g
}

func testProgressBasics(t *testing.T, e *env) {
	c := e.intakeClient(nil)
	id := e.clientProfileID(c)
	bare := e.client()
	other := e.intakeClient(nil)

	// Every progress call is a client call; a client with no profile is unauthorized too.
	someGoal := uuid.NewString()
	calls := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/progress", nil},
		{http.MethodPost, "/api/v1/progress/mood", map[string]any{"score": 3}},
		{http.MethodPost, "/api/v1/progress/goals", map[string]any{"title": "walk daily"}},
		{http.MethodPost, "/api/v1/progress/goals/" + someGoal + "/toggle", nil},
		{http.MethodPut, "/api/v1/progress/sharing", map[string]any{"share": true}},
	}
	for _, tc := range calls {
		for name, token := range map[string]string{"anonymous": "", "therapist": e.therapist().token, "admin": e.admin().token, "client with no profile": bare.token} {
			e.expectError(e.do(tc.method, tc.path, token, tc.body), http.StatusUnauthorized, "unauthorized", tc.method+" "+tc.path+" as "+name)
		}
	}

	// Mood.
	for name, body := range map[string]map[string]any{
		"zero":         {"score": 0},
		"six":          {"score": 6},
		"negative":     {"score": -1},
		"fractional":   {"score": 1.5},
		"text":         {"score": "3"},
		"missing":      {},
		"null":         {"score": nil},
		"long note":    {"score": 3, "note": strings.Repeat("n", 1001)},
		"note as list": {"score": 3, "note": []string{"a"}},
	} {
		e.expectError(e.mood(c.token, body), http.StatusBadRequest, "invalid", "mood "+name)
	}
	if n := e.count("mood_entries", "client_id = ?", id); n != 0 {
		t.Fatalf("invalid check-ins stored %d rows", n)
	}
	note := "Slept badly and skipped lunch again"
	e.track(note)
	for _, score := range []int{1, 5} {
		e.expectOK(e.mood(c.token, map[string]any{"score": score}), "boundary score")
	}
	e.expectOK(e.mood(c.token, map[string]any{"score": 3, "note": "   "}), "blank note")
	e.expectOK(e.mood(c.token, map[string]any{"score": 2, "note": strings.Repeat("n", 1000)}), "note at the cap")
	e.expectOK(e.mood(c.token, map[string]any{"score": 4, "note": "  " + note + "  "}), "note")
	var stored []model.MoodEntry
	if err := e.db.Where("client_id = ?", id).Order("created_at, id").Find(&stored).Error; err != nil || len(stored) != 5 {
		t.Fatalf("stored moods: %d %v", len(stored), err)
	}
	blanks := 0
	for _, m := range stored {
		if m.NoteEncrypted == nil {
			blanks++
			continue
		}
		if !strings.HasPrefix(*m.NoteEncrypted, "v1:") || strings.Contains(*m.NoteEncrypted, "Slept") {
			t.Fatalf("mood note at rest: %q", *m.NoteEncrypted)
		}
	}
	if blanks != 3 {
		t.Fatalf("%d entries have no note, want 3 (two without one and a blank one)", blanks)
	}

	// Older than 30 days is left out, and a read is capped at 100.
	old := model.MoodEntry{ID: uuid.New(), ClientID: id, Score: 1, CreatedAt: time.Now().UTC().Add(-31 * 24 * time.Hour)}
	if err := e.db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	res := e.progress(c.token)
	moods := items(t, res.body["moods"])
	if len(moods) != 5 {
		t.Fatalf("moods: %s", res.raw)
	}
	if moods[0]["note"] != note || moods[0]["score"].(float64) != 4 || moods[1]["note"] != strings.Repeat("n", 1000) {
		t.Fatalf("newest first with decrypted notes: %s", res.raw)
	}
	if moods[2]["note"] != nil {
		t.Fatal("a blank note should read back as null")
	}
	var bulk []model.MoodEntry
	for i := 0; i < 105; i++ {
		bulk = append(bulk, model.MoodEntry{ID: uuid.New(), ClientID: id, Score: 3, CreatedAt: time.Now().UTC().Add(-time.Duration(i+1) * time.Minute)})
	}
	if err := e.db.Create(&bulk).Error; err != nil {
		t.Fatal(err)
	}
	if got := len(items(t, e.progress(c.token).body["moods"])); got != 100 {
		t.Fatalf("a read returned %d moods", got)
	}

	// Goals.
	for name, body := range map[string]map[string]any{
		"empty": {"title": ""}, "blank": {"title": "  "}, "too long": {"title": strings.Repeat("g", 201)}, "missing": {}, "null": {"title": nil},
	} {
		e.expectError(e.do(http.MethodPost, "/api/v1/progress/goals", c.token, body), http.StatusBadRequest, "invalid", "goal "+name)
	}
	goal := "Walk to the park every morning"
	e.track(goal)
	e.expectOK(e.do(http.MethodPost, "/api/v1/progress/goals", c.token, map[string]any{"title": "  " + goal + "  "}), "goal")
	e.expectOK(e.do(http.MethodPost, "/api/v1/progress/goals", c.token, map[string]any{"title": strings.Repeat("g", 200)}), "goal at the cap")
	var rawTitle string
	if err := e.db.Raw(`SELECT title_encrypted FROM goals WHERE client_id = ? ORDER BY created_at LIMIT 1`, id).Scan(&rawTitle).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rawTitle, "v1:") || strings.Contains(rawTitle, "park") {
		t.Fatalf("goal at rest: %q", rawTitle)
	}
	goals := items(t, e.progress(c.token).body["goals"])
	if len(goals) != 2 || goals[1]["title"] != goal || goals[1]["status"] != "active" {
		t.Fatalf("goals: %#v", goals)
	}
	goalID := goals[1]["id"].(string)
	toggle := "/api/v1/progress/goals/" + goalID + "/toggle"
	e.expectOK(e.do(http.MethodPost, toggle, c.token, nil), "toggle to done")
	if g := e.goalRow(goalID); g.Status != "done" || g.CompletedAt == nil {
		t.Fatalf("done goal: %+v", g)
	}
	e.expectOK(e.do(http.MethodPost, toggle, c.token, nil), "toggle back")
	if g := e.goalRow(goalID); g.Status != "active" || g.CompletedAt != nil {
		t.Fatalf("reopened goal: %+v", g)
	}
	// Another client's goal, an unknown goal, and a malformed id are all invalid.
	e.expectError(e.do(http.MethodPost, toggle, other.token, nil), http.StatusBadRequest, "invalid", "someone else's goal")
	e.expectError(e.do(http.MethodPost, "/api/v1/progress/goals/"+uuid.NewString()+"/toggle", c.token, nil), http.StatusBadRequest, "invalid", "unknown goal")
	e.expectError(e.do(http.MethodPost, "/api/v1/progress/goals/nope/toggle", c.token, nil), http.StatusBadRequest, "invalid", "malformed goal id")
	if g := e.goalRow(goalID); g.Status != "active" {
		t.Fatal("another client changed a goal")
	}
	if len(items(t, e.progress(other.token).body["goals"])) != 0 {
		t.Fatal("goals leaked across clients")
	}

	// Sharing.
	for name, body := range map[string]any{"missing": map[string]any{}, "text": map[string]any{"share": "yes"}, "null": map[string]any{"share": nil}, "number": map[string]any{"share": 1}} {
		e.expectError(e.do(http.MethodPut, "/api/v1/progress/sharing", c.token, body), http.StatusBadRequest, "invalid", "sharing "+name)
	}
	if e.clientProfile(c.id).ShareProgressWithTherapist {
		t.Fatal("sharing starts off")
	}
	e.expectOK(e.do(http.MethodPut, "/api/v1/progress/sharing", c.token, map[string]any{"share": true}), "share on")
	if !e.clientProfile(c.id).ShareProgressWithTherapist {
		t.Fatal("sharing was not turned on")
	}
	e.expectOK(e.do(http.MethodPut, "/api/v1/progress/sharing", c.token, map[string]any{"share": false}), "share off")
	if e.clientProfile(c.id).ShareProgressWithTherapist {
		t.Fatal("sharing was not turned off")
	}

	// The client's own read is not an access by someone else.
	if n := e.count("audit_logs", "1 = 1"); n != 0 {
		t.Fatalf("the owner's reads wrote %d audit rows", n)
	}
}

func testSharedProgress(t *testing.T, e *env) {
	th, thRow := e.seedTherapist(therapistSpec{})
	otherTh, _ := e.seedTherapist(therapistSpec{})
	c := e.intakeClient(nil)
	id := e.clientProfileID(c)
	if err := e.db.Model(&model.ClientProfile{}).Where("id = ?", id).Update("selected_therapist_id", thRow.ID).Error; err != nil {
		t.Fatal(err)
	}
	note, goal := "Panic before the Monday call", "Call my sister on Sundays"
	e.track(note, goal)
	e.expectOK(e.mood(c.token, map[string]any{"score": 2, "note": note}), "mood")
	e.expectOK(e.do(http.MethodPost, "/api/v1/progress/goals", c.token, map[string]any{"title": goal}), "goal")
	path := "/api/v1/therapist/clients/" + id.String() + "/progress"

	// Selected, but not sharing: not found, and nothing is audited.
	e.expectError(e.do(http.MethodGet, path, th.token, nil), http.StatusNotFound, "not_found", "sharing off")
	if n := e.count("audit_logs", "1 = 1"); n != 0 {
		t.Fatalf("a refused read wrote %d audit rows", n)
	}

	e.expectOK(e.do(http.MethodPut, "/api/v1/progress/sharing", c.token, map[string]any{"share": true}), "share on")
	res := e.do(http.MethodGet, path, th.token, nil)
	e.expectOK(res, "shared read")
	moods, goals := items(t, res.body["moods"]), items(t, res.body["goals"])
	if res.body["clientName"] != c.name || len(moods) != 1 || moods[0]["note"] != note || len(goals) != 1 || goals[0]["title"] != goal {
		t.Fatalf("shared body: %s", res.raw)
	}
	if n := e.auditCount("progress.view", id); n != 1 {
		t.Fatalf("a shared read wrote %d audit rows, want exactly one", n)
	}
	var row model.AuditLog
	if err := e.db.Where("subject_client_id = ? AND action = ?", id, "progress.view").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.ActorUserID != th.id || row.Detail != nil || row.CreatedAt.IsZero() {
		t.Fatalf("audit row: %+v", row)
	}
	e.expectOK(e.do(http.MethodGet, path, th.token, nil), "second read")
	if n := e.auditCount("progress.view", id); n != 2 {
		t.Fatalf("two reads wrote %d audit rows", n)
	}
	if n := e.count("audit_logs", "action <> ?", "progress.view"); n != 0 {
		t.Fatalf("a progress read wrote %d other audit rows", n)
	}

	// Anyone else gets the same not_found, and writes nothing.
	before := e.count("audit_logs", "1 = 1")
	e.expectError(e.do(http.MethodGet, path, otherTh.token, nil), http.StatusNotFound, "not_found", "a therapist the client did not choose")
	e.expectError(e.do(http.MethodGet, "/api/v1/therapist/clients/"+uuid.NewString()+"/progress", th.token, nil), http.StatusNotFound, "not_found", "unknown client")
	e.expectError(e.do(http.MethodGet, "/api/v1/therapist/clients/nope/progress", th.token, nil), http.StatusNotFound, "not_found", "malformed client id")
	unchosen := e.intakeClient(nil)
	e.expectOK(e.do(http.MethodPut, "/api/v1/progress/sharing", unchosen.token, map[string]any{"share": true}), "unchosen shares")
	e.expectError(e.do(http.MethodGet, "/api/v1/therapist/clients/"+e.clientProfileID(unchosen).String()+"/progress", th.token, nil), http.StatusNotFound, "not_found", "client with no selected therapist")
	e.expectOK(e.do(http.MethodPut, "/api/v1/progress/sharing", c.token, map[string]any{"share": false}), "share off")
	e.expectError(e.do(http.MethodGet, path, th.token, nil), http.StatusNotFound, "not_found", "sharing turned off again")
	if e.count("audit_logs", "1 = 1") != before {
		t.Fatal("a refused read wrote an audit row")
	}

	for name, token := range map[string]string{"anonymous": "", "client": c.token, "admin": e.admin().token, "therapist without 2FA": e.therapistNo2FA().token} {
		e.expectError(e.do(http.MethodGet, path, token, nil), http.StatusUnauthorized, "unauthorized", name)
		e.expectError(e.do(http.MethodGet, "/api/v1/therapist/clients", token, nil), http.StatusUnauthorized, "unauthorized", "list as "+name)
	}
	if e.count("audit_logs", "1 = 1") != before {
		t.Fatal("a refused caller wrote an audit row")
	}

	// A therapist's client list is the clients who chose them, with the sharing flag.
	res = e.do(http.MethodGet, "/api/v1/therapist/clients", th.token, nil)
	e.expectOK(res, "clients")
	list := items(t, res.body["clients"])
	if len(list) != 1 || list[0]["clientId"] != id.String() || list[0]["name"] != c.name || list[0]["sharing"] != false {
		t.Fatalf("clients: %s", res.raw)
	}
	res = e.do(http.MethodGet, "/api/v1/therapist/clients", otherTh.token, nil)
	e.expectOK(res, "other therapist's clients")
	if len(items(t, res.body["clients"])) != 0 {
		t.Fatalf("another therapist saw clients: %s", res.raw)
	}
}

// ---- reports

func (e *env) report(token string, over map[string]any) response {
	e.t.Helper()
	return e.do(http.MethodPost, "/api/v1/reports", token, merge(map[string]any{
		"category": "technical", "subject": "Video would not load", "body": "The room stayed black for ten minutes.",
	}, over))
}

func (e *env) storedReports(clientID uuid.UUID) []model.ClientReport {
	e.t.Helper()
	var rows []model.ClientReport
	if err := e.db.Where("client_id = ?", clientID).Order("created_at, id").Find(&rows).Error; err != nil {
		e.t.Fatal(err)
	}
	return rows
}

func testReports(t *testing.T, e *env) {
	p := e.newPair()
	c := p.client
	id := p.clientRow.ID
	bare := e.client()

	for _, route := range []struct{ method, path string }{{http.MethodGet, "/api/v1/reports"}, {http.MethodPost, "/api/v1/reports"}} {
		for name, token := range map[string]string{"anonymous": "", "therapist": p.th.token, "admin": e.admin().token} {
			e.expectError(e.do(route.method, route.path, token, map[string]any{}), http.StatusUnauthorized, "unauthorized", route.method+" as "+name)
		}
	}
	e.expectError(e.do(http.MethodGet, "/api/v1/reports", bare.token, nil), http.StatusNotFound, "no_profile", "list with no profile")
	e.expectError(e.report(bare.token, nil), http.StatusNotFound, "no_profile", "submit with no profile")
	e.expectError(e.report(bare.token, map[string]any{"category": "nope"}), http.StatusBadRequest, "invalid", "a bad body is judged before the profile")

	for name, over := range map[string]map[string]any{
		"unknown category":  {"category": "other-ish"},
		"missing category":  {"category": missing{}},
		"short subject":     {"subject": "ab"},
		"blank subject":     {"subject": "   "},
		"long subject":      {"subject": strings.Repeat("s", 121)},
		"short body":        {"body": "too short"},
		"long body":         {"body": strings.Repeat("b", 4001)},
		"missing body":      {"body": missing{}},
		"malformed booking": {"bookingId": "not-a-uuid"},
	} {
		e.expectError(e.report(c.token, over), http.StatusBadRequest, "invalid", name)
	}
	if n := len(e.storedReports(id)); n != 0 {
		t.Fatalf("invalid reports stored %d rows", n)
	}

	// Subject and body are ciphertext at rest and decrypt for the author.
	subject, body := "Therapist ran thirty minutes late", "She joined late and did not apologise about the delay."
	e.track(subject, body)
	own := e.careBooking(id, p.thRow.ID, time.Now().Add(-48*time.Hour), "completed", nil)
	res := e.report(c.token, map[string]any{"category": "session", "subject": " " + subject + " ", "body": body, "bookingId": own.ID.String()})
	e.expectOK(res, "report")
	if res.body["crisisFlagged"] != false {
		t.Fatalf("body: %s", res.raw)
	}
	rows := e.storedReports(id)
	if len(rows) != 1 || rows[0].Category != "session" || rows[0].Status != "open" || rows[0].CrisisFlagged ||
		rows[0].BookingID == nil || *rows[0].BookingID != own.ID {
		t.Fatalf("stored report: %+v", rows)
	}
	for _, s := range []string{rows[0].SubjectEncrypted, rows[0].BodyEncrypted} {
		if !strings.HasPrefix(s, "v1:") || strings.Contains(s, "late") || strings.Contains(s, "Therapist") {
			t.Fatalf("report at rest: %q", s)
		}
	}
	res = e.do(http.MethodGet, "/api/v1/reports", c.token, nil)
	e.expectOK(res, "own reports")
	list := items(t, res.body["reports"])
	if len(list) != 1 || list[0]["subject"] != subject || list[0]["body"] != body || list[0]["category"] != "session" ||
		list[0]["status"] != "open" || list[0]["crisisFlagged"] != false {
		t.Fatalf("reports: %s", res.raw)
	}
	if _, has := list[0]["bookingId"]; has {
		t.Fatal("the report read does not include bookingId")
	}

	// Another client reads none of it.
	other := e.intakeClient(nil)
	res = e.do(http.MethodGet, "/api/v1/reports", other.token, nil)
	e.expectOK(res, "other client's reports")
	if len(items(t, res.body["reports"])) != 0 || strings.Contains(res.raw, "apologise") {
		t.Fatalf("reports leaked: %s", res.raw)
	}

	// A booking that is not the reporter's is dropped, and the report is still filed.
	foreign := e.careBooking(e.clientProfileID(other), p.thRow.ID, time.Now().Add(-48*time.Hour), "completed", nil)
	e.expectOK(e.report(c.token, map[string]any{"bookingId": foreign.ID.String()}), "foreign booking")
	e.expectOK(e.report(c.token, map[string]any{"bookingId": uuid.NewString()}), "unknown booking")
	rows = e.storedReports(id)
	if len(rows) != 3 || rows[1].BookingID != nil || rows[2].BookingID != nil {
		t.Fatalf("foreign booking ids should be stored as null: %+v", rows)
	}

	// The care team is told by reference only.
	e.flush()
	_, reports := e.notifier.Sent()
	if len(reports) != 3 {
		t.Fatalf("%d report notices", len(reports))
	}
	ids := map[string]bool{}
	for _, r := range rows {
		ids[r.ID.String()] = true
	}
	for _, n := range reports {
		raw, _ := json.Marshal(n)
		if !ids[n.ReportID] || n.Category == "" {
			t.Fatalf("notice: %+v", n)
		}
		for _, leak := range []string{subject, body, "Therapist", "apologise", "Video would not load", "black for ten", c.name, c.email} {
			if strings.Contains(string(raw), leak) {
				t.Fatalf("the notice carries report content %q: %s", leak, raw)
			}
		}
	}

	// Crisis language sets the flag and never rejects the report.
	crisisText := "Some days I think about suicide and I cannot tell anyone"
	e.track(crisisText)
	res = e.report(c.token, map[string]any{"subject": "I need help right now", "body": crisisText})
	e.expectOK(res, "crisis report")
	if res.body["crisisFlagged"] != true {
		t.Fatalf("crisis report not flagged: %s", res.raw)
	}
	rows = e.storedReports(id)
	if len(rows) != 4 || !rows[3].CrisisFlagged {
		t.Fatalf("the flagged report was not stored with its flag: %+v", rows)
	}
	e.flush()
	if _, reports := e.notifier.Sent(); len(reports) != 4 || !reports[3].CrisisFlagged {
		t.Fatalf("crisis notice: %+v", reports)
	}
}

func testReportCap(t *testing.T, e *env) {
	c := e.intakeClient(nil)
	other := e.intakeClient(nil)
	id := e.clientProfileID(c)

	// Five reports in 24 hours are filed; the sixth is too_many and stores nothing.
	for i := 0; i < 5; i++ {
		e.expectOK(e.report(c.token, nil), "report within the cap")
	}
	e.expectError(e.report(c.token, nil), http.StatusConflict, "too_many", "sixth report")
	e.expectError(e.report(c.token, map[string]any{"category": "billing"}), http.StatusConflict, "too_many", "seventh report")
	if n := len(e.storedReports(id)); n != 5 {
		t.Fatalf("%d reports stored", n)
	}
	e.flush()
	if _, reports := e.notifier.Sent(); len(reports) != 5 {
		t.Fatalf("%d notices, want one per stored report", len(reports))
	}
	// The cap is per client.
	e.expectOK(e.report(other.token, nil), "another client")

	// Reports older than a day stop counting.
	e.setNow(time.Now().Add(24*time.Hour + time.Minute))
	e.expectOK(e.report(c.token, nil), "a day later")
	e.clock.offset = 0

	// Parallel submissions cannot slip past the cap.
	racer := e.intakeClient(nil)
	var wg sync.WaitGroup
	codes := make([]int, 12)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.report(racer.token, nil).code
		}()
	}
	wg.Wait()
	filed, capped := 0, 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			filed++
		case http.StatusConflict:
			capped++
		}
	}
	if filed != 5 || capped != 7 || len(e.storedReports(e.clientProfileID(racer))) != 5 {
		t.Fatalf("12 parallel reports: %d filed, %d capped, %d stored", filed, capped, len(e.storedReports(e.clientProfileID(racer))))
	}
}
