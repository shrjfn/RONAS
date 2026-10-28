package email

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

var testEnv = Env{BaseURL: "https://app.example.test"}

// wantNames is the registry in src/lib/email/index.ts. A name added there needs a
// template here, and the other way round.
var wantNames = []string{
	"verify-email", "password-reset", "password-changed", "new-device-sign-in", "two-factor-enabled",
	"welcome", "matches-ready", "intake-abandoned",
	"booking-confirmed", "booking-cancelled", "booking-rescheduled", "session-reminder", "session-no-show",
	"payment-receipt", "payment-failed", "subscription-renewing", "subscription-cancelled", "payout-sent",
	"new-message",
	"booking-new-therapist", "application-approved", "application-rejected", "licence-expiring",
	"group-enrolled", "group-session-starting", "group-waitlist-open",
}

func TestRegistryHasEveryNameFromTheWebApp(t *testing.T) {
	got := Names()
	if len(got) != len(wantNames) {
		t.Fatalf("registry has %d names, the web app has %d", len(got), len(wantNames))
	}
	seen := map[string]bool{}
	for _, n := range got {
		seen[n] = true
	}
	for _, n := range wantNames {
		if !seen[n] {
			t.Fatalf("missing template %q", n)
		}
	}
}

var (
	styleAttr = regexp.MustCompile(`style="([^"]*)"`)
	styleDecl = regexp.MustCompile(`^(\s*[a-zA-Z-]+\s*:[^;]*;)+$`)
	hrefAttr  = regexp.MustCompile(`href="([^"]+)"`)
	imgTag    = regexp.MustCompile(`<img[^>]+logo-[a-z]{2}-(sage|white)\.png[^>]*>`)
	preheader = regexp.MustCompile(`mso-hide:all;">[^<]+<`)
)

func TestEveryTemplateRenders(t *testing.T) {
	for _, l := range []Locale{EN, FA} {
		for _, name := range Names() {
			t.Run(fmt.Sprintf("%s/%s", name, l), func(t *testing.T) {
				content, ok := Fixture(testEnv, name, l)
				if !ok {
					t.Fatal("no fixture")
				}
				mail := Render(testEnv, content, l)

				if strings.TrimSpace(mail.Subject) == "" || strings.TrimSpace(mail.Text) == "" || !strings.Contains(mail.HTML, "<!doctype html>") {
					t.Fatal("missing subject, text part, or HTML part")
				}
				dir := "ltr"
				if l == FA {
					dir = "rtl"
				}
				if !strings.Contains(mail.HTML, fmt.Sprintf(`<html lang="%s" dir="%s">`, l, dir)) {
					t.Fatal("document direction does not follow the locale")
				}
				if !preheader.MatchString(mail.HTML) {
					t.Fatal("no inbox preview text")
				}
				// A double quote inside a font stack ends the attribute early and
				// silently drops every declaration after it.
				for _, m := range styleAttr.FindAllStringSubmatch(mail.HTML, -1) {
					if !styleDecl.MatchString(strings.TrimSpace(m[1])) {
						t.Fatalf("malformed style attribute %q", m[1])
					}
				}
				if regexp.MustCompile(`margin-inline|padding-inline|inset-inline`).MatchString(mail.HTML) {
					t.Fatal("CSS logical properties are ignored by email clients")
				}
				var content2 []string
				for _, m := range hrefAttr.FindAllStringSubmatch(mail.HTML, -1) {
					if !strings.HasPrefix(m[1], "http://") && !strings.HasPrefix(m[1], "https://") {
						t.Fatalf("relative href %q is dead in an inbox", m[1])
					}
					if !strings.HasSuffix(m[1], "/"+string(l)) && !strings.HasSuffix(m[1], "/dashboard/settings") {
						content2 = append(content2, m[1])
					}
				}
				for _, u := range content2 {
					if !strings.Contains(mail.Text, u) {
						t.Fatalf("link %q is missing from the text part", u)
					}
				}
				imgs := imgTag.FindAllString(mail.HTML, -1)
				if len(imgs) != 2 {
					t.Fatalf("want masthead and footer wordmarks, got %d", len(imgs))
				}
				for _, tag := range imgs {
					if !regexp.MustCompile(`alt="[^"]+"`).MatchString(tag) || !regexp.MustCompile(`width="\d+" height="\d+"`).MatchString(tag) {
						t.Fatalf("wordmark needs alt text and fixed size: %s", tag)
					}
				}
			})
		}
	}
}

