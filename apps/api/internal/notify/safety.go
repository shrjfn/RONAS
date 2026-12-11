package notify

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ronas/api/internal/email"
)

// SafetyFlag tells staff a crisis screen opened a safety follow-up. It is a
// reference, where the flag came from, and the due time: no client, no text.
type SafetyFlag struct {
	Reference string
	// Source is intake, message, or report.
	Source string
	DueAt  time.Time
	// QueueURL is the admin safety queue.
	QueueURL string
}

// NotifySafetyFlag emails SafetyEmail (or SupportEmail when it is empty) and
// texts SafetyPhone when set. With neither address nor phone it does nothing.
func (s Sender) NotifySafetyFlag(ctx context.Context, n SafetyFlag) error {
	notice := email.SafetyNotice(email.SafetyNoticeProps{
		Reference: n.Reference, Source: n.Source,
		DueLabel: n.DueAt.UTC().Format("2006-01-02 15:04 UTC"), QueueURL: n.QueueURL,
	})
	to := strings.TrimSpace(s.SafetyEmail)
	if to == "" {
		to = strings.TrimSpace(s.SupportEmail)
	}
	var errs []error
	if to != "" {
		errs = append(errs, s.sendEmail(ctx, Mail{To: to, Subject: notice.Subject, Text: notice.Text}))
	}
	errs = append(errs, s.sendSMS(ctx, s.SafetyPhone, notice.Subject+": "+n.QueueURL))
	return errors.Join(errs...)
}
