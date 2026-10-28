package email

import "fmt"

// Onboarding, session lifecycle, and message mail.
//
// Session mail is deliberately anonymous: no therapist name, no session type,
// no intake note. A booking email proves only that the reader has an
// appointment at a given time; everything identifying sits behind the link,
// past sign-in. Every WhenLabel arrives pre-formatted in the recipient's own
// zone and locale (see FormatWhen). Nothing here echoes an intake answer.

// WelcomeProps is the input to Welcome.
type WelcomeProps struct {
	FirstName string
	StartURL  string
}

// Welcome greets a new account.
func Welcome(l Locale, p WelcomeProps) Content {
	if l == FA {
		return Content{
			Subject: "به روناس خوش آمدید", Preheader: "حساب شما آماده است — از اینجا شروع کنید.",
			Blocks: []Block{
				h(p.FirstName + " عزیز، خوش آمدید"),
				para("روناس جایی است برای گفت‌وگو به زبان خودتان، با درمانگرانی که پیشینه‌ی شما را می‌شناسند و لازم نیست چیزی را برایشان ترجمه کنید."),
				para("سه گام تا نخستین جلسه: پرسش‌های کوتاه آشنایی، دیدن درمانگرهای پیشنهادی، و انتخاب زمانی که به وقت محلی خودتان مناسب است."),
				btn("ادامه‌ی ثبت‌نام", p.StartURL),
				divider(),
				note("هر جای این راه که سؤالی داشتید، همین ایمیل را پاسخ دهید."),
			},
		}
	}
	return Content{
		Subject: "Welcome to RONAS", Preheader: "Your account is ready — here's where to start.",
		Blocks: []Block{
			h("Welcome, " + p.FirstName),
			para("RONAS is a place to talk in your own language, with therapists who already know the context you're coming from — nothing to translate first."),
			para("Three steps to your first session: a short set of questions, a look at the therapists we suggest, and a time that works in your own timezone."),
			btn("Continue setting up", p.StartURL),
			divider(),
			note("If anything is unclear along the way, just reply to this email."),
		},
	}
}

// MatchesReadyProps is the input to MatchesReady.
type MatchesReadyProps struct {
	Count      int
	MatchesURL string
}

// MatchesReady says the match list is ready, without saying what it is based on.
func MatchesReady(l Locale, p MatchesReadyProps) Content {
	n := FormatNumber(p.Count, l)
	if l == FA {
		return Content{
			Subject: "درمانگرهای پیشنهادی شما آماده‌اند", Preheader: "فهرست کوتاهی که با پاسخ‌های شما جور است.",
			Blocks: []Block{
				h("پیشنهادهای شما آماده است"),
				para(fmt.Sprintf("بر پایه‌ی آنچه گفتید، %s درمانگر پیدا کردیم که پروانه‌ی کارشان در محل زندگی شما معتبر است و وقت آزاد دارند.", n)),
				para("پیش از رزرو می‌توانید معرفی هرکدام را بخوانید. اگر هیچ‌کدام مناسب نبود، می‌توانید پاسخ‌هایتان را ویرایش کنید و فهرست تازه بگیرید."),
				btn("دیدن درمانگرها", p.MatchesURL),
				note("این فهرست را برای شما نگه می‌داریم؛ عجله‌ای نیست."),
			},
		}
	}
	return Content{
		Subject: "Your therapist matches are ready", Preheader: "A short list based on what you told us.",
		Blocks: []Block{
			h("Your matches are ready"),
			para(fmt.Sprintf("Based on your answers, we found %s therapists who are licensed where you live and have availability.", n)),
			para("You can read each of their introductions before booking anything. If none of them feel right, edit your answers and we'll put together a new list."),
			btn("See your matches", p.MatchesURL),
			note("We'll keep this list for you — there's no rush."),
		},
	}
}

// IntakeAbandonedProps is the input to IntakeAbandoned.
type IntakeAbandonedProps struct{ ResumeURL string }

