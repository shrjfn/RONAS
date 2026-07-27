import { logoSize } from "./logo-sizes";
import { band, direction, fonts, light, dark } from "./theme";
import type { Block, EmailContent, Locale, RenderedEmail } from "./types";

/**
 * Turns a template's block list into the HTML and plain-text parts of one
 * message.
 *
 * Constraints this file exists to absorb, so no template has to think about
 * them: table layout (Outlook has no flex/grid), fully inlined colour and
 * spacing (Gmail strips `<style>` selectors it does not understand), no CSS
 * logical properties (unsupported everywhere in email — direction is resolved
 * here from the locale), and a hidden preheader so the inbox preview is not
 * scraped from the first visible sentence.
 *
 * The dark-mode block is a progressive enhancement: Apple Mail and iOS honour
 * it, Gmail ignores it and keeps the light palette, which stays legible.
 */

const WIDTH = 560;

function esc(value: string) {
  return value
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

/** Href values land inside an attribute, and must never break out of it. */
function escAttr(value: string) {
  return esc(value).replace(/'/g, "&#39;");
}

/**
 * Footer copy, kept word-for-word in step with `SiteFooter` so a message and
 * the site close the same way. It lives here rather than in the next-intl
 * catalogs because mail is sent from cron jobs and webhooks that have no
 * request locale to key a catalog by.
 */
const chrome = {
  fa: {
    brand: "روناس",
    mission: "درمان به زبان فارسی، هر جای دنیا که باشید.",
    crisis: "روناس خدمات بحران ارائه نمی‌دهد؛ در صورت خطر فوری با اورژانس محلی تماس بگیرید.",
    reason: "این پیام را دریافت می‌کنید چون در روناس حساب کاربری دارید.",
    prefs: "تنظیمات اعلان‌ها",
    privacy: "ما هرگز محتوای جلسه‌ها را در ایمیل نمی‌نویسیم.",
  },
  en: {
    brand: "RONAS",
    mission: "Therapy in Persian, wherever life has taken you.",
    crisis: "RONAS is not a crisis service. In immediate danger, call your local emergency number.",
    reason: "You're receiving this because you have a RONAS account.",
    prefs: "Notification settings",
    privacy: "We never include session content in email.",
  },
} as const;

const origin = () => process.env.BETTER_AUTH_URL ?? "http://localhost:3000";

/**
 * Images are blocked by default in a good share of inboxes, so the wordmark
 * carries its brand name as alt text and the layout holds its space with
 * explicit width and height — a blocked logo leaves a labelled gap, not a
 * collapsed header.
 */
function wordmark(locale: Locale, tone: "sage" | "white") {
  const { width, height } = logoSize[locale];
  return `<img src="${escAttr(origin())}/email/logo-${locale}-${tone}.png" width="${width}" height="${height}" alt="${esc(
    chrome[locale].brand
  )}" style="display:block;width:${width}px;height:${height}px;border:0;outline:none;text-decoration:none;">`;
}

function toneColours(tone: "info" | "warn" | "urgent") {
  if (tone === "warn") return { ink: light.warnInk, wash: light.warnWash, line: light.warnLine, cls: "e-warn" };
  if (tone === "urgent")
    return { ink: light.urgentInk, wash: light.urgentWash, line: light.urgentLine, cls: "e-urgent" };
  return { ink: light.ink, wash: light.brandWash, line: light.line, cls: "e-info" };
}

function renderBlock(block: Block, locale: Locale): string {
  const f = fonts(locale);
  const d = direction(locale);
  const base = `font-family:${f.body};text-align:${d.align};direction:${d.dir};`;

  switch (block.kind) {
    case "heading":
      return `<tr><td style="padding:0 0 14px;${base}font-family:${f.display};font-size:23px;line-height:1.35;font-weight:700;color:${light.ink};" class="e-ink">${esc(
        block.text
      )}</td></tr>`;

    case "text":
      return `<tr><td style="padding:0 0 16px;${base}font-size:15px;line-height:1.75;color:${light.mist};" class="e-mist">${esc(
        block.text
      )}</td></tr>`;

    case "button": {
      const quiet = block.variant === "quiet";
      const bg = quiet ? light.surface : light.brand;
      const fg = quiet ? light.brandDeep : light.onBrand;
      const border = quiet ? `border:1px solid ${light.line};` : "";
      return `<tr><td style="padding:6px 0 22px;${base}">
        <table role="presentation" cellpadding="0" cellspacing="0" border="0" style="border-collapse:separate;"><tr>
          <td bgcolor="${bg}" style="border-radius:10px;${border}" class="${quiet ? "e-card" : ""}">
            <a href="${escAttr(block.href)}" style="display:inline-block;padding:13px 26px;font-family:${
              f.body
            };font-size:15px;font-weight:600;line-height:1;color:${fg};text-decoration:none;border-radius:10px;" class="${
              quiet ? "e-brandink" : ""
            }">${esc(block.label)}</a>
          </td>
        </tr></table>
      </td></tr>`;
    }

    case "details": {
      const rows = block.rows
        .map(
          (row, i) => `<tr>
            <td style="padding:${i === 0 ? "0" : "9px"} 0 0;${base}font-size:12px;letter-spacing:.06em;text-transform:uppercase;color:${
              light.faint
            };" class="e-faint">${esc(row.label)}</td>
          </tr>
          <tr>
            <td style="padding:3px 0 0;${base}font-size:15px;line-height:1.6;font-weight:600;color:${
              light.ink
            };" class="e-ink">${esc(row.value)}</td>
          </tr>`
        )
        .join("");
      return `<tr><td style="padding:0 0 22px;">
        <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="border:1px solid ${
          light.line
        };border-radius:8px;background:${light.brandWash};" class="e-box">
          <tr><td style="padding:18px 20px;">
            <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">${rows}</table>
          </td></tr>
        </table>
      </td></tr>`;
    }

    case "callout": {
      const c = toneColours(block.tone ?? "info");
      return `<tr><td style="padding:0 0 20px;">
        <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="border:1px solid ${
          c.line
        };border-radius:8px;background:${c.wash};" class="${c.cls}">
          <tr><td style="padding:14px 18px;${base}font-size:14px;line-height:1.7;color:${c.ink};">${esc(
            block.text
          )}</td></tr>
        </table>
      </td></tr>`;
    }

    case "code": {
      const caption = block.caption
        ? `<div style="${base}font-size:13px;line-height:1.6;color:${light.mist};padding-bottom:8px;" class="e-mist">${esc(
            block.caption
          )}</div>`
        : "";
      return `<tr><td style="padding:0 0 22px;">${caption}
        <table role="presentation" cellpadding="0" cellspacing="0" border="0" style="border:1px solid ${
          light.line
        };border-radius:8px;background:${light.brandWash};" class="e-box"><tr>
          <td style="padding:14px 22px;font-family:'SFMono-Regular',Consolas,'Liberation Mono',Menlo,monospace;font-size:24px;letter-spacing:.22em;font-weight:700;color:${
            light.ink
          };direction:ltr;text-align:center;" class="e-ink">${esc(block.value)}</td>
        </tr></table>
      </td></tr>`;
    }

    case "divider":
      return `<tr><td style="padding:6px 0 22px;"><div style="height:1px;line-height:1px;font-size:0;background:${light.line};" class="e-rule">&nbsp;</div></td></tr>`;

    case "note":
      return `<tr><td style="padding:0 0 14px;${base}font-size:13px;line-height:1.7;color:${light.faint};" class="e-faint">${esc(
        block.text
      )}</td></tr>`;
  }
}

const darkStyles = `
  @media (prefers-color-scheme: dark) {
    .e-canvas { background:${dark.canvas} !important; }
    .e-card { background:${dark.surface} !important; border-color:${dark.line} !important; }
    .e-ink { color:${dark.ink} !important; }
    .e-mist { color:${dark.mist} !important; }
    .e-faint { color:${dark.faint} !important; }
    .e-rule { background:${dark.line} !important; }
    .e-box { background:${dark.brandWash} !important; border-color:${dark.line} !important; }
    .e-info { background:${dark.brandWash} !important; border-color:${dark.line} !important; }
    .e-info td { color:${dark.ink} !important; }
    .e-warn { background:${dark.warnWash} !important; border-color:${dark.warnLine} !important; }
    .e-warn td { color:${dark.warnInk} !important; }
    .e-urgent { background:${dark.urgentWash} !important; border-color:${dark.urgentLine} !important; }
    .e-urgent td { color:${dark.urgentInk} !important; }
    .e-brandink { color:${dark.brandDeep} !important; }
  }
`;

export function renderHtml(content: EmailContent, locale: Locale): string {
  const f = fonts(locale);
  const d = direction(locale);
  const c = chrome[locale];
  const body = content.blocks.map((block) => renderBlock(block, locale)).join("\n");

  const homeHref = escAttr(`${origin()}/${locale}`);
  const prefsHref = escAttr(`${origin()}/${locale}/dashboard/settings`);
  const year = new Intl.NumberFormat(locale === "fa" ? "fa-IR" : "en-GB", {
    useGrouping: false,
  }).format(new Date().getFullYear());

  return `<!doctype html>
<html lang="${locale}" dir="${d.dir}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<meta name="supported-color-schemes" content="light dark">
<title>${esc(content.subject)}</title>
<style>${darkStyles}</style>
</head>
<body style="margin:0;padding:0;background:${light.canvas};" class="e-canvas">
<div style="display:none;max-height:0;overflow:hidden;opacity:0;mso-hide:all;">${esc(
    content.preheader
  )}</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:${
    light.canvas
  };" class="e-canvas">
  <tr><td align="center" style="padding:36px 16px 44px;">

    <table role="presentation" width="${WIDTH}" cellpadding="0" cellspacing="0" border="0" style="width:100%;max-width:${WIDTH}px;">

      <!-- Masthead: the wordmark alone on the cream ground, as on the site -->
      <tr><td align="${d.align}" style="padding:0 2px 22px;">
        <a href="${homeHref}" style="text-decoration:none;border:0;">${wordmark(locale, "sage")}</a>
      </td></tr>

      <!-- The white card the whole app is built out of -->
      <tr><td style="background:${light.surface};border:1px solid ${
        light.line
      };border-radius:8px;" class="e-card">
        <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
          <tr><td style="padding:36px 34px 16px;">
            <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
${body}
            </table>
          </td></tr>
        </table>
      </td></tr>

      <tr><td style="height:14px;line-height:14px;font-size:0;">&nbsp;</td></tr>

      <!-- The moss band that closes every page on the site -->
      <tr><td bgcolor="${band.ground}" style="background:${band.ground};border-radius:8px;">
        <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
          <tr><td style="padding:26px 30px 20px;" align="${d.align}">
            ${wordmark(locale, "white")}
            <div style="padding-top:12px;font-family:${f.body};font-size:13px;line-height:1.7;color:${
              band.muted
            };direction:${d.dir};text-align:${d.align};">${esc(c.mission)}</div>
          </td></tr>

          <tr><td style="padding:0 30px;">
            <div style="height:1px;line-height:1px;font-size:0;background:${band.rule};">&nbsp;</div>
          </td></tr>

          <tr><td style="padding:16px 30px 26px;font-family:${f.body};font-size:11px;line-height:1.9;color:${
            band.faint
          };direction:${d.dir};text-align:${d.align};" align="${d.align}">
            ${esc(c.crisis)}<br>
            ${esc(c.reason)} ${esc(c.privacy)}<br>
            <a href="${prefsHref}" style="color:${band.link};text-decoration:underline;">${esc(
              c.prefs
            )}</a>
            &nbsp;·&nbsp; © ${esc(year)} ${esc(c.brand)}
          </td></tr>
        </table>
      </td></tr>

    </table>

  </td></tr>
</table>
</body>
</html>`;
}

export function renderText(content: EmailContent, locale: Locale): string {
  const c = chrome[locale];
  const lines: string[] = [];

  for (const block of content.blocks) {
    switch (block.kind) {
      case "heading":
        lines.push(block.text, "");
        break;
      case "text":
      case "callout":
      case "note":
        lines.push(block.text, "");
        break;
      case "button":
        lines.push(`${block.label}: ${block.href}`, "");
        break;
      case "details":
        for (const row of block.rows) lines.push(`${row.label}: ${row.value}`);
        lines.push("");
        break;
      case "code":
        if (block.caption) lines.push(block.caption);
        lines.push(block.value, "");
        break;
      case "divider":
        lines.push("—", "");
        break;
    }
  }

  lines.push("—", c.mission, "", c.crisis, "", `${c.reason} ${c.privacy}`);
  return lines.join("\n").replace(/\n{3,}/g, "\n\n").trim();
}

export function render(content: EmailContent, locale: Locale): RenderedEmail {
  return {
    subject: content.subject,
    html: renderHtml(content, locale),
    text: renderText(content, locale),
  };
}
