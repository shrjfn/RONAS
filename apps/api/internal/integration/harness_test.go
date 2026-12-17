// Package integration runs the phase 5 endpoints against a real Postgres.
// Access tokens are signed directly with the same issuer the API verifies, so a
// therapist can carry the twoFactor claim without a TOTP enrolment per test.
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ronas/api/internal/notify"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/account"
	"github.com/ronas/api/internal/acl"
	"github.com/ronas/api/internal/admin"
	"github.com/ronas/api/internal/audit"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/bookings"
	"github.com/ronas/api/internal/calendar"
	"github.com/ronas/api/internal/care"
	"github.com/ronas/api/internal/consent"
	"github.com/ronas/api/internal/documents"
	"github.com/ronas/api/internal/domain/matching"
	"github.com/ronas/api/internal/domain/messaging"
	"github.com/ronas/api/internal/fakes"
	"github.com/ronas/api/internal/groups"
	"github.com/ronas/api/internal/matches"
	"github.com/ronas/api/internal/migrations"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/payments"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/crypto"
	"github.com/ronas/api/internal/platform/database"
	"github.com/ronas/api/internal/platform/httpserver"
	"github.com/ronas/api/internal/platform/jwt"
	"github.com/ronas/api/internal/platform/password"
	"github.com/ronas/api/internal/platform/testdb"
	"github.com/ronas/api/internal/privacy"
	"github.com/ronas/api/internal/safety"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const (
	accessSecret  = "test-access-secret-0123456789abcdef"
	refreshSecret = "test-refresh-secret-0123456789abcdef"

	// fixtureKey is the key behind the Node-produced ciphertext in fixtureCiphertext.
	// It is also the key the API under test uses.
	fixtureKey        = "fixture-data-encryption-key"
	fixtureCiphertext = "v1:VBC38o4mOKMi7GGvO04FrGF0Zhp/QnaMBOOBN34cxl1l6NvWw4Hm9I5l2dS9nqRF0W+OrDIrZDs2IpXSylclCa0IyaSXnxY9bOmsNyQ="
	fixturePlaintext  = "\u0627\u0636\u0637\u0631\u0627\u0628 note: I feel anxious about the move."

	routerNoKey   = "nokey"
	routerWithKey = "key"
)

var errBoom = errors.New("boom")

type fakeClassifier struct {
	blocks []messaging.ContentBlock
	err    error
	calls  []messaging.ClassifyRequest
}

func (f *fakeClassifier) Classify(_ context.Context, req messaging.ClassifyRequest) ([]messaging.ContentBlock, error) {
	f.calls = append(f.calls, req)
	return f.blocks, f.err
}

func (f *fakeClassifier) reset() { *f = fakeClassifier{} }

func (f *fakeClassifier) says(body string) {
	f.reset()
	f.blocks = []messaging.ContentBlock{{Type: "text", Text: body}}
}

type fakeRanker struct {
	blocks []matching.ContentBlock
	err    error
	calls  []matching.RankRequest
}

func (f *fakeRanker) Rank(_ context.Context, req matching.RankRequest) ([]matching.ContentBlock, error) {
	f.calls = append(f.calls, req)
	return f.blocks, f.err
}

func (f *fakeRanker) reset() { *f = fakeRanker{} }

func (f *fakeRanker) returns(ids ...string) {
	f.reset()
	body, _ := json.Marshal(map[string]any{"rankedIds": ids})
	f.blocks = []matching.ContentBlock{{Type: "text", Text: string(body)}}
}

