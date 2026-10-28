// Package notify is the outbound seam for notices. A Notifier is handed
// references only: never a message body, a report subject, or any text a
// client wrote. The payload types below have no field that could carry one, so
// a caller cannot pass such text through by accident.
//
// Sender is the real implementation behind Resend and Twilio. With no provider
// configured every send is a no-op that returns nil, which the caller treats as
// success.
package notify

import (
	"context"
	"time"
)

// ClientReply tells a client a care-team reply is waiting. It carries where to
// send the notice and a link, and no part of the reply.
type ClientReply struct {
	Email string
	// Phone is empty when none is on file. It is E.164 when set.
	Phone string
	// Locale is fa or en.
	Locale string
	// MessagesURL is the localized messages page.
	MessagesURL string
}

// ReportFiled tells the care team a report is waiting. It is a reference, the
// category, and the crisis flag.
type ReportFiled struct {
	ReportID      string
	Category      string
	CrisisFlagged bool
}

// SessionReminder is the 24h or 1h reminder. It carries where to send it, the
// start time and the recipient's zone (so the label reads in their own time),
// and a link. It has no name, no therapist, and no session type.
type SessionReminder struct {
	Email string
	// Phone is empty when none is on file. It is E.164 when set.
	Phone string
	// Locale is fa or en.
	Locale   string
	StartsAt time.Time
	// Timezone is an IANA zone name, the recipient's own.
	Timezone string
	// Horizon is "24h" or "1h".
	Horizon string
	// SessionURL is the localized session page.
	SessionURL string
}

// Notifier sends notices. An implementation with no provider configured does
// nothing and returns nil, which the caller treats as success. Callers send
// outside the request path and ignore the error.
type Notifier interface {
	NotifyClientReply(ctx context.Context, n ClientReply) error
	NotifyReportFiled(ctx context.Context, n ReportFiled) error
	NotifySessionReminder(ctx context.Context, n SessionReminder) error
}

// Noop is the notifier with no provider behind it.
type Noop struct{}

// NotifyClientReply does nothing.
func (Noop) NotifyClientReply(context.Context, ClientReply) error { return nil }

// NotifyReportFiled does nothing.
func (Noop) NotifyReportFiled(context.Context, ReportFiled) error { return nil }

// NotifySessionReminder does nothing.
func (Noop) NotifySessionReminder(context.Context, SessionReminder) error { return nil }