// IntakeAbandoned nudges once after an unfinished intake.
func IntakeAbandoned(l Locale, p IntakeAbandonedProps) Content {
	if l == FA {
		return Content{
			Subject: "هر وقت آماده بودید، ادامه دهید", Preheader: "پاسخ‌های نیمه‌تمام شما ذخیره شده است.",
			Blocks: []Block{
				h("از همان‌جا که ماندید"),
				para("ثبت‌نام شما نیمه‌تمام ماند. پاسخ‌هایتان ذخیره شده و هر وقت خواستید می‌توانید ادامه دهید — چند دقیقه بیشتر وقت نمی‌گیرد."),
				btn("ادامه‌ی پاسخ‌ها", p.ResumeURL),
				note("اگر پشیمان شده‌اید، کاری لازم نیست. این آخرین یادآوری ماست."),
			},
		}
	}
	return Content{
		Subject: "Pick up whenever you're ready", Preheader: "Your answers so far are saved.",
		Blocks: []Block{
			h("Right where you left off"),
			para("You started signing up but didn't finish. Your answers are saved, and you can carry on whenever you like — it only takes a few more minutes."),
			btn("Finish your answers", p.ResumeURL),
			note("If you've changed your mind, there's nothing to do. This is the only reminder we'll send."),
		},
	}
}

// BookingConfirmedProps is the input to BookingConfirmed.
type BookingConfirmedProps struct {
	WhenLabel     string
	DurationLabel string
	SessionURL    string
	// CalendarURL is an ICS download. Empty omits the button.
	CalendarURL string
}

// BookingConfirmed confirms a booked session.
func BookingConfirmed(l Locale, p BookingConfirmedProps) Content {
	fa := l == FA
	var blocks []Block
	if fa {
		blocks = []Block{
			h("جلسه شما ثبت شد"),
			para("زمان زیر به وقت محلی خودتان نوشته شده است."),
			details(Row{"زمان", p.WhenLabel}, Row{"مدت", p.DurationLabel}),
			para("چند دقیقه پیش از شروع، از همین پیوند وارد اتاق جلسه می‌شوید. به نصب هیچ برنامه‌ای نیاز نیست."),
			btn("صفحه‌ی جلسه", p.SessionURL),
		}
	} else {
		blocks = []Block{
			h("Your session is booked"),
			para("The time below is shown in your own timezone."),
			details(Row{"When", p.WhenLabel}, Row{"Length", p.DurationLabel}),
			para("Join from the same link a few minutes before it starts. There's nothing to install."),
			btn("View session", p.SessionURL),
		}
	}
	if p.CalendarURL != "" {
		blocks = append(blocks, quiet(pick(fa, "افزودن به تقویم", "Add to calendar"), p.CalendarURL))
	}
	blocks = append(blocks, divider(), note(pick(fa,
		"اگر برنامه‌تان عوض شد، تا ۲۴ ساعت پیش از جلسه می‌توانید بدون هزینه لغو یا جابه‌جا کنید.",
		"Plans change — you can cancel or move the session free of charge up to 24 hours beforehand.")))
	if fa {
		return Content{Subject: "جلسه شما ثبت شد", Preheader: "زمان جلسه: " + p.WhenLabel, Blocks: blocks}
	}
	return Content{Subject: "Your session is booked", Preheader: "Session time: " + p.WhenLabel, Blocks: blocks}
}

// BookingCancelledProps is the input to BookingCancelled.
type BookingCancelledProps struct {
	WhenLabel string
	// By is "you" when the recipient cancelled, "them" when the other party did.
	By string
	// RefundNote is a pre-formatted refund or credit outcome. Empty omits it.
	RefundNote string
	RebookURL  string
}