type env struct {
	t          *testing.T
	db         *gorm.DB
	issuer     *jwt.Issuer
	cipher     *crypto.Cipher
	logs       *bytes.Buffer
	routers    map[string]*gin.Engine
	classifier *fakeClassifier
	ranker     *fakeRanker
	secrets    []string

	// Booking collaborators. Every gateway is a fake: no test reaches a provider.
	stripe *fakes.Gateway
	paypal *fakes.Gateway
	dev    *fakes.Gateway
	ledger *fakes.Ledger
	rooms  *fakes.Rooms
	clock  *testClock

	// Phase 8 collaborators. notifier is the fake behind the care team's notices.
	notifier *fakes.Notifier
	careSvcs []*care.Service

	// safety is the follow-up service every crisis flag reaches; alerts
	// records what it sent.
	safety *safety.Service
	alerts *alertRecorder
	// consents is the consent store behind the health-data gate.
	consents *consent.Store

	// pusher records the calendar pushes the booking and payment services make.
	pusher *fakePusher

	// Phase 7 stack, set only by newPayEnv.
	pay           *payments.Service
	adminSettings *billing.AdminSettings
	giftLedger    *billing.DBLedger
	fstripe       *fakeStripe
	fpaypal       *fakePayPal
	registry      *billing.Registry
	stripeGW      billing.Gateway
}

func newEnv(t *testing.T) *env { return buildEnv(t, false) }

