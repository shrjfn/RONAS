package email

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Render builds the subject, HTML part, and plain-text part of one message.
//
// The HTML uses table layout (Outlook has no flex or grid), fully inlined
// colour and spacing (Gmail strips selectors it does not understand), no CSS
// logical properties, and a hidden preheader. The dark-mode block is a
// progressive enhancement: Apple Mail honours it, Gmail keeps the light palette.
func Render(env Env, c Content, l Locale) Rendered {
	return Rendered{Subject: c.Subject, HTML: renderHTML(env, c, l), Text: renderText(c, l)}
}

const emailWidth = 560

// now is the clock for the footer year. Tests do not depend on it.
var now = time.Now

func esc(v string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(v)
}

// escAttr is for href values, which land inside an attribute and must never
// break out of it.
func escAttr(v string) string {
	return strings.ReplaceAll(esc(v), "'", "&#39;")
}

// chrome is the footer copy, kept in step with the site footer. It lives here
// because mail is sent from cron jobs and webhooks that have no request locale.
var chrome = map[Locale]struct{ brand, mission, crisis, reason, prefs, privacy string }{
	FA: {
		brand:   "روناس",
		mission: "درمان به زبان فارسی، هر جای دنیا که باشید.",
		crisis:  "روناس خدمات بحران ارائه نمی‌دهد؛ در صورت خطر فوری با اورژانس محلی تماس بگیرید.",
		reason:  "این پیام را دریافت می‌کنید چون در روناس حساب کاربری دارید.",
		prefs:   "تنظیمات اعلان‌ها",
		privacy: "ما هرگز محتوای جلسه‌ها را در ایمیل نمی‌نویسیم.",
	},
	EN: {
		brand:   "RONAS",
		mission: "Therapy in Persian, wherever life has taken you.",
		crisis:  "RONAS is not a crisis service. In immediate danger, call your local emergency number.",
		reason:  "You're receiving this because you have a RONAS account.",
		prefs:   "Notification settings",
		privacy: "We never include session content in email.",
	},
}

func wordmark(env Env, l Locale, tone string) string {
	size := logoSize[l]
	return fmt.Sprintf(`<img src="%s/email/logo-%s-%s.png" width="%d" height="%d" alt="%s" style="display:block;width:%dpx;height:%dpx;border:0;outline:none;text-decoration:none;">`,
		escAttr(env.origin()), l, tone, size[0], size[1], esc(chrome[l].brand), size[0], size[1])
}

func toneColours(tone string) (ink, wash, line, cls string) {
	switch tone {
	case "warn":
		return light.warnInk, light.warnWash, light.warnLine, "e-warn"
	case "urgent":
		return light.urgentInk, light.urgentWash, light.urgentLine, "e-urgent"
	}
	return light.ink, light.brandWash, light.line, "e-info"
}

