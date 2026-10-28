package notify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ronas/api/internal/email"
)

type recordedMail struct {
	to, subject, text, html string
}

type recorder struct {
	mu   sync.Mutex
	mail []recordedMail
	sms  []struct{ to, body string }
	err  error
}

func (r *recorder) SendEmail(_ context.Context, m Mail) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mail = append(r.mail, recordedMail{m.To, m.Subject, m.Text, m.HTML})
	return r.err
}

func (r *recorder) SendSMS(_ context.Context, to, body string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sms = append(r.sms, struct{ to, body string }{to, body})
	return r.err
}

var env = email.Env{BaseURL: "https://app.example.test"}

func TestNoopAndEmptyProvidersSucceedWithoutSending(t *testing.T) {
	ctx := context.Background()
	var n Notifier = Noop{}
	if err := n.NotifyClientReply(ctx, ClientReply{Email: "a@example.test"}); err != nil {
		t.Fatal(err)
	}
	if err := n.NotifyReportFiled(ctx, ReportFiled{}); err != nil {
		t.Fatal(err)
	}
	if err := n.NotifySessionReminder(ctx, SessionReminder{}); err != nil {
		t.Fatal(err)
	}

	// A provider with empty credentials never touches the network and reports success.
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer srv.Close()
	resend := Resend{BaseURL: srv.URL}
	twilio := Twilio{BaseURL: srv.URL, AccountSID: "AC1", AuthToken: "", From: "+10000000000"}
	if err := resend.SendEmail(ctx, Mail{To: "a@example.test", Subject: "s", Text: "t"}); err != nil {
		t.Fatal(err)
	}
	if err := twilio.SendSMS(ctx, "+10000000001", "hi"); err != nil {
		t.Fatal(err)
	}
	empty := Sender{Email: resend, SMS: twilio, Env: env}
	if err := empty.NotifyClientReply(ctx, ClientReply{Email: "a@example.test", Phone: "+10000000001", Locale: "en", MessagesURL: "https://x/messages"}); err != nil {
		t.Fatal(err)
	}
	if err := (Sender{Env: env}).NotifySessionReminder(ctx, SessionReminder{Email: "a@example.test", Phone: "+1", Timezone: "UTC"}); err != nil {
		t.Fatal(err)
	}
	if hits != 0 {
		t.Fatalf("an unconfigured provider made %d requests", hits)
	}
}

