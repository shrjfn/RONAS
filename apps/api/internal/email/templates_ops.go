package email

import "fmt"

// Therapist operations and group mail.
//
// A client is never named or numbered in therapist mail: "X booked a session
// with you" identifies X as someone in therapy to anyone who sees the
// therapist's screen. Group titles are optional and omitted by default, since
// a title in a subject line can disclose the reader's situation. None of these
// is sent by a product flow yet; see Names.

// BookingNewForTherapistProps is the input to BookingNewForTherapist.
type BookingNewForTherapistProps struct {
	WhenLabel     string
	DurationLabel string
	// IsFirstSession flags an intake to prepare for, without saying who.
	IsFirstSession bool
	DashboardURL   string
}

// BookingNewForTherapist tells a therapist a slot was booked.
func BookingNewForTherapist(l Locale, p BookingNewForTherapistProps) Content {
	fa := l == FA
	var blocks []Block
	if fa {
		blocks = []Block{h("جلسه‌ی تازه‌ای در تقویم شما"), details(Row{"زمان", p.WhenLabel}, Row{"مدت", p.DurationLabel})}
	} else {
		blocks = []Block{h("A new session on your calendar"), details(Row{"When", p.WhenLabel}, Row{"Length", p.DurationLabel})}
	}
	if p.IsFirstSession {
		blocks = append(blocks, callout(pick(fa,
			"این نخستین جلسه‌ی این مراجع است؛ پرسش‌نامه‌ی آشنایی در داشبورد آماده است.",
			"This is a first session — the intake summary is waiting in your dashboard."), "info"))
	}
	blocks = append(blocks, btn(pick(fa, "دیدن در داشبورد", "Open dashboard"), p.DashboardURL))
	if fa {
		return Content{Subject: "جلسه‌ی تازه‌ای رزرو شد", Preheader: "زمان: " + p.WhenLabel, Blocks: blocks}
	}
	return Content{Subject: "New session booked", Preheader: "When: " + p.WhenLabel, Blocks: blocks}
}

// ApplicationApprovedProps is the input to ApplicationApproved.
type ApplicationApprovedProps struct{ OnboardingURL string }

// ApplicationApproved is the vetting outcome: approved.
func ApplicationApproved(l Locale, p ApplicationApprovedProps) Content {
	if l == FA {
		return Content{
			Subject: "درخواست شما پذیرفته شد", Preheader: "پروفایل و تقویم خود را کامل کنید تا مراجعان را ببینید.",
			Blocks: []Block{
				h("به روناس خوش آمدید"),
				para("بررسی مدارک و پروانه‌ی کار شما به پایان رسید و درخواستتان پذیرفته شد."),
				para("پیش از آنکه در فهرست پیشنهادها بیایید، سه کار مانده: کامل‌کردن پروفایل، تعیین ساعت‌های آزاد، و روشن‌کردن ورود دومرحله‌ای که برای همه‌ی درمانگران الزامی است."),
				btn("کامل‌کردن پروفایل", p.OnboardingURL),
				divider(),
				note("پروانه‌ی کار شما تعیین می‌کند در کدام کشورها به شما مراجع پیشنهاد می‌شود؛ این فیلتر پیش از هر پیشنهادی اعمال می‌شود."),
			},
		}
	}
	return Content{
		Subject: "Your application is approved", Preheader: "Set up your profile and calendar to start receiving clients.",
		Blocks: []Block{
			h("Welcome to RONAS"),
			para("We've finished checking your credentials and licence, and your application is approved."),
			para("Three things before you appear in matches: complete your profile, set your available hours, and turn on two-factor authentication — required for every therapist account."),
			btn("Complete your profile", p.OnboardingURL),
			divider(),
			note("Your licence determines which countries you're matched in; that filter runs before any suggestion is made."),
		},
	}
}

// ApplicationRejectedProps is the input to ApplicationRejected.
type ApplicationRejectedProps struct {
	// ReasonLabel is a short published-criteria reason.
	ReasonLabel string
	// ReapplyAfterLabel is optional.
	ReapplyAfterLabel string
	ContactURL        string
}