func TestSessionReminderCarriesATimeAndALinkOnly(t *testing.T) {
	when := FormatWhen(time.Date(2026, 8, 4, 18, 30, 0, 0, time.UTC), "Asia/Dubai", EN)
	for _, horizon := range []string{Horizon24h, Horizon1h} {
		for _, l := range []Locale{EN, FA} {
			mail := Render(testEnv, SessionReminder(l, SessionReminderProps{
				WhenLabel: when, Horizon: horizon, SessionURL: testEnv.AppURL(l, "/sessions/abc"),
			}), l)
			if !strings.Contains(mail.Text, "/sessions/abc") || !strings.Contains(mail.Text, when) {
				t.Fatalf("%s %s reminder lost the time or the link", horizon, l)
			}
		}
	}
	soon := SessionReminder(EN, SessionReminderProps{WhenLabel: when, Horizon: Horizon1h, SessionURL: "https://x/y"})
	later := SessionReminder(EN, SessionReminderProps{WhenLabel: when, Horizon: Horizon24h, SessionURL: "https://x/y"})
	if soon.Subject == later.Subject {
		t.Fatal("the 1h and 24h reminders must read differently")
	}
}

func TestNewMessageNeverIncludesAMessage(t *testing.T) {
	// The props have no field for a body, so the rule is structural. This pins
	// the copy: it says content does not travel by email.
	en := Render(testEnv, NewMessage(EN, NewMessageProps{From: FromCareTeam, MessagesURL: "https://app.example.test/en/messages"}), EN)
	if !strings.Contains(en.Text, "your care team") || !strings.Contains(en.Text, "none of the content travels by email") {
		t.Fatalf("unexpected copy: %s", en.Text)
	}
	fa := Render(testEnv, NewMessage(FA, NewMessageProps{From: FromClient, MessagesURL: "https://app.example.test/fa/messages"}), FA)
	if !strings.Contains(fa.Text, "یکی از مراجعان") {
		t.Fatalf("a client sender is a role, not a name: %s", fa.Text)
	}
}

func TestSupportNoticeIsContentFree(t *testing.T) {
	n := SupportNotice(SupportNoticeProps{ReportID: "0a1b2c3d-0000-4000-8000-000000000001", Category: "safety", CrisisFlagged: true})
	if n.Subject != "[RONAS] New client report (safety) — crisis flag" {
		t.Fatalf("subject: %q", n.Subject)
	}
	for _, want := range []string{"Reference: 0a1b2c3d-0000-4000-8000-000000000001", "Category: safety", "Crisis screen: flagged"} {
		if !strings.Contains(n.Text, want) {
			t.Fatalf("missing %q in %q", want, n.Text)
		}
	}
	clear := SupportNotice(SupportNoticeProps{ReportID: "r1", Category: "billing"})
	if strings.Contains(clear.Subject, "crisis") || !strings.Contains(clear.Text, "Crisis screen: clear") {
		t.Fatalf("unflagged notice: %q %q", clear.Subject, clear.Text)
	}
	// A value that is not an identifier cannot carry text into the mail.
	hostile := SupportNotice(SupportNoticeProps{ReportID: "x\nI cannot sleep", Category: "a b<script>"})
	if strings.Contains(hostile.Text, "sleep") || strings.Contains(hostile.Text, "<") || strings.Contains(hostile.Subject, " b") {
		t.Fatalf("free text leaked: %q %q", hostile.Subject, hostile.Text)
	}
}