func renderBlock(b Block, l Locale) string {
	body, display := fonts(l)
	dir, align := direction(l)
	base := fmt.Sprintf("font-family:%s;text-align:%s;direction:%s;", body, align, dir)

	switch b.Kind {
	case "heading":
		return fmt.Sprintf(`<tr><td style="padding:0 0 14px;%sfont-family:%s;font-size:23px;line-height:1.35;font-weight:700;color:%s;" class="e-ink">%s</td></tr>`,
			base, display, light.ink, esc(b.Text))
	case "text":
		return fmt.Sprintf(`<tr><td style="padding:0 0 16px;%sfont-size:15px;line-height:1.75;color:%s;" class="e-mist">%s</td></tr>`,
			base, light.mist, esc(b.Text))
	case "button":
		quietVariant := b.Variant == "quiet"
		bg, fg, border, cardClass, inkClass := light.brand, light.onBrand, "", "", ""
		if quietVariant {
			bg, fg = light.surface, light.brandDeep
			border = fmt.Sprintf("border:1px solid %s;", light.line)
			cardClass, inkClass = "e-card", "e-brandink"
		}
		return fmt.Sprintf(`<tr><td style="padding:6px 0 22px;%s">
        <table role="presentation" cellpadding="0" cellspacing="0" border="0" style="border-collapse:separate;"><tr>
          <td bgcolor="%s" style="border-radius:10px;%s" class="%s">
            <a href="%s" style="display:inline-block;padding:13px 26px;font-family:%s;font-size:15px;font-weight:600;line-height:1;color:%s;text-decoration:none;border-radius:10px;" class="%s">%s</a>
          </td>
        </tr></table>
      </td></tr>`, base, bg, border, cardClass, escAttr(b.Href), body, fg, inkClass, esc(b.Label))
	case "details":
		var rows strings.Builder
		for i, row := range b.Rows {
			top := "9px"
			if i == 0 {
				top = "0"
			}
			fmt.Fprintf(&rows, `<tr>
            <td style="padding:%s 0 0;%sfont-size:12px;letter-spacing:.06em;text-transform:uppercase;color:%s;" class="e-faint">%s</td>
          </tr>
          <tr>
            <td style="padding:3px 0 0;%sfont-size:15px;line-height:1.6;font-weight:600;color:%s;" class="e-ink">%s</td>
          </tr>`, top, base, light.faint, esc(row.Label), base, light.ink, esc(row.Value))
		}
		return fmt.Sprintf(`<tr><td style="padding:0 0 22px;">
        <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="border:1px solid %s;border-radius:8px;background:%s;" class="e-box">
          <tr><td style="padding:18px 20px;">
            <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0">%s</table>
          </td></tr>
        </table>
      </td></tr>`, light.line, light.brandWash, rows.String())
	case "callout":
		ink, wash, line, cls := toneColours(b.Tone)
		return fmt.Sprintf(`<tr><td style="padding:0 0 20px;">
        <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="border:1px solid %s;border-radius:8px;background:%s;" class="%s">
          <tr><td style="padding:14px 18px;%sfont-size:14px;line-height:1.7;color:%s;">%s</td></tr>
        </table>
      </td></tr>`, line, wash, cls, base, ink, esc(b.Text))
	case "code":
		caption := ""
		if b.Caption != "" {
			caption = fmt.Sprintf(`<div style="%sfont-size:13px;line-height:1.6;color:%s;padding-bottom:8px;" class="e-mist">%s</div>`, base, light.mist, esc(b.Caption))
		}
		return fmt.Sprintf(`<tr><td style="padding:0 0 22px;">%s
        <table role="presentation" cellpadding="0" cellspacing="0" border="0" style="border:1px solid %s;border-radius:8px;background:%s;" class="e-box"><tr>
          <td style="padding:14px 22px;font-family:'SFMono-Regular',Consolas,'Liberation Mono',Menlo,monospace;font-size:24px;letter-spacing:.22em;font-weight:700;color:%s;direction:ltr;text-align:center;" class="e-ink">%s</td>
        </tr></table>
      </td></tr>`, caption, light.line, light.brandWash, light.ink, esc(b.Text))
	case "divider":
		return fmt.Sprintf(`<tr><td style="padding:6px 0 22px;"><div style="height:1px;line-height:1px;font-size:0;background:%s;" class="e-rule">&nbsp;</div></td></tr>`, light.line)
	case "note":
		return fmt.Sprintf(`<tr><td style="padding:0 0 14px;%sfont-size:13px;line-height:1.7;color:%s;" class="e-faint">%s</td></tr>`,
			base, light.faint, esc(b.Text))
	}
	return ""
}

var darkStyles = fmt.Sprintf(`
  @media (prefers-color-scheme: dark) {
    .e-canvas { background:%[1]s !important; }
    .e-card { background:%[2]s !important; border-color:%[3]s !important; }
    .e-ink { color:%[4]s !important; }
    .e-mist { color:%[5]s !important; }
    .e-faint { color:%[6]s !important; }
    .e-rule { background:%[3]s !important; }
    .e-box { background:%[7]s !important; border-color:%[3]s !important; }
    .e-info { background:%[7]s !important; border-color:%[3]s !important; }
    .e-info td { color:%[4]s !important; }
    .e-warn { background:%[8]s !important; border-color:%[9]s !important; }
    .e-warn td { color:%[10]s !important; }
    .e-urgent { background:%[11]s !important; border-color:%[12]s !important; }
    .e-urgent td { color:%[13]s !important; }
    .e-brandink { color:%[14]s !important; }
  }
`, dark.canvas, dark.surface, dark.line, dark.ink, dark.mist, dark.faint, dark.brandWash,
	dark.warnWash, dark.warnLine, dark.warnInk, dark.urgentWash, dark.urgentLine, dark.urgentInk, dark.brandDeep)

