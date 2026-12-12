package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/acl"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/bookings"
	"github.com/ronas/api/internal/calendar"
	"github.com/ronas/api/internal/care"
	"github.com/ronas/api/internal/email"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/notify"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
	"github.com/ronas/api/internal/reminders"
)

const (
	p9Base   = "https://app.example.test"
	p9Cron   = "cron-secret-phase9-0123456789"
	p9Router = "p9"
	p9Off    = "p9off"
	p9Cron1  = "p9cron"
	p9Mail   = "p9mail"
	p9NoKey  = "p9nokey"
)

// ---- recorders

// fakePusher records the calendar pushes the booking and payment services make.
type fakePusher struct {
	mu                        sync.Mutex
	synced, removed, resynced []uuid.UUID
}

func (f *fakePusher) Sync(_ context.Context, id uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.synced = append(f.synced, id)
}

func (f *fakePusher) Remove(_ context.Context, id uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, id)
}

func (f *fakePusher) Resync(_ context.Context, id uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resynced = append(f.resynced, id)
}

func (f *fakePusher) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.synced, f.removed, f.resynced = nil, nil, nil
}

func (f *fakePusher) has(list func(*fakePusher) []uuid.UUID, id uuid.UUID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, got := range list(f) {
		if got == id {
			return true
		}
	}
	return false
}

type smsRecord struct{ To, Body string }

// mailRecorder is both transports: it keeps every email and text the Sender
// would have handed to Resend and Twilio.
type mailRecorder struct {
	mu      sync.Mutex
	mails   []notify.Mail
	texts   []smsRecord
	mailErr error
	smsErr  error
}

func (r *mailRecorder) SendEmail(_ context.Context, m notify.Mail) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.mailErr != nil {
		return r.mailErr
	}
	r.mails = append(r.mails, m)
	return nil
}

func (r *mailRecorder) SendSMS(_ context.Context, to, body string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.smsErr != nil {
		return r.smsErr
	}
	r.texts = append(r.texts, smsRecord{To: to, Body: body})
	return nil
}

func (r *mailRecorder) snapshot() ([]notify.Mail, []smsRecord) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]notify.Mail(nil), r.mails...), append([]smsRecord(nil), r.texts...)
}

func (r *mailRecorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mails, r.texts, r.mailErr, r.smsErr = nil, nil, nil, nil
}

// everything is every recorded byte, for a leak check.
func (r *mailRecorder) everything() string {
	mails, texts := r.snapshot()
	var b strings.Builder
	for _, m := range mails {
		b.WriteString(m.To + "\n" + m.Subject + "\n" + m.Text + "\n" + m.HTML + "\n")
	}
	for _, s := range texts {
		b.WriteString(s.To + "\n" + s.Body + "\n")
	}
	return b.String()
}

// ---- fake calendar vendor

type vendorCall struct {
	Method, Path, Auth, Body string
	Form                     url.Values
}

// fakeVendor serves both vendors' token and event endpoints under /google and
// /outlook. Codes: "good" returns an access and a refresh token, "norefresh"
// returns only an access token, anything else is refused.
type fakeVendor struct {
	mu         sync.Mutex
	srv        *httptest.Server
	calls      []vendorCall
	seq        int
	failEvents bool
}

func newFakeVendor(t *testing.T) *fakeVendor {
	v := &fakeVendor{}
	v.srv = httptest.NewServer(http.HandlerFunc(v.serve))
	t.Cleanup(v.srv.Close)
	return v
}

func (v *fakeVendor) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	call := vendorCall{Method: r.Method, Path: r.URL.Path, Auth: r.Header.Get("Authorization"), Body: string(body)}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		call.Form, _ = url.ParseQuery(string(body))
	}
	v.mu.Lock()
	v.calls = append(v.calls, call)
	fail := v.failEvents
	v.seq++
	seq := v.seq
	v.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	write := func(m map[string]any) { _ = json.NewEncoder(w).Encode(m) }
	if len(parts) < 2 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	prov := parts[0]
	switch {
	case len(parts) == 2 && parts[1] == "token":
		if call.Form.Get("client_id") != prov+"-client-id" || call.Form.Get("client_secret") != prov+"-client-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch call.Form.Get("grant_type") {
		case "authorization_code":
			switch call.Form.Get("code") {
			case "good":
				write(map[string]any{"access_token": "access-" + prov + "-1", "refresh_token": "refresh-" + prov + "-1", "expires_in": 3600})
			case "norefresh":
				write(map[string]any{"access_token": "access-" + prov + "-2", "expires_in": 3600})
			default:
				w.WriteHeader(http.StatusBadRequest)
			}
		case "refresh_token":
			if call.Form.Get("refresh_token") != "refresh-"+prov+"-1" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			write(map[string]any{"access_token": "access-" + prov + "-refreshed", "expires_in": 3600})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	case len(parts) == 2 && parts[1] == "events" && r.Method == http.MethodPost:
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
		write(map[string]any{"id": fmt.Sprintf("%s-evt-%d", prov, seq)})
	case len(parts) == 3 && parts[1] == "events" && r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (v *fakeVendor) reset() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.calls, v.failEvents = nil, false
}

func (v *fakeVendor) setFailEvents(on bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.failEvents = on
}

func (v *fakeVendor) match(f func(vendorCall) bool) []vendorCall {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []vendorCall
	for _, c := range v.calls {
		if f(c) {
			out = append(out, c)
		}
	}
	return out
}

func (v *fakeVendor) created(prov string) []vendorCall {
	return v.match(func(c vendorCall) bool { return c.Method == http.MethodPost && c.Path == "/"+prov+"/events" })
}

func (v *fakeVendor) deleted(prov string) []vendorCall {
	return v.match(func(c vendorCall) bool {
		return c.Method == http.MethodDelete && strings.HasPrefix(c.Path, "/"+prov+"/events/")
	})
}

func (v *fakeVendor) tokenCalls(grant string) []vendorCall {
	return v.match(func(c vendorCall) bool {
		return strings.HasSuffix(c.Path, "/token") && c.Form.Get("grant_type") == grant
	})
}

func (v *fakeVendor) total() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.calls)
}

// ---- wiring

type p9 struct {
	e      *env
	vendor *fakeVendor
	cal    *calendar.Service
	rec    *mailRecorder
	sender notify.Sender

	sweepCalls atomic.Int32
	mu         sync.Mutex
	sweepOut   int
	sweepErr   error
}

func (e *env) parser() authz.AccessParser {
	return func(raw string) (authz.Principal, error) {
		a, err := e.issuer.ParseAccess(raw)
		if err != nil {
			return authz.Principal{}, err
		}
		return authz.Principal{UserID: a.UserID, Role: a.Role, TwoFactor: a.TwoFactor}, nil
	}
}

func (e *env) mount(name string, mount func(r *gin.Engine)) {
	log := slog.New(slog.NewJSONHandler(e.logs, nil))
	e.routers[name] = httpserver.New(log, nil, httpserver.Options{Mount: mount})
}

