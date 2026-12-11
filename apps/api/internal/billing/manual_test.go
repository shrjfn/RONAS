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
		billing.ManualSession: "RNS-S-9F3C1B",
		// A package is its own kind: it is paid once, for four sessions.
		billing.ManualPackage: "RNS-PK-9F3C1B",
		billing.ManualPlan:    "RNS-P-9F3C1B",
		billing.ManualGeneral: "RNS-G-9F3C1B",
	} {
		if got := billing.PaymentReference(kind, id); got != want {
			t.Errorf("%s: %s, want %s", kind, got, want)
		}
	}
	if billing.PaymentReference(billing.ManualSession, id) != billing.PaymentReference(billing.ManualSession, id) {
		t.Error("a reference must be stable")
	}
	if got := billing.PaymentReference(billing.ManualPlan, "ab-1"); got != "RNS-P-AB1000" {
		t.Errorf("punctuated id: %s", got)
	}
	if got := billing.PaymentReference(billing.ManualPlan, ""); got != "RNS-P-000000" {
		t.Errorf("empty id: %s", got)
	}
}

func TestNormalizeWhatsAppNumber(t *testing.T) {
	for in, want := range map[string]string{
		"+44 7700 900123":  "447700900123",
		"0044-7700-900123": "447700900123",
		" 447700900123 ":   "447700900123",
	} {
		if got, ok := billing.NormalizeWhatsAppNumber(in); !ok || got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"12345", "1234567890123456", "not a number", ""} {
		if got, ok := billing.NormalizeWhatsAppNumber(in); ok {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}

func TestChannelsFrom(t *testing.T) {
	// Both buttons always render, so an unset channel falls back to a placeholder;
	// only details, which has no button, goes nil.
	got := billing.ChannelsFrom("", "  ", "")
	if got.Email != "pay@ronas.care" || got.WhatsApp != "447700900123" || got.Details != nil {
		t.Fatalf("%+v", got)
	}
	if got := billing.ChannelsFrom("pay-at-ronas", "", ""); got.Email != "pay@ronas.care" {
		t.Fatalf("malformed email: %+v", got)
	}
	got = billing.ChannelsFrom(" pay@ronas.care ", "+44 7700 900123", "IBAN DE00 0000")
	if got.Email != "pay@ronas.care" || got.WhatsApp != "447700900123" || got.Details == nil || *got.Details != "IBAN DE00 0000" {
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
	if got := billing.WhatsAppHref("447700900123", "Reference: RNS-P-9F3C1B"); got != "https://wa.me/447700900123?text=Reference%3A%20RNS-P-9F3C1B" {
		t.Errorf("wa.me: %s", got)
	}
}

func TestManualChannelsSet(t *testing.T) {
	for _, c := range []struct {
		email, whatsapp, details string
		want                     bool
	}{
		{"", "", "", false},
		{"not-an-email", "123", "   ", false},
		{"pay@example.test", "", "", true},
		{"", "+44 7700 900 456", "", true},
		{"", "", "IBAN DE00 0000", true},
	} {
		if got := billing.ManualChannelsSet(c.email, c.whatsapp, c.details); got != c.want {
			t.Errorf("%q %q %q: got %v", c.email, c.whatsapp, c.details, got)
		}
	}
}