func TestResendRequest(t *testing.T) {
	var got struct {
		auth, ctype string
		body        map[string]any
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/emails" || r.Method != http.MethodPost {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		got.auth, got.ctype = r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&got.body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	r := Resend{APIKey: "re_test_key", From: "RONAS <hi@ronas.test>", BaseURL: srv.URL}
	if err := r.SendEmail(context.Background(), Mail{To: "a@example.test", Subject: "Subject", Text: "Text", HTML: "<p>Html</p>"}); err != nil {
		t.Fatal(err)
	}
	if got.auth != "Bearer re_test_key" || got.ctype != "application/json" {
		t.Fatalf("headers: %q %q", got.auth, got.ctype)
	}
	if got.body["from"] != "RONAS <hi@ronas.test>" || got.body["subject"] != "Subject" || got.body["text"] != "Text" || got.body["html"] != "<p>Html</p>" {
		t.Fatalf("body: %v", got.body)
	}
	if to, _ := got.body["to"].([]any); len(to) != 1 || to[0] != "a@example.test" {
		t.Fatalf("to: %v", got.body["to"])
	}

	// A text-only mail sends no html key, and the default sender is used.
	got.body = nil
	if err := (Resend{APIKey: "k", BaseURL: srv.URL}).SendEmail(context.Background(), Mail{To: "b@example.test", Subject: "s", Text: "t"}); err != nil {
		t.Fatal(err)
	}
	if _, has := got.body["html"]; has || got.body["from"] != "RONAS <no-reply@ronas.com>" {
		t.Fatalf("body: %v", got.body)
	}
}

func TestTwilioRequest(t *testing.T) {
	var user, pass string
	var form url.Values
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ = r.BasicAuth()
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		form, _ = url.ParseQuery(string(raw))
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	tw := Twilio{AccountSID: "AC123", AuthToken: "tok", From: "+15550001111", BaseURL: srv.URL}
	if err := tw.SendSMS(context.Background(), "+15550002222", "Hello"); err != nil {
		t.Fatal(err)
	}
	if path != "/2010-04-01/Accounts/AC123/Messages.json" || user != "AC123" || pass != "tok" {
		t.Fatalf("request: %s %s %s", path, user, pass)
	}
	if form.Get("To") != "+15550002222" || form.Get("From") != "+15550001111" || form.Get("Body") != "Hello" {
		t.Fatalf("form: %v", form)
	}
}

func TestProviderErrorsCarryTheStatusOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"bad address private@example.test"}`))
	}))
	defer srv.Close()
	err := (Resend{APIKey: "k", BaseURL: srv.URL}).SendEmail(context.Background(), Mail{To: "private@example.test", Subject: "s", Text: "t"})
	if err == nil || !strings.Contains(err.Error(), "422") || strings.Contains(err.Error(), "private@") {
		t.Fatalf("error: %v", err)
	}
}

func TestSessionReminderIsATimeAndALink(t *testing.T) {
	rec := &recorder{}
	s := Sender{Email: rec, SMS: rec, Env: env}
	start := time.Date(2026, 8, 4, 18, 30, 0, 0, time.UTC)
	err := s.NotifySessionReminder(context.Background(), SessionReminder{
		Email: "c@example.test", Phone: "+15550001111", Locale: "en", StartsAt: start, Timezone: "Asia/Dubai",
		Horizon: "1h", SessionURL: "https://app.example.test/en/sessions/abc",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.mail) != 1 || len(rec.sms) != 1 {
		t.Fatalf("sent %d mail and %d sms", len(rec.mail), len(rec.sms))
	}
	m := rec.mail[0]
	if m.to != "c@example.test" || m.subject != "Your session starts in an hour" {
		t.Fatalf("mail: %+v", m)
	}
	if !strings.Contains(m.text, "Tuesday, 4 August at 22:30 GMT+4") || !strings.Contains(m.text, "https://app.example.test/en/sessions/abc") {
		t.Fatalf("the reminder is the recipient's local time and a link: %s", m.text)
	}
	if rec.sms[0].to != "+15550001111" || rec.sms[0].body != "Your session starts in an hour: https://app.example.test/en/sessions/abc" {
		t.Fatalf("sms: %+v", rec.sms[0])
	}

	// No phone, no text.
	rec2 := &recorder{}
	if err := (Sender{Email: rec2, SMS: rec2, Env: env}).NotifySessionReminder(context.Background(), SessionReminder{
		Email: "c@example.test", Locale: "fa", StartsAt: start, Timezone: "Asia/Tehran", Horizon: "24h", SessionURL: "https://x/fa/sessions/1",
	}); err != nil {
		t.Fatal(err)
	}
	if len(rec2.mail) != 1 || len(rec2.sms) != 0 {
		t.Fatalf("sent %d mail and %d sms", len(rec2.mail), len(rec2.sms))
	}
	if !strings.Contains(rec2.mail[0].html, `dir="rtl"`) {
		t.Fatal("a Persian reminder is right to left")
	}
}

func TestClientReplyNoticeIsAnEmailAndAnSMSWithALink(t *testing.T) {
	rec := &recorder{}
	s := Sender{Email: rec, SMS: rec, Env: env}
	err := s.NotifyClientReply(context.Background(), ClientReply{
		Email: "c@example.test", Phone: "+15550001111", Locale: "en", MessagesURL: "https://app.example.test/en/messages",
	})
	if err != nil {
		t.Fatal(err)
	}
	if rec.mail[0].subject != "You have a new message on RONAS" || !strings.Contains(rec.mail[0].text, "/en/messages") {
		t.Fatalf("mail: %+v", rec.mail[0])
	}
	if rec.sms[0].body != "Our care team replied to you. Sign in to read the message: https://app.example.test/en/messages" {
		t.Fatalf("sms: %q", rec.sms[0].body)
	}
}

func TestReportNoticeNeedsASupportInbox(t *testing.T) {
	rec := &recorder{}
	n := ReportFiled{ReportID: "0a1b2c3d-0000-4000-8000-000000000001", Category: "safety", CrisisFlagged: true}
	if err := (Sender{Email: rec, Env: env}).NotifyReportFiled(context.Background(), n); err != nil {
		t.Fatal(err)
	}
	if len(rec.mail) != 0 {
		t.Fatal("with no SUPPORT_EMAIL nothing is sent")
	}
	if err := (Sender{Email: rec, Env: env, SupportEmail: "support@example.test"}).NotifyReportFiled(context.Background(), n); err != nil {
		t.Fatal(err)
	}
	m := rec.mail[0]
	if m.to != "support@example.test" || m.html != "" || !strings.Contains(m.subject, "crisis flag") || !strings.Contains(m.text, "Reference: 0a1b2c3d") {
		t.Fatalf("mail: %+v", m)
	}
}

func TestOneChannelFailingDoesNotStopTheOther(t *testing.T) {
	boom := errors.New("down")
	mailer := &recorder{err: boom}
	texter := &recorder{}
	s := Sender{Email: mailer, SMS: texter, Env: env}
	err := s.NotifyClientReply(context.Background(), ClientReply{Email: "c@example.test", Phone: "+15550001111", Locale: "en", MessagesURL: "https://x/m"})
	if !errors.Is(err, boom) {
		t.Fatalf("the failure is reported: %v", err)
	}
	if len(texter.sms) != 1 {
		t.Fatal("the SMS must still be attempted")
	}
}