func newP9(e *env) *p9 {
	t := e.t
	log := slog.New(slog.NewJSONHandler(e.logs, nil))
	x := &p9{e: e, vendor: newFakeVendor(t), rec: &mailRecorder{}}
	x.sender = notify.Sender{Email: x.rec, SMS: x.rec, Env: email.Env{BaseURL: p9Base}, SupportEmail: "support@example.test"}

	providers := calendar.DefaultProviders("google-client-id", "google-client-secret", "outlook-client-id", "outlook-client-secret")
	for id, p := range providers {
		p.AuthURL = x.vendor.srv.URL + "/" + id + "/auth"
		p.TokenURL = x.vendor.srv.URL + "/" + id + "/token"
		p.EventsURL = x.vendor.srv.URL + "/" + id + "/events"
		providers[id] = p
	}
	cal, err := calendar.NewService(calendar.Options{DB: e.db, Cipher: e.cipher, Providers: providers, BaseURL: p9Base, Log: log})
	if err != nil {
		t.Fatal(err)
	}
	x.cal = cal
	off, err := calendar.NewService(calendar.Options{
		DB: e.db, Cipher: e.cipher, Providers: calendar.DefaultProviders("", "", "", ""), BaseURL: p9Base, Log: log,
	})
	if err != nil {
		t.Fatal(err)
	}

	registry := billing.NewRegistry(billing.DBSettings{DB: e.db}, true)
	registry.Register(billing.Manual{})
	scheduling, err := bookings.NewService(e.db, bookings.Options{
		Registry: registry, Ledger: e.ledger, Rooms: e.rooms, BaseURL: p9Base, Log: log, Now: e.clock.Now, Calendar: cal,
	})
	if err != nil {
		t.Fatal(err)
	}
	careSvc, err := care.NewService(e.db, care.Options{
		Cipher: e.cipher, Rooms: e.rooms, Notifier: x.sender, BaseURL: p9Base, Classifier: e.classifier, Log: log, Now: e.clock.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	e.careSvcs = append(e.careSvcs, careSvc)

	parse := e.parser()
	e.mount(p9Router, func(r *gin.Engine) {
		calendar.NewHandler(cal, parse, true).Mount(r)
		bookings.NewHandler(scheduling, parse).Mount(r)
		care.NewHandler(careSvc, parse, acl.NewService(e.db), e.consents.RequireHealthData()).Mount(r)
		email.Gallery{Env: email.Env{BaseURL: p9Base}, Production: false}.Mount(r)
	})
	e.mount(p9Off, func(r *gin.Engine) {
		calendar.NewHandler(off, parse, true).Mount(r)
		email.Gallery{Env: email.Env{BaseURL: p9Base}, Production: true}.Mount(r)
	})

	sweep := func(context.Context, time.Time) (int, error) {
		x.sweepCalls.Add(1)
		x.mu.Lock()
		defer x.mu.Unlock()
		return x.sweepOut, x.sweepErr
	}
	reminderRouter := func(name string, n notify.Notifier, secret string) {
		svc, err := reminders.New(reminders.Options{DB: e.db, Notifier: n, BaseURL: p9Base, Sweep: sweep, Log: log, Now: e.clock.Now})
		if err != nil {
			t.Fatal(err)
		}
		e.mount(name, func(r *gin.Engine) { reminders.NewHandler(svc, secret).Mount(r) })
	}
	reminderRouter(p9Cron1, e.notifier, p9Cron)
	reminderRouter(p9Mail, x.sender, p9Cron)
	reminderRouter(p9NoKey, e.notifier, "")
	return x
}

func (x *p9) reset() {
	x.rec.reset()
	x.vendor.reset()
	x.e.pusher.reset()
	x.sweepCalls.Store(0)
	x.mu.Lock()
	x.sweepOut, x.sweepErr = 0, nil
	x.mu.Unlock()
}

func (x *p9) setSweep(out int, err error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.sweepOut, x.sweepErr = out, err
}

func (e *env) raw(router, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.routers[router].ServeHTTP(rec, req)
	return rec
}

func bearer(secret string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + secret}
}

func cookies(kv ...string) map[string]string {
	return map[string]string{"Cookie": strings.Join(kv, "; ")}
}

func accessCookie(token string) string { return authz.AccessCookie + "=" + token }

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("status %d: body is not JSON: %q", rec.Code, rec.Body.String())
	}
	return out
}

func (x *p9) cron(router string) (int, map[string]any) {
	x.e.t.Helper()
	rec := x.e.raw(router, http.MethodGet, "/api/cron/reminders", bearer(p9Cron))
	return rec.Code, decode(x.e.t, rec)
}

func (x *p9) mustCron(router string, processed int) {
	x.e.t.Helper()
	code, body := x.cron(router)
	if code != http.StatusOK || body["processed"] != float64(processed) {
		x.e.t.Fatalf("cron: want %d processed, got %d %v", processed, code, body)
	}
}

func (e *env) setClientProfile(profileID uuid.UUID, updates map[string]any) {
	e.t.Helper()
	if err := e.db.Model(&model.ClientProfile{}).Where("id = ?", profileID).Updates(updates).Error; err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) setPhone(userID uuid.UUID, phone string) {
	e.t.Helper()
	if err := e.db.Model(&model.User{}).Where("id = ?", userID).Update("phone", phone).Error; err != nil {
		e.t.Fatal(err)
	}
}

func (x *p9) connections(userID uuid.UUID, provider string) []model.CalendarConnection {
	x.e.t.Helper()
	var rows []model.CalendarConnection
	if err := x.e.db.Where("user_id = ? AND provider = ?", userID, provider).Find(&rows).Error; err != nil {
		x.e.t.Fatal(err)
	}
	return rows
}

func (x *p9) connect(userID uuid.UUID, provider string) {
	x.e.t.Helper()
	if err := x.cal.Connect(context.Background(), userID, provider, "good"); err != nil {
		x.e.t.Fatalf("connect %s: %v", provider, err)
	}
}

func (x *p9) syncedCount(bookingID uuid.UUID) int64 {
	return x.e.count("synced_calendar_events", "booking_id = ?", bookingID)
}

// TestPhase9 shares one Postgres across the outbound and calendar subtests.
func TestPhase9(t *testing.T) {
	e := newPayEnv(t)
	x := newP9(e)
	cases := []struct {
		name string
		run  func(*testing.T, *env, *p9)
	}{
		{"cron needs the secret", testCronAuth},
		{"cron sends each reminder once", testCronOnce},
		{"cron windows", testCronWindows},
		{"cron concurrent calls", testCronConcurrent},
		{"cron sweep and failures", testCronSweep},
		{"cron completes elapsed sessions", testCronCompletes},
		{"cron mail content", testCronMail},
		{"notices never carry a body", testNoticesCarryNoBody},
		{"feed token", testFeedToken},
		{"ics feed", testICSFeed},
		{"oauth not configured", testOAuthNotConfigured},
		{"oauth start", testOAuthStart},
		{"oauth callback", testOAuthCallback},
		{"disconnect and connections", testCalendarDisconnect},
		{"push to vendors", testCalendarPush},
		{"push token refresh and failures", testCalendarPushFailures},
		{"push from bookings and payments", testCalendarWiring},
		{"vendor push end to end", testCalendarEndToEnd},
		{"dev email gallery", testGallery},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e.t = t
			e.fresh8()
			x.reset()
			tc.run(t, e, x)
		})
	}
	e.t = t
}

// ---- cron

// dueBooking is a confirmed booking for a new pair, hours from now.
func (e *env) dueBooking(p pair, in time.Duration, status string) model.Booking {
	return e.careBooking(p.clientRow.ID, p.thRow.ID, time.Now().Add(in), status, nil)
}

// A confirmed session becomes completed two hours after its scheduled end
// (audit F-16); one still inside that grace, a future one, and a cancelled one
// stay as they are, and a second run changes nothing.
func testCronCompletes(t *testing.T, e *env, x *p9) {
	p := e.newPair()
	// careBooking sessions last 50 minutes.
	elapsed := e.dueBooking(p, -(reminders.CompleteAfter + 51*time.Minute), "confirmed")
	grace := e.dueBooking(p, -(reminders.CompleteAfter + 49*time.Minute), "confirmed")
	future := e.dueBooking(p, 72*time.Hour, "confirmed")
	cancelled := e.dueBooking(p, -(reminders.CompleteAfter + 3*time.Hour), "cancelled_by_client")

	code, body := x.cron(p9Cron1)
	if code != http.StatusOK || body["completed"] != float64(1) {
		t.Fatalf("cron %d %v", code, body)
	}
	for id, want := range map[uuid.UUID]string{elapsed.ID: "completed", grace.ID: "confirmed", future.ID: "confirmed", cancelled.ID: "cancelled_by_client"} {
		if got := e.bookingRow(id.String()).Status; got != want {
			t.Fatalf("booking %s: %s, want %s", id, got, want)
		}
	}
	if code, body = x.cron(p9Cron1); code != http.StatusOK || body["completed"] != float64(0) {
		t.Fatalf("second run %d %v", code, body)
	}
}

func testCronAuth(t *testing.T, e *env, x *p9) {
	p := e.newPair()
	b := e.dueBooking(p, 20*time.Hour, "confirmed")

	bad := map[string]map[string]string{
		"no header":        nil,
		"wrong secret":     bearer("wrong"),
		"secret plus one":  bearer(p9Cron + "x"),
		"secret prefix":    bearer(p9Cron[:10]),
		"no scheme":        {"Authorization": p9Cron},
		"lowercase scheme": {"Authorization": "bearer " + p9Cron},
		"basic scheme":     {"Authorization": "Basic " + p9Cron},
		"user token":       bearer(p.client.token),
		"admin token":      bearer(e.admin().token),
		"empty bearer":     {"Authorization": "Bearer "},
	}
	for name, headers := range bad {
		rec := e.raw(p9Cron1, http.MethodGet, "/api/cron/reminders", headers)
		body := decode(t, rec)
		if rec.Code != http.StatusUnauthorized || len(body) != 1 || body["error"] != "unauthorized" {
			t.Fatalf("%s: status %d body %s", name, rec.Code, rec.Body.String())
		}
	}
	// The secret in the query string is not a credential.
	rec := e.raw(p9Cron1, http.MethodGet, "/api/cron/reminders?secret="+p9Cron, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("a query secret got %d", rec.Code)
	}
	// With no secret configured, every call is refused, even an empty bearer.
	for name, headers := range map[string]map[string]string{"none": nil, "empty bearer": {"Authorization": "Bearer "}, "bearer": bearer("anything")} {
		rec := e.raw(p9NoKey, http.MethodGet, "/api/cron/reminders", headers)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unconfigured secret, %s: status %d", name, rec.Code)
		}
	}
	// A refused call does nothing.
	if n := len(e.notifier.SentReminders()); n != 0 || x.sweepCalls.Load() != 0 {
		t.Fatalf("a refused call sent %d reminders and ran %d sweeps", n, x.sweepCalls.Load())
	}
	if row := e.bookingRow(b.ID.String()); row.Reminder24hSentAt != nil || row.Reminder1hSentAt != nil {
		t.Fatal("a refused call touched the booking")
	}

	rec = e.raw(p9Cron1, http.MethodGet, "/api/cron/reminders", bearer(p9Cron))
	body := decode(t, rec)
	if rec.Code != http.StatusOK || body["processed"] != float64(1) || body["autoSubscriptions"] != float64(0) {
		t.Fatalf("authorized call: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") == "" {
		t.Fatal("the cron response must not be cacheable")
	}
}

