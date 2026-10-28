// Package logging builds a slog logger that strips health data and secrets.
package logging

import (
	"context"
	"io"
	"log/slog"
	"sort"
	"strings"
)

const redacted = "[redacted]"

// sensitiveKeys are attribute names that must never keep their values.
// Comparison ignores case, underscores, and hyphens.
var sensitiveKeys = map[string]struct{}{
	"intake":            {},
	"intakenote":        {},
	"mood":              {},
	"moodnote":          {},
	"goal":              {},
	"goaltitle":         {},
	"message":           {},
	"messagebody":       {},
	"body":              {},
	"report":            {},
	"reportsubject":     {},
	"reportbody":        {},
	"subject":           {},
	"concern":           {},
	"concerns":          {},
	"specialty":         {},
	"specialties":       {},
	"license":           {},
	"licensenumber":     {},
	"gift":              {},
	"giftcode":          {},
	"email":             {},
	"phone":             {},
	"name":              {},
	"ip":                {},
	"clientip":          {},
	"encryptionkey":     {},
	"dataencryptionkey": {},
	"jwt":               {},
	"token":             {},
	"accesstoken":       {},
	"refreshtoken":      {},
	"oauth":             {},
	"oauthtoken":        {},
	"secret":            {},
	"password":          {},
	"passwordhash":      {},
	"totp":              {},
	"totpsecret":        {},
	"stripe":            {},
	"paypal":            {},
	"anthropic":         {},
	"payload":           {},
	"databaseurl":       {},
	"authorization":     {},
	"cookie":            {},
	"note":              {},
	"notes":             {},
}

// New returns a JSON slog logger. secrets are literals scrubbed from every
// message and string attribute. Values shorter than 8 characters are ignored
// so a short token cannot blank the log. Sensitive attribute names are always
// replaced, even when the value was not registered as a secret.
func New(w io.Writer, secrets ...string) *slog.Logger {
	base := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo})
	return slog.New(&handler{next: base, secrets: normalizeSecrets(secrets)})
}

// RedactString replaces each secret with [redacted]. Longer secrets are
// applied first so a password inside a database URL is not left behind.
func RedactString(s string, secrets []string) string {
	for _, secret := range normalizeSecrets(secrets) {
		s = strings.ReplaceAll(s, secret, redacted)
	}
	return s
}

type handler struct {
	next    slog.Handler
	secrets []string
}

func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *handler) Handle(ctx context.Context, r slog.Record) error {
	nr := slog.NewRecord(r.Time, r.Level, RedactString(r.Message, h.secrets), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		nr.AddAttrs(redactAttr(a, h.secrets))
		return true
	})
	return h.next.Handle(ctx, nr)
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	redacted := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		redacted[i] = redactAttr(a, h.secrets)
	}
	return &handler{next: h.next.WithAttrs(redacted), secrets: h.secrets}
}

func (h *handler) WithGroup(name string) slog.Handler {
	return &handler{next: h.next.WithGroup(name), secrets: h.secrets}
}

func redactAttr(a slog.Attr, secrets []string) slog.Attr {
	if isSensitive(a.Key) {
		return slog.String(a.Key, redacted)
	}
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return slog.String(a.Key, RedactString(v.String(), secrets))
	case slog.KindGroup:
		group := v.Group()
		redacted := make([]slog.Attr, len(group))
		for i, child := range group {
			redacted[i] = redactAttr(child, secrets)
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(redacted...)}
	default:
		return slog.Attr{Key: a.Key, Value: v}
	}
}

func isSensitive(key string) bool {
	_, ok := sensitiveKeys[normalizeKey(key)]
	return ok
}

func normalizeKey(key string) string {
	key = strings.ToLower(key)
	key = strings.ReplaceAll(key, "_", "")
	key = strings.ReplaceAll(key, "-", "")
	return key
}

func normalizeSecrets(secrets []string) []string {
	seen := make(map[string]struct{}, len(secrets))
	out := make([]string, 0, len(secrets))
	for _, secret := range secrets {
		if len(secret) < 8 {
			continue
		}
		if _, ok := seen[secret]; ok {
			continue
		}
		seen[secret] = struct{}{}
		out = append(out, secret)
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}
