package email

import (
	"fmt"
	"math"
	"strings"
	"time"
	_ "time/tzdata"
)

// Env carries what a message needs from the process: the public origin that
// every absolute link is built from.
type Env struct {
	// BaseURL is the public web origin, for example https://ronas.example.
	BaseURL string
}

const defaultOrigin = "http://localhost:3000"

func (e Env) origin() string {
	o := strings.TrimRight(strings.TrimSpace(e.BaseURL), "/")
	if o == "" {
		return defaultOrigin
	}
	return o
}

// AbsoluteURL is an absolute link: a relative href is dead in an inbox.
func (e Env) AbsoluteURL(path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return e.origin() + path
}

// AppURL is a locale-prefixed app link, for example /fa/sessions/abc.
func (e Env) AppURL(l Locale, path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return e.AbsoluteURL("/" + string(l) + path)
}

var (
	enMonths   = [...]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	enWeekdays = [...]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

	faMonths   = [...]string{"فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور", "مهر", "آبان", "آذر", "دی", "بهمن", "اسفند"}
	faWeekdays = [...]string{"یکشنبه", "دوشنبه", "سه‌شنبه", "چهارشنبه", "پنجشنبه", "جمعه", "شنبه"}
)

// FormatWhen is a full date and time in the reader's own zone, for example
// "Tuesday, 4 August at 18:30 GST". Persian uses the Solar Hijri calendar and
// Persian digits, as the web app's Intl formatting does. An unknown zone falls
// back to UTC. The zone label is the tz database abbreviation when it has
// letters, otherwise GMT plus the offset.
func FormatWhen(t time.Time, zone string, l Locale) string {
	loc := loadZone(zone)
	local := t.In(loc)
	clock := fmt.Sprintf("%02d:%02d", local.Hour(), local.Minute())
	if l == FA && jalaliRange(local.Year()) {
		_, m, d := jalali(local.Year(), int(local.Month()), local.Day())
		return fmt.Sprintf("%s %s %s، ساعت %s %s",
			faWeekdays[local.Weekday()], persianDigits(fmt.Sprint(d)), faMonths[m-1],
			persianDigits(clock), zoneLabel(local, FA))
	}
	return fmt.Sprintf("%s, %d %s at %s %s", enWeekdays[local.Weekday()], local.Day(), enMonths[local.Month()-1], clock, zoneLabel(local, EN))
}

// FormatDay is a date with no time, for example "4 August 2026".
func FormatDay(t time.Time, zone string, l Locale) string {
	local := t.In(loadZone(zone))
	if l == FA && jalaliRange(local.Year()) {
		y, m, d := jalali(local.Year(), int(local.Month()), local.Day())
		return fmt.Sprintf("%s %s %s", persianDigits(fmt.Sprint(d)), faMonths[m-1], persianDigits(fmt.Sprint(y)))
	}
	return fmt.Sprintf("%d %s %d", local.Day(), enMonths[local.Month()-1], local.Year())
}

// FormatNumber is a whole number in the reader's digits, grouped by thousands.
func FormatNumber(v int, l Locale) string {
	s := group(fmt.Sprint(absInt(v)), l)
	if v < 0 {
		s = "-" + s
	}
	if l == FA {
		return persianDigits(s)
	}
	return s
}

// FormatMoney formats integer minor units. The exponent comes from the
// currency, never a hardcoded 100, so a zero-decimal currency is right.
func FormatMoney(minor int64, currency string, l Locale) string {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	digits := currencyDigits(currency)
	neg := minor < 0
	if neg {
		minor = -minor
	}
	scale := int64(math.Pow10(digits))
	whole := fmt.Sprint(minor / scale)
	out := group(whole, l)
	if digits > 0 {
		frac := fmt.Sprintf("%0*d", digits, minor%scale)
		sep := "."
		if l == FA {
			sep = "٫"
		}
		out += sep + frac
	}
	sym := currencySymbol(currency, l)
	var s string
	switch {
	case l == FA:
		s = "‎" + sym + persianDigits(out)
	case len([]rune(sym)) > 1 && strings.ToUpper(sym) == sym && !strings.ContainsAny(sym, "$€£¥"):
		s = sym + "\u00a0" + out
	default:
		s = sym + out
	}
	if neg {
		s = "-" + s
	}
	return s
}

func currencyDigits(c string) int {
	switch c {
	case "JPY", "KRW", "VND", "CLP", "ISK", "UGX", "XAF", "XOF", "PYG", "RWF":
		return 0
	case "BHD", "KWD", "OMR", "JOD", "TND":
		return 3
	}
	return 2
}

func currencySymbol(c string, l Locale) string {
	if l == FA {
		switch c {
		case "USD":
			return "$"
		case "EUR":
			return "€"
		case "GBP":
			return "£"
		}
		return c + "\u00a0"
	}
	switch c {
	case "USD":
		return "US$"
	case "EUR":
		return "€"
	case "GBP":
		return "£"
	case "CAD":
		return "CA$"
	case "AUD":
		return "A$"
	case "JPY":
		return "JP¥"
	}
	return c
}

func group(digits string, l Locale) string {
	sep := ","
	if l == FA {
		sep = "٬"
	}
	var b strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func persianDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return '۰' + (r - '0')
		}
		return r
	}, s)
}

func loadZone(name string) *time.Location {
	if loc, err := time.LoadLocation(strings.TrimSpace(name)); err == nil && name != "" {
		return loc
	}
	return time.UTC
}

// zoneLabel is a short zone name: the tz abbreviation when it is letters, such
// as GMT or BST, otherwise GMT with the offset, such as GMT+4.
func zoneLabel(t time.Time, l Locale) string {
	abbr, off := t.Zone()
	if l == EN && abbr != "" && strings.IndexFunc(abbr, func(r rune) bool { return r < 'A' || r > 'Z' }) < 0 {
		return abbr
	}
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	h, m := off/3600, (off%3600)/60
	offset := fmt.Sprintf("%s%d", sign, h)
	if m != 0 {
		offset = fmt.Sprintf("%s%d:%02d", sign, h, m)
	}
	if l == FA {
		return "‎" + persianDigits(offset) + " گرینویچ"
	}
	if off == 0 {
		return "GMT"
	}
	return "GMT" + offset
}

// jalaliRange is the span of Gregorian years the conversion is used for. A date
// outside it, such as a zero time, is shown in the Gregorian calendar.
func jalaliRange(year int) bool { return year >= 1700 && year <= 2400 }

// jalali converts a Gregorian date to Solar Hijri with the 33-year cycle
// arithmetic. It agrees with the astronomical calendar for the years mail is
// sent in.
func jalali(gy, gm, gd int) (jy, jm, jd int) {
	cum := [...]int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	if gy > 1600 {
		jy = 979
		gy -= 1600
	} else {
		jy = 0
		gy -= 621
	}
	gy2 := gy
	if gm > 2 {
		gy2 = gy + 1
	}
	days := 365*gy + (gy2+3)/4 - (gy2+99)/100 + (gy2+399)/400 - 80 + gd + cum[gm-1]
	jy += 33 * (days / 12053)
	days %= 12053
	jy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		jy += (days - 1) / 365
		days = (days - 1) % 365
	}
	if days < 186 {
		jm = 1 + days/31
		jd = 1 + days%31
	} else {
		jm = 7 + (days-186)/30
		jd = 1 + (days-186)%30
	}
	return jy, jm, jd
}
