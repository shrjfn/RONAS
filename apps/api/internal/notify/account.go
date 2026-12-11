package notify

import (
	"context"

	"github.com/ronas/api/internal/email"
)

// AccountLink is a one-time account link: where to send it, the locale, the
// link itself, and how long it lasts. The link carries its token in the URL
// fragment, so it never reaches a server log.
type AccountLink struct {
	Email string
	// Locale is fa or en.
	Locale         string
	URL            string
	ExpiresMinutes int
}

// SendPasswordReset emails the password-reset link.
func (s Sender) SendPasswordReset(ctx context.Context, n AccountLink) error {
	l := email.ParseLocale(n.Locale)
	mail := email.Render(s.Env, email.PasswordReset(l, email.PasswordResetProps{URL: n.URL, ExpiresMinutes: n.ExpiresMinutes}), l)
	return s.sendEmail(ctx, Mail{To: n.Email, Subject: mail.Subject, Text: mail.Text, HTML: mail.HTML})
}

// SendVerifyEmail emails the address-confirmation link.
func (s Sender) SendVerifyEmail(ctx context.Context, n AccountLink) error {
	l := email.ParseLocale(n.Locale)
	mail := email.Render(s.Env, email.VerifyEmail(l, email.VerifyEmailProps{URL: n.URL, ExpiresMinutes: n.ExpiresMinutes}), l)
	return s.sendEmail(ctx, Mail{To: n.Email, Subject: mail.Subject, Text: mail.Text, HTML: mail.HTML})
}
