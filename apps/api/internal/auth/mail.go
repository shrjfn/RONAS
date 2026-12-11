package auth

import (
	"context"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/ronas/api/internal/notify"
)

// AccountMailer sends the one-time account links. notify.Sender implements it;
// with no provider configured every send is a no-op.
type AccountMailer interface {
	SendPasswordReset(ctx context.Context, n notify.AccountLink) error
	SendVerifyEmail(ctx context.Context, n notify.AccountLink) error
}

// mailTimeout bounds one send. Sends run after the response, so a slow
// provider never delays the answer or reveals whether an address exists.
const mailTimeout = 30 * time.Second

// SetMailer wires the mail transport and the public web origin the links point
// at. Without it (or with an empty origin) no account mail is sent.
func (s *Service) SetMailer(m AccountMailer, baseURL string) {
	s.mailer = m
	s.baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
}

// accountLink builds {origin}/{locale}/{page}#token={raw}. The token rides in
// the fragment, which browsers never send to a server.
func (s *Service) accountLink(locale, page, raw string) string {
	return s.baseURL + "/" + mailLocale(locale) + "/" + page + "#token=" + url.QueryEscape(raw)
}

func mailLocale(locale string) string {
	if strings.TrimSpace(locale) == "en" {
		return "en"
	}
	return "fa"
}

// dispatchMail runs send outside the request. Tests replace s.dispatch to
// run it in line.
func (s *Service) dispatchMail(send func(ctx context.Context, m AccountMailer) error) {
	if s.mailer == nil || s.baseURL == "" {
		return
	}
	m := s.mailer
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
		defer cancel()
		if err := send(ctx, m); err != nil && s.log != nil {
			s.log.Error("auth", slog.String("code", "account_mail_failed"))
		}
	}
	if s.dispatch != nil {
		s.dispatch(run)
		return
	}
	go run()
}

func (s *Service) sendPasswordReset(to, locale, raw string) {
	link := notify.AccountLink{Email: to, Locale: mailLocale(locale), URL: s.accountLink(locale, "reset-password", raw), ExpiresMinutes: int(resetTTL / time.Minute)}
	s.dispatchMail(func(ctx context.Context, m AccountMailer) error { return m.SendPasswordReset(ctx, link) })
}

func (s *Service) sendVerifyEmail(to, locale, raw string) {
	link := notify.AccountLink{Email: to, Locale: mailLocale(locale), URL: s.accountLink(locale, "verify-email", raw), ExpiresMinutes: int(emailTTL / time.Minute)}
	s.dispatchMail(func(ctx context.Context, m AccountMailer) error { return m.SendVerifyEmail(ctx, link) })
}
