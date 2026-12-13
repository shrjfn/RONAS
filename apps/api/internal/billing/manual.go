package billing

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// Manual (off-platform) payment: a bank transfer. The app shows the bank
// details and the reference to quote (audit F-23); email is there for
// questions. Everything here is string work. Nothing in this flow marks a
// booking paid; a person reconciles the transfer, so the reference is only a
// label the client quotes back.
//
// Privacy: the prefilled email carries a reference and an amount, never a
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

// referenceLength is 10 hex characters of the record id (about 10^12
// values), so references do not collide at any realistic volume. It was 6,
// which collides after a few thousand bookings; an old 6-character reference
// is still the start of the new one, so staff can match either.
const referenceLength = 10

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

// FallbackManualEmail is used when the contact email is unset or malformed.
const FallbackManualEmail = "pay@ronas.care"

// ManualChannels is how a client reaches the team to pay by transfer.
type ManualChannels struct {
	Email   string  `json:"email"`
	Details *string `json:"details"`
}

// ChannelsFrom degrades an unset or malformed email to the placeholder.
// details is free text shown as is, so unset it is nil.
func ChannelsFrom(email, details string) ManualChannels {
	out := ManualChannels{Email: FallbackManualEmail}
	if addr := strings.TrimSpace(email); manualEmail.MatchString(addr) {
		out.Email = addr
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
	details, err := s.Text(ctx, KeyManualDetails)
	if err != nil {
		return ManualChannels{}, err
	}
	return ChannelsFrom(email, details), nil
}

// ManualConfigured reports whether a client could really pay by transfer: a
// valid contact email or bank details are set in settings
// or the environment. The placeholders do not count. A read error is false,
// so the gateway stays hidden rather than sending a client nowhere.
func (s *Store) ManualConfigured(ctx context.Context) bool {
	email, err := s.Text(ctx, KeyManualEmail)
	if err != nil {
		return false
	}
	details, err := s.Text(ctx, KeyManualDetails)
	if err != nil {
		return false
	}
	return ManualChannelsSet(email, details)
}

// ManualChannelsSet reports whether any real manual-payment channel is set.
func ManualChannelsSet(email, details string) bool {
	if manualEmail.MatchString(strings.TrimSpace(email)) {
		return true
	}
	return strings.TrimSpace(details) != ""
}

// MailtoHref builds a mailto link with a prefilled subject and body. Spaces are
// %20, not +, which mail clients would show literally.
func MailtoHref(email, subject, body string) string {
	return "mailto:" + email + "?subject=" + escapeComponent(subject) + "&body=" + escapeComponent(body)
}

func escapeComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}