func testCronOnce(t *testing.T, e *env, x *p9) {
	p := e.newPair()
	e.setClientProfile(p.clientRow.ID, map[string]any{"timezone": "America/Los_Angeles", "preferred_locale": "en"})
	e.setPhone(p.client.id, "+447700900111")
	e.setPhone(p.th.id, "+447700900222")

	due := e.dueBooking(p, 20*time.Hour, "confirmed")
	decoys := map[string]model.Booking{
		"pending":     e.dueBooking(p, 10*time.Hour, "pending"),
		"cancelled":   e.dueBooking(p, 10*time.Hour, "cancelled_by_client"),
		"too far":     e.dueBooking(p, 30*time.Hour, "confirmed"),
		"in the past": e.dueBooking(p, -time.Hour, "confirmed"),
		"completed":   e.dueBooking(p, 5*time.Hour, "completed"),
	}
	x.setSweep(2, nil)

	x.mustCron(p9Cron1, 1)
	got := e.notifier.SentReminders()
	if len(got) != 2 {
		t.Fatalf("one booking, two participants: %d reminders", len(got))
	}
	byEmail := map[string]notify.SessionReminder{}
	for _, r := range got {
		byEmail[r.Email] = r
		if r.Horizon != "24h" || !r.StartsAt.Equal(due.StartsAt.Truncate(time.Microsecond)) ||
			r.SessionURL != p9Base+"/"+r.Locale+"/sessions/"+due.ID.String() {
			t.Fatalf("reminder: %+v", r)
		}
	}
	c, th := byEmail[p.client.email], byEmail[p.th.email]
	if c.Locale != "en" || c.Timezone != "America/Los_Angeles" || c.Phone != "+447700900111" {
		t.Fatalf("client reminder: %+v", c)
	}
	if th.Locale != "en" || th.Timezone != "UTC" || th.Phone != "+447700900222" {
		t.Fatalf("therapist reminder: %+v", th)
	}
	row := e.bookingRow(due.ID.String())
	if row.Reminder24hSentAt == nil || row.Reminder1hSentAt != nil {
		t.Fatalf("columns after the first run: %v %v", row.Reminder24hSentAt, row.Reminder1hSentAt)
	}
	for name, d := range decoys {
		if r := e.bookingRow(d.ID.String()); r.Reminder24hSentAt != nil || r.Reminder1hSentAt != nil {
			t.Fatalf("%s booking was claimed", name)
		}
	}
	if x.sweepCalls.Load() != 1 {
		t.Fatalf("sweeps: %d", x.sweepCalls.Load())
	}

	// A second call in a row sends nothing, and still sweeps.
	code, body := x.cron(p9Cron1)
	if code != http.StatusOK || body["processed"] != float64(0) || body["autoSubscriptions"] != float64(2) {
		t.Fatalf("second call: %d %v", code, body)
	}
	if n := len(e.notifier.SentReminders()); n != 2 {
		t.Fatalf("a repeat call sent %d reminders in total", n)
	}
	if x.sweepCalls.Load() != 2 {
		t.Fatalf("every call sweeps: %d", x.sweepCalls.Load())
	}
}

func testCronWindows(t *testing.T, e *env, x *p9) {
	p := e.newPair()
	b := e.dueBooking(p, 20*time.Hour, "confirmed")
	x.mustCron(p9Cron1, 1)

	// Half an hour out: the 1h reminder fires, the 24h one does not repeat.
	e.setNow(b.StartsAt.Add(-30 * time.Minute))
	x.mustCron(p9Cron1, 1)
	got := e.notifier.SentReminders()
	if len(got) != 4 {
		t.Fatalf("two windows, two participants: %d", len(got))
	}
	for i, want := range []string{"24h", "24h", "1h", "1h"} {
		if got[i].Horizon != want {
			t.Fatalf("reminder %d horizon %s, want %s", i, got[i].Horizon, want)
		}
	}
	row := e.bookingRow(b.ID.String())
	if row.Reminder24hSentAt == nil || row.Reminder1hSentAt == nil {
		t.Fatalf("both columns are set: %v %v", row.Reminder24hSentAt, row.Reminder1hSentAt)
	}
	x.mustCron(p9Cron1, 0)
	if n := len(e.notifier.SentReminders()); n != 4 {
		t.Fatalf("a repeat sent %d in total", n)
	}

	// A booking made inside the hour gets both, once each: the source behaves the same way.
	e.setNow(time.Now())
	late := e.dueBooking(p, 30*time.Minute, "confirmed")
	x.mustCron(p9Cron1, 2)
	x.mustCron(p9Cron1, 0)
	if r := e.bookingRow(late.ID.String()); r.Reminder24hSentAt == nil || r.Reminder1hSentAt == nil {
		t.Fatal("a last-minute booking is claimed in both windows")
	}

	// A cancelled booking is never claimed, and a rescheduled one gets its reminders again.
	cancelled := e.dueBooking(p, 2*time.Hour, "cancelled_by_therapist")
	x.mustCron(p9Cron1, 0)
	if r := e.bookingRow(cancelled.ID.String()); r.Reminder24hSentAt != nil {
		t.Fatal("a cancelled booking was claimed")
	}
	if err := e.db.Model(&model.Booking{}).Where("id = ?", b.ID).Updates(map[string]any{
		"starts_at": time.Now().Add(20 * time.Hour), "reminder_24h_sent_at": nil, "reminder_1h_sent_at": nil,
	}).Error; err != nil {
		t.Fatal(err)
	}
	e.setNow(time.Now())
	x.mustCron(p9Cron1, 1)
}

func testCronConcurrent(t *testing.T, e *env, x *p9) {
	p := e.newPair()
	e.dueBooking(p, 20*time.Hour, "confirmed")
	e.dueBooking(p, 21*time.Hour, "confirmed")

	var wg sync.WaitGroup
	var processed atomic.Int64
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := e.raw(p9Cron1, http.MethodGet, "/api/cron/reminders", bearer(p9Cron))
			body := decode(t, rec)
			if rec.Code != http.StatusOK {
				t.Errorf("concurrent call: %d %s", rec.Code, rec.Body.String())
				return
			}
			processed.Add(int64(body["processed"].(float64)))
		}()
	}
	wg.Wait()
	if processed.Load() != 2 {
		t.Fatalf("12 simultaneous calls claimed %d reminders for 2 bookings", processed.Load())
	}
	if n := len(e.notifier.SentReminders()); n != 4 {
		t.Fatalf("12 simultaneous calls sent %d reminders for 2 bookings", n)
	}
}

func testCronSweep(t *testing.T, e *env, x *p9) {
	p := e.newPair()
	b := e.dueBooking(p, 20*time.Hour, "confirmed")

	// A sweep failure is a 500, after the reminders have gone out.
	x.setSweep(0, errBoom)
	rec := e.raw(p9Cron1, http.MethodGet, "/api/cron/reminders", bearer(p9Cron))
	if rec.Code != http.StatusInternalServerError || decode(t, rec)["ok"] != false {
		t.Fatalf("sweep error: %d %s", rec.Code, rec.Body.String())
	}
	if n := len(e.notifier.SentReminders()); n != 2 {
		t.Fatalf("the reminders did not go out before the sweep: %d", n)
	}
	// The retry sweeps again and does not resend.
	x.setSweep(3, nil)
	code, body := x.cron(p9Cron1)
	if code != http.StatusOK || body["processed"] != float64(0) || body["autoSubscriptions"] != float64(3) {
		t.Fatalf("retry: %d %v", code, body)
	}
	if n := len(e.notifier.SentReminders()); n != 2 {
		t.Fatalf("the retry resent: %d", n)
	}

	// A provider error is not a cron error, and the failed send is not retried.
	b2 := e.dueBooking(p, 21*time.Hour, "confirmed")
	e.notifier.Err = errBoom
	x.mustCron(p9Cron1, 1)
	e.notifier.Err = nil
	x.mustCron(p9Cron1, 0)
	if r := e.bookingRow(b2.ID.String()); r.Reminder24hSentAt == nil {
		t.Fatal("a failed send leaves the booking claimed: at most once")
	}
	_ = b
}

