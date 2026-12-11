package email

import (
	"regexp"
	"time"
)

// Template names. A name is in the registry whether or not any product flow
// sends it. Product flows send only SessionReminder (cron), NewMessage (a
// care-team reply), and the support notice. The rest are rendered for the dev
// gallery and the render tests and are deliberately not wired to booking,
// payment, vetting, group, or account flows.
const (
	VerifyEmailName           = "verify-email"
	PasswordResetName         = "password-reset"
	PasswordChangedName       = "password-changed"
	NewDeviceSignInName       = "new-device-sign-in"
	TwoFactorEnabledName      = "two-factor-enabled"
	WelcomeName               = "welcome"
	MatchesReadyName          = "matches-ready"
	IntakeAbandonedName       = "intake-abandoned"
	BookingConfirmedName      = "booking-confirmed"
	BookingCancelledName      = "booking-cancelled"
	BookingRescheduledName    = "booking-rescheduled"
	SessionReminderName       = "session-reminder"
	SessionNoShowName         = "session-no-show"
	PaymentReceiptName        = "payment-receipt"
	PaymentFailedName         = "payment-failed"
	SubscriptionRenewingName  = "subscription-renewing"
	SubscriptionCancelledName = "subscription-cancelled"
	PayoutSentName            = "payout-sent"
	NewMessageName            = "new-message"
	BookingNewTherapistName   = "booking-new-therapist"
	ApplicationApprovedName   = "application-approved"
	ApplicationRejectedName   = "application-rejected"
	LicenceExpiringName       = "licence-expiring"
	GroupEnrolledName         = "group-enrolled"
	GroupSessionStartingName  = "group-session-starting"
	GroupWaitlistOpenName     = "group-waitlist-open"
)

// Names lists every template, in the order the gallery shows them.
func Names() []string {
	out := make([]string, len(fixtures))
	for i, f := range fixtures {
		out[i] = f.name
	}
	return out
}

// Fixture renders the named template with invented sample data and fixed
// timestamps, so a preview is the same on every load and two locales can be
// compared. The second result is false for an unknown name.
func Fixture(env Env, name string, l Locale) (Content, bool) {
	for _, f := range fixtures {
		if f.name == name {
			return f.build(env, l), true
		}
	}
	return Content{}, false
}

// The sample times are fixed. Every fixture is invented data.
var (
	sampleAt    = time.Date(2026, time.August, 4, 18, 30, 0, 0, time.UTC)
	sampleLater = time.Date(2026, time.August, 11, 15, 0, 0, 0, time.UTC)
	sampleZone  = "Asia/Dubai"
)

type fixture struct {
	name  string
	build func(env Env, l Locale) Content
}

