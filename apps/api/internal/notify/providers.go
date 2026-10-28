package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Mail is one outgoing email. HTML is optional; Text is always sent.
type Mail struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

// EmailSender delivers an email.
type EmailSender interface {
	SendEmail(ctx context.Context, m Mail) error
}

// SMSSender delivers a text message.
type SMSSender interface {
	SendSMS(ctx context.Context, to, body string) error
}

const (
	defaultResendBase = "https://api.resend.com"
	defaultTwilioBase = "https://api.twilio.com"
	defaultFrom       = "RONAS <no-reply@ronas.com>"
	providerTimeout   = 15 * time.Second
)

// Resend sends mail through the Resend REST API. An empty APIKey makes SendEmail
// a no-op that returns nil.
type Resend struct {
	APIKey string
	// From is the sender address. Empty means RONAS <no-reply@ronas.com>.
	From string
	// BaseURL replaces the API origin. Tests only.
	BaseURL string
	// HTTP replaces the client. Nil means a client with a timeout.
	HTTP *http.Client
}

// SendEmail posts one message. An error carries the HTTP status only: a
// provider response can echo the recipient or the body.
func (r Resend) SendEmail(ctx context.Context, m Mail) error {
	if r.APIKey == "" {
		return nil
	}
	from := strings.TrimSpace(r.From)
	if from == "" {
		from = defaultFrom
	}
	payload := map[string]any{"from": from, "to": []string{m.To}, "subject": m.Subject, "text": m.Text}
	if m.HTML != "" {
		payload["html"] = m.HTML
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseOr(r.BaseURL, defaultResendBase)+"/emails", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")
	return do(client(r.HTTP), req, "resend")
}

// Twilio sends SMS through the Twilio REST API. With any of the three values
// empty, SendSMS is a no-op that returns nil.
type Twilio struct {
	AccountSID string
	AuthToken  string
	// From is the sender number.
	From string
	// BaseURL replaces the API origin. Tests only.
	BaseURL string
	// HTTP replaces the client. Nil means a client with a timeout.
	HTTP *http.Client
}

// SendSMS posts one message. An error carries the HTTP status only.
func (t Twilio) SendSMS(ctx context.Context, to, body string) error {
	if t.AccountSID == "" || t.AuthToken == "" || t.From == "" {
		return nil
	}
	form := url.Values{"To": {to}, "From": {t.From}, "Body": {body}}
	endpoint := fmt.Sprintf("%s/2010-04-01/Accounts/%s/Messages.json", baseOr(t.BaseURL, defaultTwilioBase), url.PathEscape(t.AccountSID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(t.AccountSID, t.AuthToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return do(client(t.HTTP), req, "twilio")
}

func baseOr(v, fallback string) string {
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	if v == "" {
		return fallback
	}
	return v
}

func client(c *http.Client) *http.Client {
	if c != nil {
		return c
	}
	return &http.Client{Timeout: providerTimeout}
}

func do(c *http.Client, req *http.Request, name string) error {
	res, err := c.Do(req)
	if err != nil {
		// A transport error can embed the URL; the provider name is enough.
		return fmt.Errorf("%s: request failed", name)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("%s: status %d", name, res.StatusCode)
	}
	return nil
}