// ApplicationRejected is the vetting outcome: not approved.
func ApplicationRejected(l Locale, p ApplicationRejectedProps) Content {
	fa := l == FA
	var blocks []Block
	if fa {
		blocks = []Block{
			h("درباره‌ی درخواست شما"),
			para("از وقتی که برای درخواست گذاشتید سپاسگزاریم. در این مرحله نتوانستیم درخواست شما را بپذیریم."),
			details(Row{"دلیل", p.ReasonLabel}),
		}
	} else {
		blocks = []Block{
			h("About your application"),
			para("Thank you for the time you put into applying. We're not able to move forward at this stage."),
			details(Row{"Reason", p.ReasonLabel}),
		}
	}
	if p.ReapplyAfterLabel != "" {
		blocks = append(blocks, para(pick(fa,
			fmt.Sprintf("اگر این مورد برطرف شد، از %s می‌توانید دوباره درخواست بدهید.", p.ReapplyAfterLabel),
			fmt.Sprintf("If that changes, you're welcome to apply again from %s.", p.ReapplyAfterLabel))))
	}
	blocks = append(blocks, quiet(pick(fa, "پرسش درباره‌ی این تصمیم", "Ask about this decision"), p.ContactURL))
	if fa {
		return Content{Subject: "نتیجه‌ی درخواست همکاری", Preheader: "درباره‌ی درخواست شما در روناس.", Blocks: blocks}
	}
	return Content{Subject: "Your RONAS application", Preheader: "An update on your application.", Blocks: blocks}
}

// LicenceExpiringProps is the input to LicenceExpiring.
type LicenceExpiringProps struct {
	ExpiresOnLabel string
	DaysLeft       int
	CredentialsURL string
}

// LicenceExpiring warns a therapist that a licence is about to lapse.
func LicenceExpiring(l Locale, p LicenceExpiringProps) Content {
	n := FormatNumber(p.DaysLeft, l)
	tone := "warn"
	if p.DaysLeft <= 7 {
		tone = "urgent"
	}
	if l == FA {
		return Content{
			Subject: "پروانه‌ی کار شما رو به انقضاست", Preheader: fmt.Sprintf("%s روز تا انقضای پروانه.", n),
			Blocks: []Block{
				h("پروانه‌ی کار شما رو به انقضاست"),
				details(Row{"تاریخ انقضا", p.ExpiresOnLabel}, Row{"روزهای باقی‌مانده", n}),
				callout("پس از انقضا، نام شما از فهرست پیشنهادها برداشته می‌شود و رزرو تازه‌ای انجام نمی‌گیرد. جلسه‌های ثبت‌شده دست‌نخورده می‌مانند.", tone),
				btn("بارگذاری پروانه‌ی تازه", p.CredentialsURL),
			},
		}
	}
	return Content{
		Subject: "Your licence is expiring", Preheader: fmt.Sprintf("%s days until your licence lapses.", n),
		Blocks: []Block{
			h("Your licence is expiring"),
			details(Row{"Expires", p.ExpiresOnLabel}, Row{"Days left", n}),
			callout("Once it lapses you'll be removed from matching and won't take new bookings. Sessions already on your calendar are unaffected.", tone),
			btn("Upload renewed licence", p.CredentialsURL),
		},
	}
}

// GroupEnrolledProps is the input to GroupEnrolled.
type GroupEnrolledProps struct {
	StartsWhenLabel string
	// CadenceLabel is schedule shape, not subject matter, for example "Weekly, 6 sessions".
	CadenceLabel string
	// GroupTitle is optional and omitted by default.
	GroupTitle string
	GroupURL   string
}

// GroupEnrolled confirms a place in a group.
func GroupEnrolled(l Locale, p GroupEnrolledProps) Content {
	if l == FA {
		var rows []Row
		if p.GroupTitle != "" {
			rows = append(rows, Row{"گروه", p.GroupTitle})
		}
		rows = append(rows, Row{"نخستین نشست", p.StartsWhenLabel}, Row{"دوره", p.CadenceLabel})
		return Content{
			Subject: "جای شما در گروه رزرو شد", Preheader: "نخستین نشست: " + p.StartsWhenLabel,
			Blocks: []Block{
				h("جای شما رزرو شد"),
				details(rows...),
				para("زمان‌ها به وقت محلی خودتان نوشته شده‌اند. پیش از هر نشست یادآوری می‌فرستیم."),
				btn("صفحه‌ی گروه", p.GroupURL),
				divider(),
				note("در گروه، نام دیگر شرکت‌کنندگان تنها در همان اتاق دیده می‌شود و بیرون از روناس جایی ثبت نمی‌شود."),
			},
		}
	}
	var rows []Row
	if p.GroupTitle != "" {
		rows = append(rows, Row{"Group", p.GroupTitle})
	}
	rows = append(rows, Row{"First session", p.StartsWhenLabel}, Row{"Schedule", p.CadenceLabel})
	return Content{
		Subject: "Your place in the group is booked", Preheader: "First session: " + p.StartsWhenLabel,
		Blocks: []Block{
			h("Your place is booked"),
			details(rows...),
			para("Times are shown in your own timezone. We'll remind you before each session."),
			btn("Group page", p.GroupURL),
			divider(),
			note("Inside a group, other participants' names are visible only in the room itself and are never recorded outside RONAS."),
		},
	}
}

