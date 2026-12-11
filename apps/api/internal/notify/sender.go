package notify

import (
	"context"
	"errors"
	"strings"

	"github.com/ronas/api/internal/email"
)

// Sender is the Notifier behind Resend and Twilio. Either transport may be nil,
// or configured with empty credentials, and then that channel does nothing.
//
// Every message is built from a template that takes times and links only, so
// no health content, message excerpt, or client text can reach a provider.
type Sender struct {
	Email EmailSender
	SMS   SMSSender
	// Env supplies the public origin for links in the mail.
	Env email.Env
	// SupportEmail receives the content-free report notice. Empty sends none.
	SupportEmail string
	// SafetyEmail receives the safety follow-up alert; empty falls back to
	// SupportEmail. SafetyPhone (E.164) also gets a text when set.
	SafetyEmail string
	SafetyPhone string
}

// replyNotificationBody is the SMS line for a care-team reply, from the web
// app's Messaging.replyNotificationBody. The link follows it.
var replyNotificationBody = map[email.Locale]string{
	email.EN: "Our care team replied to you. Sign in to read the message:",
	email.FA: "تیم مراقبت ما به شما پاسخ داد. برای خواندن پیام وارد شوید:",
}

// NotifyClientReply emails the new-message notice and texts a one-line nudge
// when a phone is on file. Both are attempted; the errors are joined.
func (s Sender) NotifyClientReply(ctx context.Context, n ClientReply) error {
	l := email.ParseLocale(n.Locale)
	mail := email.Render(s.Env, email.NewMessage(l, email.NewMessageProps{From: email.FromCareTeam, MessagesURL: n.MessagesURL}), l)
	errs := []error{s.sendEmail(ctx, Mail{To: n.Email, Subject: mail.Subject, Text: mail.Text, HTML: mail.HTML})}
	errs = append(errs, s.sendSMS(ctx, n.Phone, replyNotificationBody[l]+" "+n.MessagesURL))
	return errors.Join(errs...)
}

// NotifyReportFiled emails the support inbox a reference, the category, and the
// crisis flag. With no SupportEmail it does nothing.
func (s Sender) NotifyReportFiled(ctx context.Context, n ReportFiled) error {
	to := strings.TrimSpace(s.SupportEmail)
	if to == "" {
		return nil
	}
	notice := email.SupportNotice(email.SupportNoticeProps{ReportID: n.ReportID, Category: n.Category, CrisisFlagged: n.CrisisFlagged})
	return s.sendEmail(ctx, Mail{To: to, Subject: notice.Subject, Text: notice.Text})
}

// NotifySessionReminder emails the session-reminder and texts a single line
// when a phone is on file: the subject, then the link.
func (s Sender) NotifySessionReminder(ctx context.Context, n SessionReminder) error {
	l := email.ParseLocale(n.Locale)
	content := email.SessionReminder(l, email.SessionReminderProps{
		WhenLabel:  email.FormatWhen(n.StartsAt, n.Timezone, l),
		Horizon:    n.Horizon,
		SessionURL: n.SessionURL,
	})
	mail := email.Render(s.Env, content, l)
	errs := []error{s.sendEmail(ctx, Mail{To: n.Email, Subject: mail.Subject, Text: mail.Text, HTML: mail.HTML})}
	// SMS stays a single line; the rendered text part is built for email.
	errs = append(errs, s.sendSMS(ctx, n.Phone, mail.Subject+": "+n.SessionURL))
	return errors.Join(errs...)
}

func (s Sender) sendEmail(ctx context.Context, m Mail) error {
	if s.Email == nil || strings.TrimSpace(m.To) == "" {
		return nil
	}
	return s.Email.SendEmail(ctx, m)
}

func (s Sender) sendSMS(ctx context.Context, to, body string) error {
	if s.SMS == nil || strings.TrimSpace(to) == "" {
		return nil
	}
	return s.SMS.SendSMS(ctx, to, body)
}