// BookingCancelled says a session was cancelled.
func BookingCancelled(l Locale, p BookingCancelledProps) Content {
	fa := l == FA
	var blocks []Block
	if fa {
		line := fmt.Sprintf("جلسه‌ی %s از سوی درمانگر لغو شد. بابت این تغییر متأسفیم.", p.WhenLabel)
		if p.By == "you" {
			line = fmt.Sprintf("جلسه‌ی %s به درخواست شما لغو شد و از تقویم هر دو طرف برداشته شد.", p.WhenLabel)
		}
		blocks = []Block{h("جلسه لغو شد"), para(line)}
	} else {
		line := fmt.Sprintf("Your session on %s was cancelled by your therapist. We're sorry for the change.", p.WhenLabel)
		if p.By == "you" {
			line = fmt.Sprintf("Your session on %s has been cancelled and removed from both calendars.", p.WhenLabel)
		}
		blocks = []Block{h("Session cancelled"), para(line)}
	}
	if p.RefundNote != "" {
		blocks = append(blocks, callout(p.RefundNote, "info"))
	}
	blocks = append(blocks,
		para(pick(fa,
			"هر وقت خواستید می‌توانید زمان تازه‌ای بردارید — پرونده و پیام‌های شما سر جای خودشان هستند.",
			"You can book another time whenever you're ready — your history and messages stay exactly where they are.")),
		btn(pick(fa, "رزرو زمان تازه", "Book another time"), p.RebookURL))
	if fa {
		return Content{Subject: "جلسه شما لغو شد", Preheader: fmt.Sprintf("جلسه‌ی %s دیگر برگزار نمی‌شود.", p.WhenLabel), Blocks: blocks}
	}
	return Content{Subject: "Your session was cancelled", Preheader: fmt.Sprintf("The %s session is no longer going ahead.", p.WhenLabel), Blocks: blocks}
}

// BookingRescheduledProps is the input to BookingRescheduled.
type BookingRescheduledProps struct {
	PreviousWhenLabel string
	WhenLabel         string
	SessionURL        string
	CalendarURL       string
}

// BookingRescheduled says a session moved.
func BookingRescheduled(l Locale, p BookingRescheduledProps) Content {
	fa := l == FA
	var blocks []Block
	if fa {
		blocks = []Block{
			h("زمان جلسه جابه‌جا شد"),
			details(Row{"زمان تازه", p.WhenLabel}, Row{"زمان پیشین", p.PreviousWhenLabel}),
			para("اگر این زمان را در تقویم خود ذخیره کرده بودید، نسخه‌ی تازه را دوباره اضافه کنید."),
			btn("صفحه‌ی جلسه", p.SessionURL),
		}
	} else {
		blocks = []Block{
			h("Your session has moved"),
			details(Row{"New time", p.WhenLabel}, Row{"Was", p.PreviousWhenLabel}),
			para("If you'd saved the old time to your calendar, add the new one so it doesn't sit there twice."),
			btn("View session", p.SessionURL),
		}
	}
	if p.CalendarURL != "" {
		blocks = append(blocks, quiet(pick(fa, "افزودن زمان تازه به تقویم", "Add new time to calendar"), p.CalendarURL))
	}
	if fa {
		return Content{Subject: "زمان جلسه شما تغییر کرد", Preheader: "زمان تازه: " + p.WhenLabel, Blocks: blocks}
	}
	return Content{Subject: "Your session time has changed", Preheader: "New time: " + p.WhenLabel, Blocks: blocks}
}

// Reminder horizons.
const (
	Horizon24h = "24h"
	Horizon1h  = "1h"
)

// SessionReminderProps is the input to SessionReminder.
type SessionReminderProps struct {
	WhenLabel  string
	Horizon    string // Horizon24h or Horizon1h
	SessionURL string
}

// SessionReminder is the reminder sent 24 hours and one hour before a session.
// It carries a time and a link, and nothing else.
func SessionReminder(l Locale, p SessionReminderProps) Content {
	soon := p.Horizon == Horizon1h
	if l == FA {
		return Content{
			Subject:   map[bool]string{true: "جلسه شما تا یک ساعت دیگر", false: "یادآوری جلسه روناس"}[soon],
			Preheader: "زمان جلسه: " + p.WhenLabel,
			Blocks: []Block{
				h(map[bool]string{true: "جلسه شما تا کمی دیگر", false: "یادآوری جلسه فردا"}[soon]),
				para(fmt.Sprintf("جلسه‌ی شما در %s برگزار می‌شود.", p.WhenLabel)),
				btn(map[bool]string{true: "ورود به جلسه", false: "صفحه‌ی جلسه"}[soon], p.SessionURL),
			},
		}
	}
	return Content{
		Subject:   map[bool]string{true: "Your session starts in an hour", false: "RONAS session reminder"}[soon],
		Preheader: "Session time: " + p.WhenLabel,
		Blocks: []Block{
			h(map[bool]string{true: "Your session starts soon", false: "A reminder about tomorrow"}[soon]),
			para(fmt.Sprintf("Your session is at %s.", p.WhenLabel)),
			btn(map[bool]string{true: "Join session", false: "View session"}[soon], p.SessionURL),
		},
	}
}