func renderHTML(env Env, c Content, l Locale) string {
	body, _ := fonts(l)
	dir, align := direction(l)
	ch := chrome[l]
	var blocks []string
	for _, b := range c.Blocks {
		blocks = append(blocks, renderBlock(b, l))
	}
	origin := env.origin()
	homeHref := escAttr(fmt.Sprintf("%s/%s", origin, l))
	prefsHref := escAttr(fmt.Sprintf("%s/%s/dashboard/settings", origin, l))
	year := fmt.Sprint(now().Year())
	if l == FA {
		year = persianDigits(year)
	}

	return fmt.Sprintf(`<!doctype html>
<html lang="%[1]s" dir="%[2]s">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<meta name="supported-color-schemes" content="light dark">
<title>%[3]s</title>
<style>%[4]s</style>
</head>
<body style="margin:0;padding:0;background:%[5]s;" class="e-canvas">
<div style="display:none;max-height:0;overflow:hidden;opacity:0;mso-hide:all;">%[6]s</div>
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background:%[5]s;" class="e-canvas">
  <tr><td align="center" style="padding:36px 16px 44px;">

    <table role="presentation" width="%[7]d" cellpadding="0" cellspacing="0" border="0" style="width:100%%;max-width:%[7]dpx;">

      <!-- Masthead: the wordmark alone on the cream ground, as on the site -->
      <tr><td align="%[8]s" style="padding:0 2px 22px;">
        <a href="%[9]s" style="text-decoration:none;border:0;">%[10]s</a>
      </td></tr>

      <!-- The white card the whole app is built out of -->
      <tr><td style="background:%[11]s;border:1px solid %[12]s;border-radius:8px;" class="e-card">
        <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0">
          <tr><td style="padding:36px 34px 16px;">
            <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0">
%[13]s
            </table>
          </td></tr>
        </table>
      </td></tr>

      <tr><td style="height:14px;line-height:14px;font-size:0;">&nbsp;</td></tr>

      <!-- The moss band that closes every page on the site -->
      <tr><td bgcolor="%[14]s" style="background:%[14]s;border-radius:8px;">
        <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0">
          <tr><td style="padding:26px 30px 20px;" align="%[8]s">
            %[15]s
            <div style="padding-top:12px;font-family:%[16]s;font-size:13px;line-height:1.7;color:%[17]s;direction:%[2]s;text-align:%[8]s;">%[18]s</div>
          </td></tr>

          <tr><td style="padding:0 30px;">
            <div style="height:1px;line-height:1px;font-size:0;background:%[19]s;">&nbsp;</div>
          </td></tr>

          <tr><td style="padding:16px 30px 26px;font-family:%[16]s;font-size:11px;line-height:1.9;color:%[20]s;direction:%[2]s;text-align:%[8]s;" align="%[8]s">
            %[21]s<br>
            %[22]s %[23]s<br>
            <a href="%[24]s" style="color:%[25]s;text-decoration:underline;">%[26]s</a>
            &nbsp;·&nbsp; © %[27]s %[28]s
          </td></tr>
        </table>
      </td></tr>

    </table>

  </td></tr>
</table>
</body>
</html>`,
		l, dir, esc(c.Subject), darkStyles, light.canvas, esc(c.Preheader), emailWidth, align,
		homeHref, wordmark(env, l, "sage"), light.surface, light.line, strings.Join(blocks, "\n"),
		band.ground, wordmark(env, l, "white"), body, band.muted, esc(ch.mission), band.rule, band.faint,
		esc(ch.crisis), esc(ch.reason), esc(ch.privacy), prefsHref, band.link, esc(ch.prefs), esc(year), esc(ch.brand))
}

var blankRuns = regexp.MustCompile(`\n{3,}`)

func renderText(c Content, l Locale) string {
	ch := chrome[l]
	var lines []string
	for _, b := range c.Blocks {
		switch b.Kind {
		case "heading", "text", "callout", "note":
			lines = append(lines, b.Text, "")
		case "button":
			lines = append(lines, b.Label+": "+b.Href, "")
		case "details":
			for _, row := range b.Rows {
				lines = append(lines, row.Label+": "+row.Value)
			}
			lines = append(lines, "")
		case "code":
			if b.Caption != "" {
				lines = append(lines, b.Caption)
			}
			lines = append(lines, b.Text, "")
		case "divider":
			lines = append(lines, "—", "")
		}
	}
	lines = append(lines, "—", ch.mission, "", ch.crisis, "", ch.reason+" "+ch.privacy)
	return strings.TrimSpace(blankRuns.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}
