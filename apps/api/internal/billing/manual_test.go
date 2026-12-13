package billing_test

import (
	"strings"
	"testing"

	"github.com/ronas/api/internal/billing"
)

// Translated from src/features/payments/manual.test.ts.

func TestPaymentReference(t *testing.T) {
	id := "9f3c1b2a-4d5e-6f70-8192-a3b4c5d6e7f8"
	for kind, want := range map[billing.ManualKind]string{
		billing.ManualSession: "RNS-S-9F3C1B2A4D",
		// A package is its own kind: it is paid once, for four sessions.
		billing.ManualPackage: "RNS-PK-9F3C1B2A4D",
		billing.ManualPlan:    "RNS-P-9F3C1B2A4D",
		billing.ManualGeneral: "RNS-G-9F3C1B2A4D",
	} {
		if got := billing.PaymentReference(kind, id); got != want {
			t.Errorf("%s: %s, want %s", kind, got, want)
		}
	}
	if billing.PaymentReference(billing.ManualSession, id) != billing.PaymentReference(billing.ManualSession, id) {
		t.Error("a reference must be stable")
	}
	if got := billing.PaymentReference(billing.ManualPlan, "ab-1"); got != "RNS-P-AB10000000" {
		t.Errorf("punctuated id: %s", got)
	}
	if got := billing.PaymentReference(billing.ManualPlan, ""); got != "RNS-P-0000000000" {
		t.Errorf("empty id: %s", got)
	}
}

func TestChannelsFrom(t *testing.T) {
	// The email button always renders, so an unset email falls back to a
	// placeholder; details, shown as text, goes nil.
	got := billing.ChannelsFrom("  ", "")
	if got.Email != "pay@ronas.care" || got.Details != nil {
		t.Fatalf("%+v", got)
	}
	if got := billing.ChannelsFrom("pay-at-ronas", ""); got.Email != "pay@ronas.care" {
		t.Fatalf("malformed email: %+v", got)
	}
	got = billing.ChannelsFrom(" pay@ronas.care ", "IBAN DE00 0000")
	if got.Email != "pay@ronas.care" || got.Details == nil || *got.Details != "IBAN DE00 0000" {
		t.Fatalf("%+v", got)
	}
}

func TestMessageLinks(t *testing.T) {
	href := billing.MailtoHref("pay@ronas.care", "Manual payment RNS-S-9F3C1B", "Reference: RNS-S-9F3C1B\nAmount: $80")
	if !strings.HasPrefix(href, "mailto:pay@ronas.care?") || !strings.Contains(href, "subject=Manual%20payment%20RNS-S-9F3C1B") ||
		!strings.Contains(href, "%0A") || strings.Contains(href, "+") {
		t.Errorf("mailto: %s", href)
	}
	if !strings.Contains(billing.MailtoHref("a@b.co", "s", "+44"), "body=%2B44") {
		t.Error("a literal plus in the body must be percent-encoded")
	}
}

func TestManualChannelsSet(t *testing.T) {
	for _, c := range []struct {
		email, details string
		want           bool
	}{
		{"", "", false},
		{"not-an-email", "   ", false},
		{"pay@example.test", "", true},
		{"", "IBAN DE00 0000", true},
	} {
		if got := billing.ManualChannelsSet(c.email, c.details); got != c.want {
			t.Errorf("%q %q: got %v", c.email, c.details, got)
		}
	}
}