// buildEnv wires the account, matching, admin, and booking handlers. real swaps
// the fake gateways, ledger, and rooms for the phase 7 stack: the real registry
// bindings, the SQL ledger, and the payments handler, with the Stripe and PayPal
// gateways pointed at local fake servers.
func buildEnv(t *testing.T, real bool) *env {
	t.Helper()
	db, err := database.Open(testdb.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Up(context.Background(), db.Gorm()); err != nil {
		t.Fatal(err)
	}
	issuer, err := jwt.New(accessSecret, refreshSecret)
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.New(fixtureKey, true)
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	e := &env{
		t: t, db: db.Gorm(), issuer: issuer, cipher: cipher, logs: &logs,
		routers: map[string]*gin.Engine{}, classifier: &fakeClassifier{}, ranker: &fakeRanker{},
		stripe: fakes.NewGateway(billing.GatewayStripe), paypal: fakes.NewGateway(billing.GatewayPayPal),
		dev: fakes.NewGateway(billing.GatewayDev), ledger: fakes.NewLedger(), rooms: &fakes.Rooms{},
		clock: &testClock{}, notifier: &fakes.Notifier{}, pusher: &fakePusher{},
	}
	registry := billing.NewRegistry(billing.DBSettings{DB: db.Gorm()}, true)
	bookingOpts := bookings.Options{
		Registry: registry, Ledger: e.ledger, Rooms: e.rooms, BaseURL: "https://app.example.test", Log: log, Now: e.clock.Now,
		Calendar: e.pusher,
	}
	var payHandler *payments.Handler
	if real {
		e.wireBilling(db.Gorm(), registry, &bookingOpts, log)
	} else {
		registry.Register(e.stripe)
		registry.Register(e.paypal)
		registry.Register(e.dev)
		registry.Register(billing.Manual{})
	}
	scheduling, err := bookings.NewService(db.Gorm(), bookingOpts)
	if err != nil {
		t.Fatal(err)
	}
	if real {
		e.pay.BindSeries(scheduling)
	}
	parse := func(raw string) (authz.Principal, error) {
		a, err := issuer.ParseAccess(raw)
		if err != nil {
			return authz.Principal{}, err
		}
		return authz.Principal{UserID: a.UserID, Role: a.Role, TwoFactor: a.TwoFactor}, nil
	}
	perms := acl.NewService(db.Gorm())
	if real {
		payHandler = payments.NewHandler(e.pay, e.adminSettings, registry, parse, perms)
	}
	e.consents = consent.New(db.Gorm(), log, nil)
	e.alerts = &alertRecorder{}
	e.safety = safety.New(db.Gorm(), e.alerts, "https://app.example.test", log, e.clock.Now)
	t.Cleanup(e.safety.Wait)
	for name, key := range map[string]string{routerNoKey: "", routerWithKey: "test-key"} {
		profiles, err := account.NewService(db.Gorm(), account.Options{
			Cipher: cipher, Log: log, AnthropicKey: key, ClassifierModel: "classifier-test", Classifier: e.classifier,
		})
		if err != nil {
			t.Fatal(err)
		}
		profiles.SetSafety(e.safety)
		matcher, err := matches.NewService(db.Gorm(), matches.Options{APIKey: key, Model: "model-test", Ranker: e.ranker, Log: log})
		if err != nil {
			t.Fatal(err)
		}
		matcher.BindOpenTimes(scheduling)
		queue, err := admin.NewService(db.Gorm(), log)
		if err != nil {
			t.Fatal(err)
		}
		// As in cmd/api: the admin service holds the ACL (role routes), the
		// registry, and the ledger the bookings service uses.
		queue.BindDependencies(perms, registry, bookingOpts.Ledger)
		eraser := privacy.New(db.Gorm(), cipher, e.consents, dbPasswords{db.Gorm()}, log, e.clock.Now)
		queue.SetEraser(eraser)
		careSvc, err := care.NewService(db.Gorm(), care.Options{
			Cipher: cipher, Rooms: e.rooms, Notifier: e.notifier, BaseURL: "https://app.example.test",
			AnthropicKey: key, ClassifierModel: "classifier-test", Classifier: e.classifier, Log: log, Now: e.clock.Now,
			Safety: e.safety,
		})
		if err != nil {
			t.Fatal(err)
		}
		e.careSvcs = append(e.careSvcs, careSvc)
		groupSvc, err := groups.NewService(db.Gorm(), groups.Options{
			Registry: registry, Rooms: e.rooms, BaseURL: "https://app.example.test", Log: log, Now: e.clock.Now,
		})
		if err != nil {
			t.Fatal(err)
		}
		calSvc, err := calendar.NewService(calendar.Options{DB: db.Gorm(), Cipher: cipher, Log: log})
		if err != nil {
			t.Fatal(err)
		}
		e.routers[name] = httpserver.New(log, db, httpserver.Options{Mount: func(r *gin.Engine) {
			r.Use(audit.Mutations(db.Gorm(), log, e.clock.Now))
			account.NewHandler(profiles, parse, e.consents.RequireHealthData()).Mount(r)
			matches.NewHandler(matcher, parse).Mount(r)
			admin.NewHandler(queue, parse, perms).Mount(r)
			bookings.NewHandler(scheduling, parse).Mount(r)
			calendar.NewHandler(calSvc, parse, false).Mount(r)
			care.NewHandler(careSvc, parse, perms, e.consents.RequireHealthData()).Mount(r)
			consent.NewHandler(e.consents, parse).Mount(r)
			privacy.NewHandler(eraser, parse, false).Mount(r)
			safety.NewHandler(e.safety, parse, perms).Mount(r)
			documents.NewHandler(documents.New(db.Gorm(), cipher, log, e.clock.Now), parse, perms).Mount(r)
			audit.NewHandler(db.Gorm(), parse, perms).Mount(r)
			groups.NewHandler(groupSvc, parse).Mount(r)
			if payHandler != nil {
				payHandler.Mount(r)
			}
		}})
	}
	t.Cleanup(func() { e.assertLogsClean() })
	return e
}

// reset empties the product tables so a test controls the full therapist set.
func (e *env) reset() {
	e.t.Helper()
	if err := e.db.Exec(`TRUNCATE "user", therapist_profiles, client_profiles CASCADE`).Error; err != nil {
		e.t.Fatal(err)
	}
}

// track marks values that must never reach the log.
func (e *env) track(values ...string) {
	for _, v := range values {
		if len(v) >= 6 {
			e.secrets = append(e.secrets, v)
		}
	}
}

func (e *env) assertLogsClean() {
	e.t.Helper()
	text := e.logs.String()
	for _, s := range e.secrets {
		if strings.Contains(text, s) {
			e.t.Fatalf("log contains a tracked value of length %d", len(s))
		}
	}
}

type person struct {
	id    uuid.UUID
	name  string
	email string
	token string
}

func (e *env) newUser(role string, twoFactor bool) person {
	e.t.Helper()
	id := uuid.New()
	p := person{id: id, name: "Person " + id.String()[:8], email: id.String()[:8] + "@example.test"}
	now := time.Now().UTC()
	user := model.User{
		ID: id, Name: p.name, Email: p.email, Role: role, TwoFactorEnabled: twoFactor,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := e.db.Create(&user).Error; err != nil {
		e.t.Fatal(err)
	}
	// Every test account has agreed to the terms, as sign-up requires; a client
	// has also given health-data consent. TestHealthDataConsent covers refusal.
	kinds := []string{consent.Terms, consent.Age18}
	if role == "client" {
		kinds = append(kinds, consent.HealthData)
	}
	if err := e.consents.Record(nil, id, kinds, "granted"); err != nil {
		e.t.Fatal(err)
	}
	token, err := e.issuer.SignAccess(id, role, twoFactor, now)
	if err != nil {
		e.t.Fatal(err)
	}
	p.token = token
	e.track(p.name, p.email, token)
	return p
}

func (e *env) client() person    { return e.newUser("client", false) }
func (e *env) admin() person     { return e.newUser("admin", true) }
func (e *env) therapist() person { return e.newUser("therapist", true) }

// therapistNo2FA is a therapist whose token lacks the twoFactor claim.
func (e *env) therapistNo2FA() person { return e.newUser("therapist", false) }

// adminNo2FA is an admin whose token lacks the twoFactor claim. Staff routes
// refuse it with two_factor_required.
func (e *env) adminNo2FA() person { return e.newUser("admin", false) }

// superAdmin is the protected account with a two-factor token.
func (e *env) superAdmin() person { return e.newUser("super_admin", true) }

type therapistSpec struct {
	status         string
	specialties    []string
	dialects       []string
	price          int32
	timezone       string
	licenseCountry *string
	headline       string
	bio            string
}

// seedTherapist inserts a therapist user and profile with the given vetting status.
func (e *env) seedTherapist(spec therapistSpec) (person, model.TherapistProfile) {
	e.t.Helper()
	p := e.newUser("therapist", true)
	if spec.status == "" {
		spec.status = "approved"
	}
	if spec.specialties == nil {
		spec.specialties = []string{"anxiety"}
	}
	if spec.dialects == nil {
		spec.dialects = []string{"farsi"}
	}
	if spec.price == 0 {
		spec.price = 3900
	}
	if spec.timezone == "" {
		spec.timezone = "Europe/Berlin"
	}
	step := "pending"
	if spec.status == "approved" {
		step = "passed"
	}
	headline, bio := spec.headline, spec.bio
	if headline == "" {
		headline = "Headline " + p.id.String()[:6]
	}
	if bio == "" {
		bio = "Bio " + p.id.String()[:6]
	}
	specialties, _ := json.Marshal(spec.specialties)
	dialects, _ := json.Marshal(spec.dialects)
	now := time.Now().UTC()
	profile := model.TherapistProfile{
		ID: uuid.New(), UserID: p.id, Headline: &headline, Bio: &bio,
		Specialties: datatypes.JSON(specialties), Dialects: datatypes.JSON(dialects),
		LicenseCountry: spec.licenseCountry, SessionPriceCents: spec.price, Currency: "USD", Timezone: spec.timezone,
		VettingStatus: spec.status, VettingCredentials: step, VettingCulturalReview: step, VettingTrialSessions: step,
		CancellationWindowHours: 24, CreatedAt: now, UpdatedAt: now,
	}
	if err := e.db.Create(&profile).Error; err != nil {
		e.t.Fatal(err)
	}
	return p, profile
}

func (e *env) clientProfile(userID uuid.UUID) model.ClientProfile {
	e.t.Helper()
	var profile model.ClientProfile
	if err := e.db.Where("user_id = ?", userID).Take(&profile).Error; err != nil {
		e.t.Fatal(err)
	}
	return profile
}

func (e *env) userRow(id uuid.UUID) model.User {
	e.t.Helper()
	var user model.User
	if err := e.db.Where("id = ?", id).Take(&user).Error; err != nil {
		e.t.Fatal(err)
	}
	return user
}

func (e *env) therapistProfile(userID uuid.UUID) model.TherapistProfile {
	e.t.Helper()
	var profile model.TherapistProfile
	if err := e.db.Where("user_id = ?", userID).Take(&profile).Error; err != nil {
		e.t.Fatal(err)
	}
	return profile
}

// missing, passed as a field value, removes the field from the request body.
type missing struct{}

func merge(base, over map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		if _, drop := v.(missing); drop {
			delete(out, k)
			continue
		}
		out[k] = v
	}
	return out
}

type response struct {
	code int
	body map[string]any
	raw  string
}

func (e *env) call(router, method, path, token string, body any) response {
	e.t.Helper()
	var raw string
	switch b := body.(type) {
	case nil:
	case string:
		raw = b
	default:
		encoded, err := json.Marshal(b)
		if err != nil {
			e.t.Fatal(err)
		}
		raw = string(encoded)
	}
	var reader *strings.Reader
	if raw != "" {
		reader = strings.NewReader(raw)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	if raw != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.routers[router].ServeHTTP(rec, req)
	res := response{code: rec.Code, raw: rec.Body.String()}
	if err := json.Unmarshal(rec.Body.Bytes(), &res.body); err != nil {
		e.t.Fatalf("%s %s status %d: body is not JSON", method, path, rec.Code)
	}
	return res
}

func (e *env) do(method, path, token string, body any) response {
	e.t.Helper()
	return e.call(routerNoKey, method, path, token, body)
}

func (e *env) expectOK(res response, what string) {
	e.t.Helper()
	if res.code != http.StatusOK || res.body["ok"] != true {
		e.t.Fatalf("%s: status %d body %s", what, res.code, res.raw)
	}
}

func (e *env) expectError(res response, status int, code string, what string) {
	e.t.Helper()
	if res.code != status || res.body["ok"] != false || res.body["error"] != code {
		e.t.Fatalf("%s: want %d %s, got %d %s", what, status, code, res.code, res.raw)
	}
}

func strList(t *testing.T, v any) []string {
	t.Helper()
	items, ok := v.([]any)
	if !ok {
		t.Fatalf("not a list: %#v", v)
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = fmt.Sprint(item)
	}
	return out
}

func textBlocks(body string) []matching.ContentBlock {
	return []matching.ContentBlock{{Type: "text", Text: body}}
}

// testClock is the booking service clock. A zero offset is the wall clock.
type testClock struct{ offset time.Duration }

func (c *testClock) Now() time.Time { return time.Now().UTC().Add(c.offset) }

// alertRecorder is the fake behind the safety alert.
type alertRecorder struct {
	mu   sync.Mutex
	sent []notify.SafetyFlag
}

func (a *alertRecorder) NotifySafetyFlag(_ context.Context, n notify.SafetyFlag) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sent = append(a.sent, n)
	return nil
}

func (a *alertRecorder) snapshot() []notify.SafetyFlag {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]notify.SafetyFlag(nil), a.sent...)
}

// dbPasswords checks a password against the credential row, as auth does.
type dbPasswords struct{ db *gorm.DB }

func (d dbPasswords) VerifyPassword(ctx context.Context, userID uuid.UUID, pw string) bool {
	var acct model.Account
	if err := d.db.WithContext(ctx).Where("user_id = ? AND provider_id = 'credential'", userID).Take(&acct).Error; err != nil || acct.Password == nil {
		return false
	}
	ok, err := password.Verify(*acct.Password, pw)
	return err == nil && ok
}