// GroupSessionStartingProps is the input to GroupSessionStarting.
type GroupSessionStartingProps struct {
	WhenLabel  string
	GroupTitle string
	JoinURL    string
}

// GroupSessionStarting says a group session starts soon.
func GroupSessionStarting(l Locale, p GroupSessionStartingProps) Content {
	if l == FA {
		which := "گروه شما"
		if p.GroupTitle != "" {
			which = "گروه " + p.GroupTitle
		}
		return Content{
			Subject: "نشست گروه تا کمی دیگر", Preheader: "زمان نشست: " + p.WhenLabel,
			Blocks: []Block{
				h("نشست گروه تا کمی دیگر"),
				para(fmt.Sprintf("%s در %s آغاز می‌شود.", which, p.WhenLabel)),
				btn("ورود به نشست", p.JoinURL),
				note("اگر نتوانستید بیایید، اشکالی ندارد؛ خلاصه‌ای از نشست در صفحه‌ی گروه می‌ماند."),
			},
		}
	}
	which := "your group"
	if p.GroupTitle != "" {
		which = "your " + p.GroupTitle + " group"
	}
	return Content{
		Subject: "Your group session starts soon", Preheader: "Session time: " + p.WhenLabel,
		Blocks: []Block{
			h("Your group session starts soon"),
			para(fmt.Sprintf("%s starts at %s.", which, p.WhenLabel)),
			btn("Join session", p.JoinURL),
			note("If you can't make it, that's alright — a summary stays on the group page."),
		},
	}
}

// GroupWaitlistOpenProps is the input to GroupWaitlistOpen.
type GroupWaitlistOpenProps struct {
	ClaimByLabel    string
	StartsWhenLabel string
	GroupTitle      string
	ClaimURL        string
}

// GroupWaitlistOpen says a waitlisted place opened up.
func GroupWaitlistOpen(l Locale, p GroupWaitlistOpenProps) Content {
	if l == FA {
		var rows []Row
		if p.GroupTitle != "" {
			rows = append(rows, Row{"گروه", p.GroupTitle})
		}
		rows = append(rows, Row{"نخستین نشست", p.StartsWhenLabel})
		return Content{
			Subject: "جایی در گروه آزاد شد", Preheader: fmt.Sprintf("تا %s فرصت دارید جای خود را بگیرید.", p.ClaimByLabel),
			Blocks: []Block{
				h("جایی برای شما باز شد"),
				para("شما در فهرست انتظار بودید و اکنون جایی آزاد شده است."),
				details(rows...),
				callout(fmt.Sprintf("این جا تا %s برای شما نگه داشته می‌شود و پس از آن به نفر بعدی می‌رسد.", p.ClaimByLabel), "warn"),
				btn("گرفتن جای خود", p.ClaimURL),
			},
		}
	}
	var rows []Row
	if p.GroupTitle != "" {
		rows = append(rows, Row{"Group", p.GroupTitle})
	}
	rows = append(rows, Row{"First session", p.StartsWhenLabel})
	return Content{
		Subject: "A place has opened up", Preheader: fmt.Sprintf("You have until %s to take it.", p.ClaimByLabel),
		Blocks: []Block{
			h("A place has opened up"),
			para("You were on the waiting list, and a spot is now free."),
			details(rows...),
			callout(fmt.Sprintf("We'll hold it for you until %s, then it passes to the next person.", p.ClaimByLabel), "warn"),
			btn("Take your place", p.ClaimURL),
		},
	}
}