var fixtures = []fixture{
	{VerifyEmailName, func(e Env, l Locale) Content {
		return VerifyEmail(l, VerifyEmailProps{URL: e.AppURL(l, "/verify?token=preview"), ExpiresMinutes: 60})
	}},
	{PasswordResetName, func(e Env, l Locale) Content {
		return PasswordReset(l, PasswordResetProps{URL: e.AppURL(l, "/reset?token=preview"), ExpiresMinutes: 30})
	}},
	{PasswordChangedName, func(e Env, l Locale) Content {
		return PasswordChanged(l, PasswordChangedProps{WhenLabel: FormatWhen(sampleAt, sampleZone, l), SupportURL: e.AppURL(l, "/support")})
	}},
	{NewDeviceSignInName, func(e Env, l Locale) Content {
		return NewDeviceSignIn(l, NewDeviceSignInProps{
			WhenLabel: FormatWhen(sampleAt, sampleZone, l), Device: pick(l == FA, "کروم روی مک‌او‌اس", "Chrome on macOS"),
			SecureURL: e.AppURL(l, "/security"),
		})
	}},
	{TwoFactorEnabledName, func(e Env, l Locale) Content {
		return TwoFactorEnabled(l, TwoFactorEnabledProps{RecoveryCode: "K7M4-92QD", SecurityURL: e.AppURL(l, "/security")})
	}},
	{WelcomeName, func(e Env, l Locale) Content {
		return Welcome(l, WelcomeProps{FirstName: pick(l == FA, "نازنین", "Nazanin"), StartURL: e.AppURL(l, "/onboarding")})
	}},
	{MatchesReadyName, func(e Env, l Locale) Content {
		return MatchesReady(l, MatchesReadyProps{Count: 3, MatchesURL: e.AppURL(l, "/matches")})
	}},
	{IntakeAbandonedName, func(e Env, l Locale) Content {
		return IntakeAbandoned(l, IntakeAbandonedProps{ResumeURL: e.AppURL(l, "/onboarding")})
	}},
	{BookingConfirmedName, func(e Env, l Locale) Content {
		return BookingConfirmed(l, BookingConfirmedProps{
			WhenLabel: FormatWhen(sampleAt, sampleZone, l), DurationLabel: pick(l == FA, "۵۰ دقیقه", "50 minutes"),
			SessionURL: e.AppURL(l, "/sessions/preview"), CalendarURL: e.AppURL(l, "/sessions/preview/calendar.ics"),
		})
	}},
	{BookingCancelledName, func(e Env, l Locale) Content {
		return BookingCancelled(l, BookingCancelledProps{
			WhenLabel: FormatWhen(sampleAt, sampleZone, l), By: "them",
			RefundNote: pick(l == FA,
				"مبلغ این جلسه به‌طور کامل به کارت شما بازمی‌گردد؛ بسته به بانک ۵ تا ۱۰ روز کاری زمان می‌برد.",
				"You'll be refunded in full — expect it back on your card within 5–10 working days."),
			RebookURL: e.AppURL(l, "/book"),
		})
	}},
	{BookingRescheduledName, func(e Env, l Locale) Content {
		return BookingRescheduled(l, BookingRescheduledProps{
			PreviousWhenLabel: FormatWhen(sampleAt, sampleZone, l), WhenLabel: FormatWhen(sampleLater, sampleZone, l),
			SessionURL: e.AppURL(l, "/sessions/preview"), CalendarURL: e.AppURL(l, "/sessions/preview/calendar.ics"),
		})
	}},
	{SessionReminderName, func(e Env, l Locale) Content {
		return SessionReminder(l, SessionReminderProps{
			WhenLabel: FormatWhen(sampleAt, sampleZone, l), Horizon: Horizon1h, SessionURL: e.AppURL(l, "/sessions/preview"),
		})
	}},
	{SessionNoShowName, func(e Env, l Locale) Content {
		return SessionNoShow(l, SessionNoShowProps{
			WhenLabel: FormatWhen(sampleAt, sampleZone, l),
			ChargeNote: pick(l == FA,
				"بر پایه‌ی قانون لغو دیرهنگام، نیمی از هزینه‌ی این جلسه محاسبه شد.",
				"Under the late-cancellation policy, half the session fee was charged."),
			RebookURL: e.AppURL(l, "/book"),
		})
	}},
	{PaymentReceiptName, func(e Env, l Locale) Content {
		return PaymentReceipt(l, PaymentReceiptProps{
			AmountMinor: 6500, Currency: "EUR", PaidOnLabel: FormatDay(sampleLater, sampleZone, l),
			DescriptionLabel: pick(l == FA, "یک جلسه‌ی درمان", "Therapy session"), InvoiceURL: e.AppURL(l, "/plans/invoices/preview"),
		})
	}},
	{PaymentFailedName, func(e Env, l Locale) Content {
		return PaymentFailed(l, PaymentFailedProps{
			AmountMinor: 6500, Currency: "EUR", RetryOnLabel: FormatDay(sampleLater, sampleZone, l), BillingURL: e.AppURL(l, "/plans"),
		})
	}},
	{SubscriptionRenewingName, func(e Env, l Locale) Content {
		return SubscriptionRenewing(l, SubscriptionRenewingProps{
			AmountMinor: 19900, Currency: "EUR", RenewsOnLabel: FormatDay(sampleLater, sampleZone, l),
			PlanLabel: pick(l == FA, "چهار جلسه در ماه", "Four sessions a month"), BillingURL: e.AppURL(l, "/plans"),
		})
	}},
	{SubscriptionCancelledName, func(e Env, l Locale) Content {
		return SubscriptionCancelled(l, SubscriptionCancelledProps{
			AccessUntilLabel: FormatDay(sampleLater, sampleZone, l), ResubscribeURL: e.AppURL(l, "/plans"),
		})
	}},
	{PayoutSentName, func(e Env, l Locale) Content {
		return PayoutSent(l, PayoutSentProps{
			AmountMinor: 48200, Currency: "EUR", SessionCount: 11, ArrivesByLabel: FormatDay(sampleLater, sampleZone, l),
			EarningsURL: e.AppURL(l, "/dashboard/earnings"),
		})
	}},
	{NewMessageName, func(e Env, l Locale) Content {
		return NewMessage(l, NewMessageProps{From: FromCareTeam, MessagesURL: e.AppURL(l, "/messages")})
	}},
	{BookingNewTherapistName, func(e Env, l Locale) Content {
		return BookingNewForTherapist(l, BookingNewForTherapistProps{
			WhenLabel: FormatWhen(sampleAt, sampleZone, l), DurationLabel: pick(l == FA, "۵۰ دقیقه", "50 minutes"),
			IsFirstSession: true, DashboardURL: e.AppURL(l, "/dashboard"),
		})
	}},
	{ApplicationApprovedName, func(e Env, l Locale) Content {
		return ApplicationApproved(l, ApplicationApprovedProps{OnboardingURL: e.AppURL(l, "/dashboard")})
	}},
	{ApplicationRejectedName, func(e Env, l Locale) Content {
		return ApplicationRejected(l, ApplicationRejectedProps{
			ReasonLabel:       pick(l == FA, "پروانه‌ی کار قابل راستی‌آزمایی نبود", "Licence could not be verified"),
			ReapplyAfterLabel: FormatDay(sampleLater, sampleZone, l), ContactURL: e.AppURL(l, "/support"),
		})
	}},
	{LicenceExpiringName, func(e Env, l Locale) Content {
		return LicenceExpiring(l, LicenceExpiringProps{
			ExpiresOnLabel: FormatDay(sampleLater, sampleZone, l), DaysLeft: 14, CredentialsURL: e.AppURL(l, "/dashboard/credentials"),
		})
	}},
	{GroupEnrolledName, func(e Env, l Locale) Content {
		return GroupEnrolled(l, GroupEnrolledProps{
			StartsWhenLabel: FormatWhen(sampleAt, sampleZone, l), CadenceLabel: pick(l == FA, "هفتگی، ۶ نشست", "Weekly, 6 sessions"),
			GroupURL: e.AppURL(l, "/groups/preview"),
		})
	}},
	{GroupSessionStartingName, func(e Env, l Locale) Content {
		return GroupSessionStarting(l, GroupSessionStartingProps{WhenLabel: FormatWhen(sampleAt, sampleZone, l), JoinURL: e.AppURL(l, "/groups/preview")})
	}},
	{GroupWaitlistOpenName, func(e Env, l Locale) Content {
		return GroupWaitlistOpen(l, GroupWaitlistOpenProps{
			ClaimByLabel: FormatDay(sampleAt, sampleZone, l), StartsWhenLabel: FormatWhen(sampleLater, sampleZone, l),
			ClaimURL: e.AppURL(l, "/groups/preview"),
		})
	}},
}