func TestFormatting(t *testing.T) {
	at := time.Date(2026, time.August, 4, 18, 30, 0, 0, time.UTC)
	if got := FormatWhen(at, "Asia/Dubai", EN); got != "Tuesday, 4 August at 22:30 GMT+4" {
		t.Fatalf("en when: %q", got)
	}
	if got := FormatDay(at, "Asia/Dubai", EN); got != "4 August 2026" {
		t.Fatalf("en day: %q", got)
	}
	// 4 August 2026 is 13 Mordad 1405 in the Solar Hijri calendar.
	if got := FormatDay(at, "Asia/Tehran", FA); got != "۱۳ مرداد ۱۴۰۵" {
		t.Fatalf("fa day: %q", got)
	}
	if got := FormatWhen(at, "Asia/Tehran", FA); !strings.HasPrefix(got, "سه‌شنبه ۱۳ مرداد، ساعت ۲۲:۰۰") {
		t.Fatalf("fa when: %q", got)
	}
	// Nowruz 1405 is 21 March 2026.
	if got := FormatDay(time.Date(2026, 3, 21, 12, 0, 0, 0, time.UTC), "Asia/Tehran", FA); got != "۱ فروردین ۱۴۰۵" {
		t.Fatalf("nowruz: %q", got)
	}
	// A session near midnight lands on the reader's date, not UTC's.
	late := time.Date(2026, 8, 4, 22, 30, 0, 0, time.UTC)
	if got := FormatDay(late, "America/Los_Angeles", EN); got != "4 August 2026" {
		t.Fatalf("la day: %q", got)
	}
	if got := FormatDay(late, "Asia/Dubai", EN); got != "5 August 2026" {
		t.Fatalf("dubai day: %q", got)
	}
	if got := FormatWhen(at, "Europe/London", EN); got != "Tuesday, 4 August at 19:30 BST" {
		t.Fatalf("london: %q", got)
	}
	if got := FormatMoney(6500, "EUR", EN); got != "€65.00" {
		t.Fatalf("eur: %q", got)
	}
	if got := FormatMoney(1234500, "JPY", EN); got != "JP¥1,234,500" {
		t.Fatalf("jpy has no minor unit: %q", got)
	}
	if got := FormatNumber(14, FA); got != "۱۴" {
		t.Fatalf("fa digits: %q", got)
	}
	if got := FormatWhen(at, "Not/AZone", EN); !strings.Contains(got, "18:30") {
		t.Fatalf("unknown zone should fall back to UTC: %q", got)
	}
}

func TestURLs(t *testing.T) {
	if got := (Env{BaseURL: "https://x.test/"}).AppURL(FA, "/sessions/1"); got != "https://x.test/fa/sessions/1" {
		t.Fatal(got)
	}
	if got := (Env{}).AbsoluteURL("a"); got != "http://localhost:3000/a" {
		t.Fatal(got)
	}
}

func galleryRouter(production bool) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	Gallery{Env: testEnv, Production: production}.Mount(r)
	return r
}

func get(r http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestGalleryIsOffInProduction(t *testing.T) {
	r := galleryRouter(true)
	for _, target := range []string{"/api/dev/emails", "/api/dev/emails?t=welcome&l=en"} {
		rec := get(r, target)
		if rec.Code != http.StatusNotFound || strings.TrimSpace(rec.Body.String()) != `{"error":"not found"}` {
			t.Fatalf("%s: %d %s", target, rec.Code, rec.Body.String())
		}
	}
}

func TestGalleryServesOutsideProduction(t *testing.T) {
	r := galleryRouter(false)
	index := get(r, "/api/dev/emails")
	if index.Code != http.StatusOK || !strings.HasPrefix(index.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("index: %d %s", index.Code, index.Header().Get("Content-Type"))
	}
	for _, name := range Names() {
		if !strings.Contains(index.Body.String(), name) {
			t.Fatalf("index lacks %s", name)
		}
	}
	html := get(r, "/api/dev/emails?t=welcome&l=fa")
	if html.Code != http.StatusOK || !strings.Contains(html.Body.String(), `dir="rtl"`) {
		t.Fatalf("html: %d", html.Code)
	}
	text := get(r, "/api/dev/emails?t=session-reminder&l=en&format=text")
	if text.Code != http.StatusOK || !strings.HasPrefix(text.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("text: %d", text.Code)
	}
	// The preview is re-pointed at the origin the request used.
	if strings.Contains(html.Body.String(), "app.example.test") || !strings.Contains(html.Body.String(), "http://example.com") {
		t.Fatal("preview links must use the request origin")
	}
	unknown := get(r, "/api/dev/emails?t=nope")
	if unknown.Code != http.StatusNotFound || !strings.Contains(unknown.Body.String(), "unknown template") {
		t.Fatalf("unknown: %d %s", unknown.Code, unknown.Body.String())
	}
}