func testCronMail(t *testing.T, e *env, x *p9) {
	p := e.newPair()
	e.setClientProfile(p.clientRow.ID, map[string]any{"timezone": "Asia/Tehran", "preferred_locale": "fa"})
	e.setPhone(p.client.id, "+989121234567")
	b := e.dueBooking(p, 20*time.Hour, "confirmed")

	x.mustCron(p9Mail, 1)
	mails, texts := x.rec.snapshot()
	if len(mails) != 2 || len(texts) != 1 {
		t.Fatalf("recorded %d emails and %d texts", len(mails), len(texts))
	}
	byTo := map[string]notify.Mail{}
	for _, m := range mails {
		byTo[m.To] = m
	}
	client, therapist := byTo[p.client.email], byTo[p.th.email]
	clientLink := p9Base + "/fa/sessions/" + b.ID.String()
	therapistLink := p9Base + "/en/sessions/" + b.ID.String()
	if !strings.Contains(client.Text, clientLink) || !strings.Contains(client.HTML, clientLink) || !strings.Contains(client.HTML, `dir="rtl"`) {
		t.Fatalf("the client's mail is not the Persian reminder with a link: %q", client.Subject)
	}
	if !strings.Contains(therapist.Text, therapistLink) || !strings.Contains(therapist.HTML, `dir="ltr"`) {
		t.Fatalf("the therapist's mail is not the English reminder with a link: %q", therapist.Subject)
	}
	if client.Subject == "" || client.Subject == therapist.Subject {
		t.Fatal("subjects are localized per recipient")
	}
	if texts[0].To != "+989121234567" || texts[0].Body != client.Subject+": "+clientLink {
		t.Fatalf("sms: %+v", texts[0])
	}

	// Time and link only: no name, address, therapist, or session detail.
	for who, m := range map[string]notify.Mail{"client": client, "therapist": therapist} {
		all := m.Subject + m.Text + m.HTML
		for _, leak := range []string{p.client.name, p.th.name, p.client.email, p.th.email, "Headline", "Bio ", "video", "$39", "3900"} {
			if strings.Contains(all, leak) {
				t.Fatalf("the %s's reminder carries %q", who, leak)
			}
		}
	}

	// A failing transport does not fail the job and is not retried.
	x.rec.reset()
	x.rec.mailErr = errBoom
	x.rec.smsErr = errBoom
	b2 := e.dueBooking(p, 21*time.Hour, "confirmed")
	x.mustCron(p9Mail, 1)
	x.rec.reset()
	x.mustCron(p9Mail, 0)
	if mails, _ := x.rec.snapshot(); len(mails) != 0 {
		t.Fatal("a failed send was retried")
	}
	if r := e.bookingRow(b2.ID.String()); r.Reminder24hSentAt == nil {
		t.Fatal("the failed send was not claimed")
	}
}

// ---- notices carry no body

func testNoticesCarryNoBody(t *testing.T, e *env, x *p9) {
	admin := e.admin()
	c := e.intakeClient(nil)
	e.setClientProfile(e.clientProfileID(c), map[string]any{"preferred_locale": "en"})
	phone := "+447700900123"
	e.setPhone(c.id, phone)

	clientText := "I keep thinking about my divorce and the custody hearing"
	e.track(clientText)
	e.expectOK(e.sendMessage(c.token, clientText), "client message")
	var thread model.MessageThread
	if err := e.db.Where("client_id = ?", e.clientProfileID(c)).Take(&thread).Error; err != nil {
		t.Fatal(err)
	}

	// The care team's reply goes through the real Sender onto recorded transports.
	secret := "Your intake suggests a trauma pathway, and we flagged your medication question"
	e.track(secret)
	res := e.call(p9Router, http.MethodPost, "/api/v1/admin/threads/"+thread.ID.String()+"/replies", admin.token, map[string]any{"body": secret})
	e.expectOK(res, "reply")
	e.flush()

	mails, texts := x.rec.snapshot()
	if len(mails) != 1 || len(texts) != 1 {
		t.Fatalf("a reply is one email and one text: %d, %d", len(mails), len(texts))
	}
	if mails[0].To != c.email || texts[0].To != phone {
		t.Fatalf("recipients: %q %q", mails[0].To, texts[0].To)
	}
	link := p9Base + "/en/messages"
	if !strings.Contains(mails[0].Text, link) || !strings.Contains(texts[0].Body, link) {
		t.Fatalf("the notices must link to the messages page: %q / %q", mails[0].Text, texts[0].Body)
	}
	everything := x.rec.everything()
	for _, leak := range []string{secret, clientText, "intake", "trauma", "medication", "divorce", "custody", "pathway"} {
		if strings.Contains(everything, leak) {
			t.Fatalf("a recorded email or text contains %q", leak)
		}
	}

	// A client report notice is a reference, a category, and a flag.
	x.rec.reset()
	subject, body := "My therapist said something that hurt", "I cannot sleep and I want to kill myself because of what she said"
	e.track(subject, body)
	res = e.call(p9Router, http.MethodPost, "/api/v1/reports", c.token, map[string]any{"category": "session", "subject": subject, "body": body})
	e.expectOK(res, "report")
	e.flush()
	mails, texts = x.rec.snapshot()
	if len(mails) != 1 || len(texts) != 0 {
		t.Fatalf("a report is one email to support and no text: %d, %d", len(mails), len(texts))
	}
	if mails[0].To != "support@example.test" || !strings.HasPrefix(mails[0].Subject, "[RONAS] New client report (session)") {
		t.Fatalf("report notice: %+v", mails[0])
	}
	reports := e.storedReports(e.clientProfileID(c))
	if len(reports) != 1 || !strings.Contains(mails[0].Text, reports[0].ID.String()) {
		t.Fatal("the notice names the report by reference")
	}
	everything = x.rec.everything()
	for _, leak := range []string{subject, body, "therapist said", "sleep", "kill", c.name, c.email} {
		if strings.Contains(everything, leak) {
			t.Fatalf("the report notice contains %q", leak)
		}
	}

	// The notice types have no field that could carry text.
	allowed := map[string][]string{
		"ClientReply":     {"Email", "Phone", "Locale", "MessagesURL"},
		"ReportFiled":     {"ReportID", "Category", "CrisisFlagged"},
		"SessionReminder": {"Email", "Phone", "Locale", "StartsAt", "Timezone", "Horizon", "SessionURL"},
		"SafetyFlag":      {"Reference", "Source", "DueAt", "QueueURL"},
		"AccountLink":     {"Email", "Locale", "URL", "ExpiresMinutes"},
	}
	for name, typ := range map[string]reflect.Type{
		"ClientReply": reflect.TypeOf(notify.ClientReply{}), "ReportFiled": reflect.TypeOf(notify.ReportFiled{}),
		"SessionReminder": reflect.TypeOf(notify.SessionReminder{}),
		"SafetyFlag":      reflect.TypeOf(notify.SafetyFlag{}), "AccountLink": reflect.TypeOf(notify.AccountLink{}),
	} {
		var fields []string
		for i := 0; i < typ.NumField(); i++ {
			fields = append(fields, typ.Field(i).Name)
		}
		if !reflect.DeepEqual(fields, allowed[name]) {
			t.Fatalf("%s fields changed to %v: a new field is a new way to leak", name, fields)
		}
	}
}

// ---- feed token and ICS

func testFeedToken(t *testing.T, e *env, x *p9) {
	a, b := e.client(), e.client()
	for name, token := range map[string]string{"anonymous": "", "garbage": "nope"} {
		e.expectError(e.call(p9Router, http.MethodPost, "/api/v1/calendar/feed-token", token, nil), http.StatusUnauthorized, "unauthorized", name)
		e.expectError(e.call(p9Router, http.MethodGet, "/api/v1/calendar/feed-token", token, nil), http.StatusUnauthorized, "unauthorized", name)
	}
	status := func(who person) bool {
		res := e.call(p9Router, http.MethodGet, "/api/v1/calendar/feed-token", who.token, nil)
		e.expectOK(res, "status")
		return res.body["active"] == true
	}
	feedCode := func(token string) int { return e.raw(p9Router, http.MethodGet, "/api/calendar/"+token, nil).Code }
	if status(a) {
		t.Fatal("a new account has a feed")
	}
	first := e.call(p9Router, http.MethodPost, "/api/v1/calendar/feed-token", a.token, nil)
	e.expectOK(first, "first call")
	token, _ := first.body["token"].(string)
	if len(token) != 64 || strings.Trim(token, "0123456789abcdef") != "" {
		t.Fatalf("token: %q", token)
	}
	e.track(token)
	row := e.userRow(a.id)
	if row.CalendarToken != nil || row.CalendarTokenHash == nil || *row.CalendarTokenHash != calendar.FeedHash(token) {
		t.Fatal("only the token's hash is stored")
	}
	if !status(a) || feedCode(token) != http.StatusOK {
		t.Fatal("the new feed does not work")
	}

	// A second call replaces the address; the old one stops working.
	again := e.call(p9Router, http.MethodPost, "/api/v1/calendar/feed-token", a.token, nil)
	e.expectOK(again, "rotate")
	rotated := again.body["token"].(string)
	e.track(rotated)
	if rotated == token || feedCode(token) != http.StatusNotFound || feedCode(rotated) != http.StatusOK {
		t.Fatal("rotation did not retire the old address")
	}
	other := e.call(p9Router, http.MethodPost, "/api/v1/calendar/feed-token", b.token, nil)
	if other.body["token"] == rotated || other.body["token"] == nil {
		t.Fatal("each user has their own token")
	}

	// Turning it off.
	e.expectOK(e.call(p9Router, http.MethodDelete, "/api/v1/calendar/feed-token", a.token, nil), "revoke")
	if status(a) || feedCode(rotated) != http.StatusNotFound {
		t.Fatal("a revoked feed still works")
	}

	// A token from before migration 00012, hashed in place, still opens its feed.
	legacy := strings.Repeat("ab", 24)
	e.track(legacy)
	if err := e.db.Exec(`UPDATE "user" SET calendar_token = ?, calendar_token_hash = NULL WHERE id = ?`, legacy, b.id).Error; err != nil {
		t.Fatal(err)
	}
	if err := e.db.Exec(`UPDATE "user"
		SET calendar_token_hash = encode(sha256(convert_to(calendar_token, 'UTF8')), 'hex'), calendar_token = NULL
		WHERE calendar_token IS NOT NULL`).Error; err != nil {
		t.Fatal(err)
	}
	if feedCode(legacy) != http.StatusOK {
		t.Fatal("the migrated legacy token does not open its feed")
	}
}