// SupportNoticeProps is the input to SupportNotice.
type SupportNoticeProps struct {
	ReportID      string
	Category      string
	CrisisFlagged bool
}

// Plain is a message with a subject and a text part only.
type Plain struct{ Subject, Text string }

var safeToken = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,64}$`)

// token returns v when it is an identifier, and "unknown" otherwise. A value
// with spaces or punctuation is dropped whole rather than cleaned, so no
// fragment of text survives.
func token(v string) string {
	if safeToken.MatchString(v) {
		return v
	}
	return "unknown"
}

// SupportNotice tells the support inbox a client report is waiting. It is
// content-free by design: a reference, the category, and the crisis flag, never
// the client's words, name, or email. Both fields must be
// identifiers (letters, digits, underscore, hyphen); anything else becomes
// "unknown", so a value that is not an identifier cannot carry text into the mail.
func SupportNotice(p SupportNoticeProps) Plain {
	id := token(p.ReportID)
	category := token(p.Category)
	subject := "[RONAS] New client report (" + category + ")"
	screen := "clear"
	if p.CrisisFlagged {
		subject += " — crisis flag"
		screen = "flagged"
	}
	return Plain{
		Subject: subject,
		Text: "A client filed a report.\n\nReference: " + id + "\nCategory: " + category + "\nCrisis screen: " + screen +
			"\n\nOpen the report in the admin tool to read it.",
	}
}

// SafetyNoticeProps is the input to SafetyNotice.
type SafetyNoticeProps struct {
	Reference string
	Source    string
	DueLabel  string
	QueueURL  string
}

// SafetyNotice tells staff a crisis screen opened a safety follow-up. Like
// SupportNotice it is content-free: a reference, where the flag came from, the
// due time, and the queue link. Reference and Source must be identifiers;
// anything else becomes "unknown".
func SafetyNotice(p SafetyNoticeProps) Plain {
	ref := token(p.Reference)
	source := token(p.Source)
	return Plain{
		Subject: "[RONAS] Safety follow-up " + ref + " — crisis flag",
		Text: "A crisis screen flagged a client " + source + ". A safety follow-up is open.\n\nReference: " + ref +
			"\nDue: " + p.DueLabel + "\n\nOpen the safety queue to claim it: " + p.QueueURL +
			"\n\nThis notice carries no client content.",
	}
}
