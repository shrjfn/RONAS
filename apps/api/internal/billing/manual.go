package billing

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// Manual (off-platform) payment: a bank transfer arranged over email or
// WhatsApp. Everything here is string work. Nothing in this flow marks a
// booking paid; a person reconciles the transfer, so the reference is only a
// label the client quotes back.
//
// Privacy: the prefilled messages carry a reference and an amount, never a
// therapist name, a session time, or anything from the client's record.

// ManualKind names what a manual payment is for.
type ManualKind string

// Manual payment kinds.
const (
	ManualSession ManualKind = "session"
	ManualPackage ManualKind = "package"
	ManualPlan    ManualKind = "plan"
	ManualGeneral ManualKind = "general"
)

var manualPrefix = map[ManualKind]string{
	ManualSession: "S",
	ManualPackage: "PK",
	ManualPlan:    "P",
	ManualGeneral: "G",
}

const referenceLength = 6

var manualEmail = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// PaymentReference is a short, human-quotable label derived from a record id.
// It is stable across calls and needs no column. It is not a credential.
func PaymentReference(kind ManualKind, id string) string {
	var b strings.Builder
	for _, r := range id {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	body := b.String()
	if len(body) > referenceLength {
		body = body[:referenceLength]
	}
	body += strings.Repeat("0", referenceLength-len(body))
	return "RNS-" + manualPrefix[kind] + "-" + body
}

// NormalizeWhatsAppNumber returns bare digits for a wa.me link. A "+" or "00"
// prefix is accepted. Anything outside E.164 length is rejected, not guessed at.
func NormalizeWhatsAppNumber(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "+") {
		trimmed = trimmed[1:]
	} else {
		trimmed = strings.TrimPrefix(trimmed, "00")
	}
	var digits strings.Builder
	for _, r := range trimmed {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	if digits.Len() < 8 || digits.Len() > 15 {
		return "", false
	}
	return digits.String(), true
}

// Placeholders, used when a channel is unset or malformed. The number is in the
// reserved 07700 900xxx range, which is never assigned, so a mis-set deploy
// shows an invalid-number screen instead of messaging a stranger.
const (
	FallbackManualEmail    = "pay@ronas.care"
	FallbackManualWhatsApp = "447700900123"
)

// ManualChannels is how a client reaches the team to pay by transfer.
type ManualChannels struct {
	Email    string  `json:"email"`
	WhatsApp string  `json:"whatsapp"`
	Details  *string `json:"details"`
}

// ChannelsFrom degrades unset or malformed contact channels to the
// placeholders. details is free text with no button, so it degrades to nil.
func ChannelsFrom(email, whatsapp, details string) ManualChannels {
	out := ManualChannels{Email: FallbackManualEmail, WhatsApp: FallbackManualWhatsApp}
	if addr := strings.TrimSpace(email); manualEmail.MatchString(addr) {
		out.Email = addr
	}
	if digits, ok := NormalizeWhatsAppNumber(whatsapp); ok {
		out.WhatsApp = digits
	}
	if d := strings.TrimSpace(details); d != "" {
		out.Details = &d
	}
	return out
}

// ManualChannels reads the effective channels: settings first, then the environment.
func (s *Store) ManualChannels(ctx context.Context) (ManualChannels, error) {
	email, err := s.Text(ctx, KeyManualEmail)
	if err != nil {
		return ManualChannels{}, err
	}
	whatsapp, err := s.Text(ctx, KeyManualWhatsApp)
	if err != nil {
		return ManualChannels{}, err
	}
	details, err := s.Text(ctx, KeyManualDetails)
	if err != nil {
		return ManualChannels{}, err
	}
	return ChannelsFrom(email, whatsapp, details), nil
}

// ManualConfigured reports whether a client could really pay by transfer: a
// valid contact email or WhatsApp number, or bank details, is set in settings
// or the environment. The placeholders do not count. A read error is false,
// so the gateway stays hidden rather than sending a client nowhere.
func (s *Store) ManualConfigured(ctx context.Context) bool {
	email, err := s.Text(ctx, KeyManualEmail)
	if err != nil {
		return false
	}
	whatsapp, err := s.Text(ctx, KeyManualWhatsApp)
	if err != nil {
		return false
	}
	details, err := s.Text(ctx, KeyManualDetails)
	if err != nil {
		return false
	}
	return ManualChannelsSet(email, whatsapp, details)
}

// ManualChannelsSet reports whether any real manual-payment channel is set.
func ManualChannelsSet(email, whatsapp, details string) bool {
	if manualEmail.MatchString(strings.TrimSpace(email)) {
		return true
	}
	if _, ok := NormalizeWhatsAppNumber(whatsapp); ok {
		return true
	}
	return strings.TrimSpace(details) != ""
}

// MailtoHref builds a mailto link with a prefilled subject and body. Spaces are
// %20, not +, which mail clients would show literally.
func MailtoHref(email, subject, body string) string {
	return "mailto:" + email + "?subject=" + escapeComponent(subject) + "&body=" + escapeComponent(body)
}

// WhatsAppHref builds a wa.me draft. The client still presses send.
func WhatsAppHref(phone, text string) string {
	return "https://wa.me/" + phone + "?text=" + escapeComponent(text)
}

func escapeComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}