// SessionNoShowProps is the input to SessionNoShow.
type SessionNoShowProps struct {
	WhenLabel  string
	ChargeNote string
	RebookURL  string
}

// SessionNoShow says a session was missed.
func SessionNoShow(l Locale, p SessionNoShowProps) Content {
	fa := l == FA
	var blocks []Block
	if fa {
		blocks = []Block{
			h("جلسه‌ی دیروز برگزار نشد"),
			para(fmt.Sprintf("جلسه‌ی %s بدون حضور شما به پایان رسید. هر دلیلی داشته، اشکالی ندارد — هر وقت آماده بودید برمی‌گردیم سر کار.", p.WhenLabel)),
		}
	} else {
		blocks = []Block{
			h("We missed you"),
			para(fmt.Sprintf("Your %s session finished without you. Whatever got in the way, that's alright — we can pick things up whenever you're ready.", p.WhenLabel)),
		}
	}
	if p.ChargeNote != "" {
		blocks = append(blocks, callout(p.ChargeNote, "warn"))
	}
	blocks = append(blocks, btn(pick(fa, "رزرو زمان تازه", "Book another time"), p.RebookURL))
	if fa {
		return Content{Subject: "جلسه‌ی شما برگزار نشد", Preheader: "هر وقت خواستید زمان تازه‌ای بردارید.", Blocks: blocks}
	}
	return Content{Subject: "You missed your session", Preheader: "Book another time whenever you're ready.", Blocks: blocks}
}

// Senders of a new-message notice.
const (
	FromCareTeam = "care-team"
	FromClient   = "client"
)

// NewMessageProps is the input to NewMessage. There is no field for the
// message: the body is never included, not even a preview. Thread content is
// encrypted at rest and reading it needs an audited access, which an email
// would route around. The notice says only that something is waiting.
type NewMessageProps struct {
	// From is a role, never a name: FromCareTeam or FromClient.
	From        string
	MessagesURL string
}

// NewMessage tells a reader a message is waiting.
func NewMessage(l Locale, p NewMessageProps) Content {
	if l == FA {
		sender := "یکی از مراجعان"
		if p.From == FromCareTeam {
			sender = "تیم درمان شما"
		}
		return Content{
			Subject: "پیام تازه‌ای در روناس دارید", Preheader: "برای خواندن پیام وارد حساب خود شوید.",
			Blocks: []Block{
				h("پیام تازه‌ای دارید"),
				para(sender + " برای شما پیام گذاشته است. متن پیام‌ها رمزنگاری‌شده‌اند و تنها درون روناس خوانده می‌شوند — در ایمیل چیزی از آن نمی‌آید."),
				btn("خواندن پیام", p.MessagesURL),
				divider(),
				note("پیام‌ها برای همراهی میان جلسه‌ها هستند، نه برای وضعیت‌های فوری. اگر جانتان یا جان کسی در خطر است، با اورژانس محلی تماس بگیرید."),
			},
		}
	}
	sender := "a client"
	if p.From == FromCareTeam {
		sender = "your care team"
	}
	return Content{
		Subject: "You have a new message on RONAS", Preheader: "Sign in to read it.",
		Blocks: []Block{
			h("You have a new message"),
			para(sender + " has left you a message. Messages are encrypted and only readable inside RONAS — none of the content travels by email."),
			btn("Read message", p.MessagesURL),
			divider(),
			note("Messages are for support between sessions, not emergencies. If you or someone else is in danger, contact your local emergency number."),
		},
	}
}

func pick(fa bool, faText, enText string) string {
	if fa {
		return faText
	}
	return enText
}