func testICSFeed(t *testing.T, e *env, x *p9) {
	p := e.newPair()
	room := "https://video.fake.test/room-feed-secret"
	confirmed := e.careBooking(p.clientRow.ID, p.thRow.ID, time.Now().Add(2*time.Hour).Truncate(time.Second), "confirmed", &room)
	completed := e.careBooking(p.clientRow.ID, p.thRow.ID, time.Now().Add(-3*24*time.Hour).Truncate(time.Second), "completed", &room)
	skipped := map[string]model.Booking{
		"older than seven days": e.careBooking(p.clientRow.ID, p.thRow.ID, time.Now().Add(-10*24*time.Hour), "completed", &room),
		"pending":               e.careBooking(p.clientRow.ID, p.thRow.ID, time.Now().Add(5*time.Hour), "pending", &room),
		"cancelled":             e.careBooking(p.clientRow.ID, p.thRow.ID, time.Now().Add(6*time.Hour), "cancelled_by_client", &room),
	}
	stranger := e.intakeClient(nil)
	foreign := e.careBooking(e.clientProfileID(stranger), p.thRow.ID, time.Now().Add(7*time.Hour), "confirmed", &room)

	tokenOf := func(who person) string {
		res := e.call(p9Router, http.MethodPost, "/api/v1/calendar/feed-token", who.token, nil)
		e.expectOK(res, "token")
		return res.body["token"].(string)
	}
	clientToken := tokenOf(p.client)
	rec := e.raw(p9Router, http.MethodGet, "/api/calendar/"+clientToken, nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/calendar") {
		t.Fatalf("feed: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("Content-Disposition") != `attachment; filename="ronas.ics"` || !strings.HasPrefix(rec.Header().Get("Cache-Control"), "private") {
		t.Fatalf("feed headers: %v", rec.Header())
	}
	feed := rec.Body.String()
	if !strings.HasPrefix(feed, "BEGIN:VCALENDAR\r\n") || !strings.HasSuffix(feed, "END:VCALENDAR\r\n") {
		t.Fatalf("feed framing: %q", feed)
	}
	if n := strings.Count(feed, "BEGIN:VEVENT"); n != 2 {
		t.Fatalf("the feed has %d events, want the confirmed and the recent completed one", n)
	}
	if n := strings.Count(feed, "SUMMARY:RONAS session\r\n"); n != 2 || strings.Count(feed, "SUMMARY") != 2 {
		t.Fatalf("every summary is exactly RONAS session: %q", feed)
	}
	for _, b := range []model.Booking{confirmed, completed} {
		for _, line := range []string{
			"UID:" + b.ID.String() + "@ronas", "DTSTART:" + b.StartsAt.UTC().Format("20060102T150405Z"),
			"DTEND:" + b.StartsAt.Add(50*time.Minute).UTC().Format("20060102T150405Z"),
		} {
			if !strings.Contains(feed, line+"\r\n") {
				t.Fatalf("feed lacks %q:\n%s", line, feed)
			}
		}
	}
	for name, b := range skipped {
		if strings.Contains(feed, b.ID.String()) {
			t.Fatalf("the feed includes the %s booking", name)
		}
	}
	if strings.Contains(feed, foreign.ID.String()) {
		t.Fatal("the feed includes another client's booking")
	}
	// No clinical or identifying field of any kind.
	for _, bad := range []string{
		"DESCRIPTION", "LOCATION", "URL", "ATTENDEE", "ORGANIZER", "CATEGORIES", "COMMENT", "CONTACT", "GEO",
		room, "video.fake", p.client.name, p.th.name, p.client.email, p.th.email, "USD", "3900", "39.00", "Headline", "therapy", "intro",
	} {
		if strings.Contains(feed, bad) {
			t.Fatalf("the feed contains %q", bad)
		}
	}
	for _, line := range strings.Split(strings.TrimSuffix(feed, "\r\n"), "\r\n") {
		key := strings.SplitN(line, ":", 2)[0]
		switch key {
		case "BEGIN", "END", "VERSION", "PRODID", "CALSCALE", "X-WR-CALNAME", "UID", "DTSTAMP", "DTSTART", "DTEND", "SUMMARY":
		default:
			t.Fatalf("unexpected feed property %q", key)
		}
	}

	// A therapist's feed is the sessions they teach.
	therapistFeed := e.raw(p9Router, http.MethodGet, "/api/calendar/"+tokenOf(p.th), nil)
	if therapistFeed.Code != http.StatusOK || strings.Count(therapistFeed.Body.String(), "BEGIN:VEVENT") != 3 ||
		!strings.Contains(therapistFeed.Body.String(), foreign.ID.String()) || strings.Contains(therapistFeed.Body.String(), "DESCRIPTION") {
		t.Fatalf("therapist feed: %d %s", therapistFeed.Code, therapistFeed.Body.String())
	}
	// A client with no sessions has an empty, valid calendar.
	if empty := e.raw(p9Router, http.MethodGet, "/api/calendar/"+tokenOf(e.client()), nil); empty.Code != http.StatusOK ||
		strings.Contains(empty.Body.String(), "VEVENT") {
		t.Fatalf("empty feed: %d %s", empty.Code, empty.Body.String())
	}

	// Short and unknown tokens are an empty 404, so a probe learns nothing.
	for name, token := range map[string]string{
		"unknown":        strings.Repeat("a", 48),
		"too short":      clientToken[:31],
		"one char":       "a",
		"truncated real": clientToken[:40],
	} {
		rec := e.raw(p9Router, http.MethodGet, "/api/calendar/"+token, nil)
		if rec.Code != http.StatusNotFound || rec.Body.Len() != 0 {
			t.Fatalf("%s: status %d body %q", name, rec.Code, rec.Body.String())
		}
	}
}

// ---- oauth

func (x *p9) startOAuth(provider, token string) *httptest.ResponseRecorder {
	headers := map[string]string(nil)
	if token != "" {
		headers = cookies(accessCookie(token))
	}
	return x.e.raw(p9Router, http.MethodGet, "/api/calendar-sync/"+provider+"/start", headers)
}

func testOAuthNotConfigured(t *testing.T, e *env, x *p9) {
	c := e.client()
	for _, provider := range []string{"google", "outlook"} {
		for name, token := range map[string]string{"signed in": c.token, "anonymous": ""} {
			headers := map[string]string(nil)
			if token != "" {
				headers = cookies(accessCookie(token))
			}
			rec := e.raw(p9Off, http.MethodGet, "/api/calendar-sync/"+provider+"/start", headers)
			body := decode(t, rec)
			if rec.Code != http.StatusServiceUnavailable || body["error"] != "not_configured" || body["ok"] != false {
				t.Fatalf("%s %s: %d %s", provider, name, rec.Code, rec.Body.String())
			}
			if rec.Header().Get("Location") != "" || len(rec.Result().Cookies()) != 0 {
				t.Fatalf("%s %s: an unconfigured start redirected or set a cookie", provider, name)
			}
		}
	}
	// Nothing is available, and a callback cannot connect.
	res := e.raw(p9Off, http.MethodGet, "/api/v1/calendar/connections", bearer(c.token))
	if body := decode(t, res); res.Code != http.StatusOK || len(body["available"].([]any)) != 0 {
		t.Fatalf("available on an unconfigured server: %s", res.Body.String())
	}
	if x.vendor.total() != 0 {
		t.Fatal("an unconfigured provider reached a vendor")
	}
}

func testOAuthStart(t *testing.T, e *env, x *p9) {
	c := e.client()
	for _, bad := range []string{"yahoo", "GOOGLE", "microsoft"} {
		rec := e.raw(p9Router, http.MethodGet, "/api/calendar-sync/"+bad+"/start", cookies(accessCookie(c.token)))
		if body := decode(t, rec); rec.Code != http.StatusNotFound || body["error"] != "unknown provider" {
			t.Fatalf("%s: %d %s", bad, rec.Code, rec.Body.String())
		}
	}
	// No session: sign in first, and no state cookie.
	for name, token := range map[string]string{"anonymous": "", "garbage": "not-a-jwt"} {
		rec := x.startOAuth("google", token)
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != p9Base+"/sign-in" || len(rec.Result().Cookies()) != 0 {
			t.Fatalf("%s: %d %q", name, rec.Code, rec.Header().Get("Location"))
		}
	}

	for provider, scope := range map[string]string{"google": "https://www.googleapis.com/auth/calendar.events", "outlook": "offline_access Calendars.ReadWrite"} {
		rec := x.startOAuth(provider, c.token)
		if rec.Code != http.StatusFound {
			t.Fatalf("%s start: %d", provider, rec.Code)
		}
		loc, err := url.Parse(rec.Header().Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		if loc.Scheme+"://"+loc.Host+loc.Path != x.vendor.srv.URL+"/"+provider+"/auth" {
			t.Fatalf("%s redirects to %s", provider, loc)
		}
		q := loc.Query()
		state := q.Get("state")
		if q.Get("client_id") != provider+"-client-id" || q.Get("redirect_uri") != p9Base+"/api/calendar-sync/"+provider+"/callback" ||
			q.Get("response_type") != "code" || q.Get("scope") != scope || state == "" {
			t.Fatalf("%s query: %v", provider, q)
		}
		if (provider == "google") != (q.Get("access_type") == "offline" && q.Get("prompt") == "consent") {
			t.Fatalf("%s offline access: %v", provider, q)
		}
		if strings.Contains(loc.String(), "client-secret") {
			t.Fatal("the client secret is in the redirect")
		}
		var state1 *http.Cookie
		for _, ck := range rec.Result().Cookies() {
			if ck.Name == "calsync_state_"+provider {
				state1 = ck
			}
		}
		if state1 == nil || state1.Value != state || !state1.HttpOnly || !state1.Secure || state1.MaxAge != 600 ||
			state1.SameSite != http.SameSiteLaxMode || state1.Path != "/" {
			t.Fatalf("%s state cookie: %+v", provider, state1)
		}
		// Each start has a fresh state.
		again, _ := url.Parse(x.startOAuth(provider, c.token).Header().Get("Location"))
		if again.Query().Get("state") == state {
			t.Fatal("the state is reused")
		}
	}
	if x.vendor.total() != 0 {
		t.Fatal("start must not call the vendor")
	}
}

func (x *p9) callback(provider, token string, query url.Values, extra ...string) *httptest.ResponseRecorder {
	pairs := append([]string{accessCookie(token)}, extra...)
	if token == "" {
		pairs = extra
	}
	return x.e.raw(p9Router, http.MethodGet, "/api/calendar-sync/"+provider+"/callback?"+query.Encode(), cookies(pairs...))
}

func testOAuthCallback(t *testing.T, e *env, x *p9) {
	c, other := e.client(), e.client()
	state := "state-value-1234"
	cookieFor := func(provider string) string { return "calsync_state_" + provider + "=" + state }
	good := func(provider string) url.Values { return url.Values{"code": {"good"}, "state": {state}} }
	connected := p9Base + "/dashboard?calendar=connected"
	failed := p9Base + "/dashboard?calendar=error"

	for _, bad := range []string{"yahoo", "GOOGLE"} {
		rec := e.raw(p9Router, http.MethodGet, "/api/calendar-sync/"+bad+"/callback?code=good&state=x", cookies(accessCookie(c.token)))
		if body := decode(t, rec); rec.Code != http.StatusNotFound || body["error"] != "unknown provider" {
			t.Fatalf("%s: %d %s", bad, rec.Code, rec.Body.String())
		}
	}
	// No session sends the browser to sign in and exchanges nothing.
	rec := x.callback("google", "", good("google"), cookieFor("google"))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != p9Base+"/sign-in" {
		t.Fatalf("anonymous callback: %d %q", rec.Code, rec.Header().Get("Location"))
	}

	// A bad state, a missing state, a missing code, and a refused code all fail closed.
	for name, tc := range map[string]struct {
		query url.Values
		extra []string
	}{
		"wrong state":      {url.Values{"code": {"good"}, "state": {"other"}}, []string{cookieFor("google")}},
		"no state cookie":  {good("google"), nil},
		"no state param":   {url.Values{"code": {"good"}}, []string{cookieFor("google")}},
		"no code":          {url.Values{"state": {state}}, []string{cookieFor("google")}},
		"refused code":     {url.Values{"code": {"nope"}, "state": {state}}, []string{cookieFor("google")}},
		"outlook's cookie": {good("google"), []string{cookieFor("outlook")}},
	} {
		before := x.vendor.total()
		rec := x.callback("google", c.token, tc.query, tc.extra...)
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != failed {
			t.Fatalf("%s: %d %q", name, rec.Code, rec.Header().Get("Location"))
		}
		if len(x.connections(c.id, "google")) != 0 {
			t.Fatalf("%s: a connection was stored", name)
		}
		if name != "refused code" && x.vendor.total() != before {
			t.Fatalf("%s: the code was exchanged anyway", name)
		}
	}

	// A good callback stores both tokens as v1 ciphertext.
	rec = x.callback("google", c.token, good("google"), cookieFor("google"))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != connected {
		t.Fatalf("callback: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	var cleared bool
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == "calsync_state_google" && ck.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatal("the state cookie is not deleted")
	}
	exchange := x.vendor.tokenCalls("authorization_code")
	last := exchange[len(exchange)-1]
	if last.Form.Get("code") != "good" || last.Form.Get("redirect_uri") != p9Base+"/api/calendar-sync/google/callback" ||
		last.Form.Get("client_id") != "google-client-id" {
		t.Fatalf("exchange request: %v", last.Form)
	}
	rows := x.connections(c.id, "google")
	if len(rows) != 1 {
		t.Fatalf("%d connections", len(rows))
	}
	row := rows[0]
	if !strings.HasPrefix(row.AccessTokenEncrypted, "v1:") || row.RefreshTokenEncrypted == nil || !strings.HasPrefix(*row.RefreshTokenEncrypted, "v1:") {
		t.Fatalf("tokens at rest: %+v", row)
	}
	if strings.Contains(row.AccessTokenEncrypted, "access-google") || strings.Contains(*row.RefreshTokenEncrypted, "refresh-google") {
		t.Fatal("a token is stored in the clear")
	}
	if got, err := e.cipher.Decrypt(row.AccessTokenEncrypted); err != nil || got != "access-google-1" {
		t.Fatalf("access token: %q %v", got, err)
	}
	if got, err := e.cipher.Decrypt(*row.RefreshTokenEncrypted); err != nil || got != "refresh-google-1" {
		t.Fatalf("refresh token: %q %v", got, err)
	}
	if d := time.Until(row.ExpiresAt); d < 55*time.Minute || d > 61*time.Minute {
		t.Fatalf("expiry in %s", d)
	}

	// Reconnecting without a refresh token keeps the old one: one row only.
	rec = x.callback("google", c.token, url.Values{"code": {"norefresh"}, "state": {state}}, cookieFor("google"))
	if rec.Header().Get("Location") != connected {
		t.Fatalf("reconnect: %q", rec.Header().Get("Location"))
	}
	rows = x.connections(c.id, "google")
	if len(rows) != 1 || rows[0].RefreshTokenEncrypted == nil || rows[0].ID != row.ID {
		t.Fatalf("reconnect rows: %+v", rows)
	}
	if got, _ := e.cipher.Decrypt(rows[0].AccessTokenEncrypted); got != "access-google-2" {
		t.Fatalf("access token after reconnect: %q", got)
	}
	if got, _ := e.cipher.Decrypt(*rows[0].RefreshTokenEncrypted); got != "refresh-google-1" {
		t.Fatalf("refresh token after reconnect: %q", got)
	}

	// Outlook connects the same way, and another user's connection is separate.
	if rec := x.callback("outlook", c.token, good("outlook"), cookieFor("outlook")); rec.Header().Get("Location") != connected {
		t.Fatalf("outlook callback: %q", rec.Header().Get("Location"))
	}
	if rec := x.callback("outlook", other.token, good("outlook"), cookieFor("outlook")); rec.Header().Get("Location") != connected {
		t.Fatalf("second user: %q", rec.Header().Get("Location"))
	}
	if n := e.count("calendar_connections", "provider = 'outlook'"); n != 2 {
		t.Fatalf("outlook rows: %d", n)
	}
	if got, _ := e.cipher.Decrypt(x.connections(c.id, "outlook")[0].AccessTokenEncrypted); got != "access-outlook-1" {
		t.Fatalf("outlook access token: %q", got)
	}
	if n := e.count("calendar_connections", "user_id = ?", other.id); n != 1 {
		t.Fatalf("the other user has %d connections", n)
	}
}

func testCalendarDisconnect(t *testing.T, e *env, x *p9) {
	a, b := e.client(), e.client()
	x.connect(a.id, "google")
	x.connect(a.id, "outlook")
	x.connect(b.id, "google")

	list := e.call(p9Router, http.MethodGet, "/api/v1/calendar/connections", a.token, nil)
	e.expectOK(list, "connections")
	if got := strList(t, list.body["available"]); !reflect.DeepEqual(got, []string{"google", "outlook"}) {
		t.Fatalf("available: %v", got)
	}
	if got := strList(t, list.body["connected"]); len(got) != 2 {
		t.Fatalf("connected: %v", got)
	}
	if strings.Contains(list.raw, "access-") || strings.Contains(list.raw, "v1:") || strings.Contains(list.raw, "refresh-") {
		t.Fatalf("the list exposes a token: %s", list.raw)
	}

	for name, token := range map[string]string{"anonymous": "", "garbage": "x"} {
		e.expectError(e.call(p9Router, http.MethodDelete, "/api/v1/calendar/connections/google", token, nil), http.StatusUnauthorized, "unauthorized", "delete as "+name)
		e.expectError(e.call(p9Router, http.MethodGet, "/api/v1/calendar/connections", token, nil), http.StatusUnauthorized, "unauthorized", "list as "+name)
	}
	e.expectError(e.call(p9Router, http.MethodDelete, "/api/v1/calendar/connections/yahoo", a.token, nil), http.StatusBadRequest, "invalid", "unknown provider")
	if e.count("calendar_connections", "1 = 1") != 3 {
		t.Fatal("a rejected disconnect deleted a row")
	}

	e.expectOK(e.call(p9Router, http.MethodDelete, "/api/v1/calendar/connections/google", a.token, nil), "disconnect")
	if len(x.connections(a.id, "google")) != 0 || len(x.connections(a.id, "outlook")) != 1 || len(x.connections(b.id, "google")) != 1 {
		t.Fatal("disconnect must remove only this user's row for this provider")
	}
	e.expectOK(e.call(p9Router, http.MethodDelete, "/api/v1/calendar/connections/google", a.token, nil), "disconnect again")
	e.expectOK(e.call(p9Router, http.MethodDelete, "/api/v1/calendar/connections/outlook", b.token, nil), "disconnect with no row")
	if e.count("calendar_connections", "1 = 1") != 2 {
		t.Fatal("an idempotent disconnect changed other rows")
	}
	list = e.call(p9Router, http.MethodGet, "/api/v1/calendar/connections", a.token, nil)
	if got := strList(t, list.body["connected"]); !reflect.DeepEqual(got, []string{"outlook"}) {
		t.Fatalf("connected after disconnect: %v", got)
	}

	// Pushed event rows go with the connection.
	p := e.newPair()
	x.connect(p.client.id, "google")
	booking := e.dueBooking(p, 48*time.Hour, "confirmed")
	x.cal.Sync(context.Background(), booking.ID)
	if x.syncedCount(booking.ID) != 1 {
		t.Fatalf("synced rows: %d", x.syncedCount(booking.ID))
	}
	e.expectOK(e.call(p9Router, http.MethodDelete, "/api/v1/calendar/connections/google", p.client.token, nil), "disconnect")
	if x.syncedCount(booking.ID) != 0 {
		t.Fatal("event rows outlive the connection")
	}
}

// ---- push

func eventBody(t *testing.T, c vendorCall) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(c.Body), &out); err != nil {
		t.Fatalf("event body: %q", c.Body)
	}
	return out
}

func testCalendarPush(t *testing.T, e *env, x *p9) {
	p := e.newPair()
	room := "https://video.fake.test/room-push-secret"
	x.connect(p.client.id, "google")
	x.connect(p.th.id, "outlook")
	start := time.Now().Add(48 * time.Hour).Truncate(time.Second).UTC()
	b := e.careBooking(p.clientRow.ID, p.thRow.ID, start, "confirmed", &room)
	x.vendor.reset()

	x.cal.Sync(context.Background(), b.ID)
	g, o := x.vendor.created("google"), x.vendor.created("outlook")
	if len(g) != 1 || len(o) != 1 || x.syncedCount(b.ID) != 2 {
		t.Fatalf("created %d google and %d outlook events, %d rows", len(g), len(o), x.syncedCount(b.ID))
	}
	if g[0].Auth != "Bearer access-google-1" || o[0].Auth != "Bearer access-outlook-1" {
		t.Fatalf("event auth: %q %q", g[0].Auth, o[0].Auth)
	}
	gb, ob := eventBody(t, g[0]), eventBody(t, o[0])
	if gb["summary"] != "RONAS session" || ob["subject"] != "RONAS session" || len(gb) != 3 || len(ob) != 3 {
		t.Fatalf("event bodies: %s / %s", g[0].Body, o[0].Body)
	}
	if gb["start"].(map[string]any)["dateTime"] != start.Format(time.RFC3339) ||
		gb["end"].(map[string]any)["dateTime"] != start.Add(50*time.Minute).Format(time.RFC3339) ||
		ob["start"].(map[string]any)["timeZone"] != "UTC" {
		t.Fatalf("event times: %s / %s", g[0].Body, o[0].Body)
	}
	for _, c := range []vendorCall{g[0], o[0]} {
		for _, leak := range []string{room, "video.fake", p.client.name, p.th.name, p.client.email, p.th.email, "Headline", "3900", "description", "location", "attendees"} {
			if strings.Contains(strings.ToLower(c.Body), strings.ToLower(leak)) {
				t.Fatalf("a pushed event carries %q: %s", leak, c.Body)
			}
		}
	}

	// A second push is a no-op, not a duplicate.
	x.cal.Sync(context.Background(), b.ID)
	if len(x.vendor.created("google")) != 1 || len(x.vendor.created("outlook")) != 1 || x.syncedCount(b.ID) != 2 {
		t.Fatal("Sync pushed a duplicate")
	}

	// A booking that is not confirmed is never pushed.
	pending := e.dueBooking(p, 30*time.Hour, "pending")
	x.cal.Sync(context.Background(), pending.ID)
	x.cal.Sync(context.Background(), uuid.New())
	if x.syncedCount(pending.ID) != 0 || len(x.vendor.created("google")) != 1 {
		t.Fatal("a pending booking was pushed")
	}

	// Resync replaces each event.
	var before []model.SyncedCalendarEvent
	e.db.Where("booking_id = ?", b.ID).Find(&before)
	x.cal.Resync(context.Background(), b.ID)
	if len(x.vendor.deleted("google")) != 1 || len(x.vendor.deleted("outlook")) != 1 ||
		len(x.vendor.created("google")) != 2 || len(x.vendor.created("outlook")) != 2 || x.syncedCount(b.ID) != 2 {
		t.Fatalf("resync: %d+%d deletes, %d+%d creates", len(x.vendor.deleted("google")), len(x.vendor.deleted("outlook")),
			len(x.vendor.created("google")), len(x.vendor.created("outlook")))
	}
	for _, ev := range before {
		var n int64
		e.db.Model(&model.SyncedCalendarEvent{}).Where("id = ?", ev.ID).Count(&n)
		if n != 0 {
			t.Fatal("a resync kept the old event row")
		}
	}
	for _, d := range x.vendor.deleted("google") {
		if !strings.HasPrefix(d.Path, "/google/events/google-evt-") || d.Auth != "Bearer access-google-1" {
			t.Fatalf("delete request: %+v", d)
		}
	}

	// Remove deletes and forgets.
	x.cal.Remove(context.Background(), b.ID)
	if len(x.vendor.deleted("google")) != 2 || len(x.vendor.deleted("outlook")) != 2 || x.syncedCount(b.ID) != 0 {
		t.Fatal("remove did not clear the events")
	}
	x.cal.Remove(context.Background(), b.ID)
	if len(x.vendor.deleted("google")) != 2 {
		t.Fatal("a second remove deleted again")
	}
}

func testCalendarPushFailures(t *testing.T, e *env, x *p9) {
	p := e.newPair()
	x.connect(p.client.id, "google")
	b := e.dueBooking(p, 40*time.Hour, "confirmed")
	x.vendor.reset()

	// An expired access token is refreshed, saved, and used.
	if err := e.db.Model(&model.CalendarConnection{}).Where("user_id = ?", p.client.id).
		Update("expires_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	x.cal.Sync(context.Background(), b.ID)
	refreshes := x.vendor.tokenCalls("refresh_token")
	created := x.vendor.created("google")
	if len(refreshes) != 1 || refreshes[0].Form.Get("refresh_token") != "refresh-google-1" || len(created) != 1 ||
		created[0].Auth != "Bearer access-google-refreshed" {
		t.Fatalf("refresh: %d token calls, %d events", len(refreshes), len(created))
	}
	row := x.connections(p.client.id, "google")[0]
	if got, err := e.cipher.Decrypt(row.AccessTokenEncrypted); err != nil || got != "access-google-refreshed" || !strings.HasPrefix(row.AccessTokenEncrypted, "v1:") {
		t.Fatalf("refreshed token at rest: %q %v", got, err)
	}
	if !row.ExpiresAt.After(time.Now().Add(50 * time.Minute)) {
		t.Fatalf("expiry not extended: %s", row.ExpiresAt)
	}

	// A vendor that fails leaves no row and breaks nothing; a later push retries.
	b2 := e.dueBooking(p, 41*time.Hour, "confirmed")
	x.vendor.setFailEvents(true)
	x.cal.Sync(context.Background(), b2.ID)
	if x.syncedCount(b2.ID) != 0 {
		t.Fatal("a failed push left a row")
	}
	x.vendor.setFailEvents(false)
	x.cal.Sync(context.Background(), b2.ID)
	if x.syncedCount(b2.ID) != 1 {
		t.Fatal("the retry did not push")
	}

	// Expired with no refresh token: skipped quietly.
	b3 := e.dueBooking(p, 42*time.Hour, "confirmed")
	if err := e.db.Model(&model.CalendarConnection{}).Where("user_id = ?", p.client.id).
		Updates(map[string]any{"expires_at": time.Now().Add(-time.Hour), "refresh_token_encrypted": nil}).Error; err != nil {
		t.Fatal(err)
	}
	before := len(x.vendor.created("google"))
	x.cal.Sync(context.Background(), b3.ID)
	if x.syncedCount(b3.ID) != 0 || len(x.vendor.created("google")) != before {
		t.Fatal("pushed with no usable token")
	}
	// A connection the therapist has not made is simply absent.
	if x.syncedCount(b.ID) != 1 {
		t.Fatalf("only the client is connected: %d rows", x.syncedCount(b.ID))
	}
	// The vendor never saw a plaintext secret of ours except the client secret to its token endpoint.
	for _, c := range x.vendor.match(func(vendorCall) bool { return true }) {
		if strings.Contains(c.Body, p.client.email) || strings.Contains(c.Body, p.client.name) {
			t.Fatalf("a vendor call carries the user's identity: %s %s", c.Method, c.Path)
		}
	}
}

func testCalendarWiring(t *testing.T, e *env, x *p9) {
	// An intro booking, a reschedule, and a cancel each reach the pusher once.
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	// Outside the 24-hour window, where a session may still move.
	ms1, ms2 := e.slotAfter(slots, 30*time.Hour), e.slotAfter(slots, 72*time.Hour)
	res := e.do(http.MethodPost, "/api/v1/bookings/intro", w.client.token, map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": ms1})
	e.expectOK(res, "intro")
	id := uuid.MustParse(e.bookingID(res))
	if !e.pusher.has(func(f *fakePusher) []uuid.UUID { return f.synced }, id) {
		t.Fatal("an intro booking is pushed to calendars")
	}
	e.expectOK(e.do(http.MethodPost, "/api/v1/bookings/"+id.String()+"/reschedule", w.client.token, map[string]any{"startsAtMs": ms2}), "reschedule")
	if !e.pusher.has(func(f *fakePusher) []uuid.UUID { return f.resynced }, id) {
		t.Fatal("a reschedule re-pushes the event")
	}
	e.expectOK(e.cancel(w.client.token, id.String()), "cancel")
	if !e.pusher.has(func(f *fakePusher) []uuid.UUID { return f.removed }, id) {
		t.Fatal("a cancel removes the event")
	}
	// A refused cancel does not.
	e.pusher.reset()
	e.expectError(e.cancel(w.client.token, uuid.NewString()), http.StatusNotFound, "not_found", "unknown booking")
	if len(e.pusher.removed) != 0 {
		t.Fatal("a refused cancel removed events")
	}

	// A paid event confirms the booking and then pushes it.
	p := e.newPair()
	held := e.careBooking(p.clientRow.ID, p.thRow.ID, time.Now().Add(48*time.Hour), "pending", nil)
	if err := e.pay.HandleEvent(context.Background(), billing.Event{
		Provider: billing.GatewayStripe, ID: "evt_p9_paid", Type: "checkout.session.completed", Kind: billing.EventPaid,
		BookingID: held.ID.String(), PaymentRef: "pi_p9", AmountCents: 3900, Currency: "USD",
	}); err != nil {
		t.Fatal(err)
	}
	if e.bookingRow(held.ID.String()).Status != "confirmed" {
		t.Fatal("the paid event did not confirm the booking")
	}
	if !e.pusher.has(func(f *fakePusher) []uuid.UUID { return f.synced }, held.ID) {
		t.Fatal("a paid booking is pushed to calendars")
	}
	// A replayed webhook does not push twice.
	n := len(e.pusher.synced)
	if err := e.pay.HandleEvent(context.Background(), billing.Event{
		Provider: billing.GatewayStripe, ID: "evt_p9_paid", Type: "checkout.session.completed", Kind: billing.EventPaid,
		BookingID: held.ID.String(), PaymentRef: "pi_p9", AmountCents: 3900, Currency: "USD",
	}); err != nil {
		t.Fatal(err)
	}
	if len(e.pusher.synced) != n {
		t.Fatal("a replayed event pushed again")
	}
}

func testCalendarEndToEnd(t *testing.T, e *env, x *p9) {
	w := e.newWorld()
	x.connect(w.client.id, "google")
	x.connect(w.th.id, "outlook")
	slots := e.slots(w.client, w.profile.ID)
	// Outside the 24-hour window, where a session may still move.
	ms1, ms2 := e.slotAfter(slots, 30*time.Hour), e.slotAfter(slots, 72*time.Hour)
	x.vendor.reset()

	res := e.call(p9Router, http.MethodPost, "/api/v1/bookings/intro", w.client.token, map[string]any{"therapistId": w.profile.ID.String(), "startsAtMs": ms1})
	e.expectOK(res, "intro")
	id := uuid.MustParse(e.bookingID(res))
	g, o := x.vendor.created("google"), x.vendor.created("outlook")
	if len(g) != 1 || len(o) != 1 || eventBody(t, g[0])["summary"] != "RONAS session" || eventBody(t, o[0])["subject"] != "RONAS session" {
		t.Fatalf("intro push: %d google, %d outlook", len(g), len(o))
	}
	if x.syncedCount(id) != 2 {
		t.Fatalf("synced rows: %d", x.syncedCount(id))
	}

	e.expectOK(e.call(p9Router, http.MethodPost, "/api/v1/bookings/"+id.String()+"/reschedule", w.client.token, map[string]any{"startsAtMs": ms2}), "reschedule")
	if len(x.vendor.deleted("google")) != 1 || len(x.vendor.created("google")) != 2 || x.syncedCount(id) != 2 {
		t.Fatalf("reschedule: %d deletes, %d creates", len(x.vendor.deleted("google")), len(x.vendor.created("google")))
	}
	moved := eventBody(t, x.vendor.created("google")[1])
	if moved["start"].(map[string]any)["dateTime"] != time.UnixMilli(ms2).UTC().Format(time.RFC3339) {
		t.Fatalf("the new event is at the old time: %v", moved)
	}

	e.expectOK(e.call(p9Router, http.MethodPost, "/api/v1/bookings/"+id.String()+"/cancel", w.client.token, nil), "cancel")
	if len(x.vendor.deleted("google")) != 2 || len(x.vendor.deleted("outlook")) != 2 || x.syncedCount(id) != 0 {
		t.Fatal("a cancel leaves events behind")
	}
}

// ---- gallery

func testGallery(t *testing.T, e *env, x *p9) {
	index := e.raw(p9Router, http.MethodGet, "/api/dev/emails", nil)
	if index.Code != http.StatusOK || !strings.Contains(index.Body.String(), "session-reminder") || !strings.Contains(index.Body.String(), "new-message") {
		t.Fatalf("index: %d", index.Code)
	}
	for _, name := range email.Names() {
		for _, l := range []string{"en", "fa"} {
			rec := e.raw(p9Router, http.MethodGet, "/api/dev/emails?t="+name+"&l="+l, nil)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html") {
				t.Fatalf("%s/%s: %d", name, l, rec.Code)
			}
		}
	}
	if text := e.raw(p9Router, http.MethodGet, "/api/dev/emails?t=session-reminder&l=en&format=text", nil); text.Code != http.StatusOK ||
		strings.Contains(text.Body.String(), "<html") {
		t.Fatalf("text format: %d", text.Code)
	}
	if rec := e.raw(p9Router, http.MethodGet, "/api/dev/emails?t=nope", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown template: %d", rec.Code)
	}

	// In production there is no gallery, whatever is asked for.
	for _, target := range []string{"/api/dev/emails", "/api/dev/emails?t=session-reminder&l=en", "/api/dev/emails?t=nope"} {
		rec := e.raw(p9Off, http.MethodGet, target, nil)
		if body := decode(t, rec); rec.Code != http.StatusNotFound || body["error"] != "not found" || strings.Contains(rec.Body.String(), "<html") {
			t.Fatalf("production %s: %d %s", target, rec.Code, rec.Body.String())
		}
	}
}
