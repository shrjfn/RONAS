import type { Locale } from "./types";

/**
 * Display formatting for email bodies.
 *
 * Every date is rendered in the recipient's own timezone — a session time is
 * meaningless otherwise, and cross-timezone scheduling is the product. Numbers
 * and digits follow the active locale, so `fa` gets Persian digits for free.
 */

const intlLocale = (locale: Locale) => (locale === "fa" ? "fa-IR" : "en-GB");

/** "Tuesday, 4 August at 18:30 GST" — full date and time in the reader's zone. */
export function formatWhen(date: Date, timezone: string, locale: Locale) {
  return new Intl.DateTimeFormat(intlLocale(locale), {
    timeZone: timezone,
    weekday: "long",
    day: "numeric",
    month: "long",
    hour: "numeric",
    minute: "2-digit",
    timeZoneName: "short",
  }).format(date);
}

/** "4 August 2026" — a date with no time component (renewals, expiries). */
export function formatDay(date: Date, timezone: string, locale: Locale) {
  return new Intl.DateTimeFormat(intlLocale(locale), {
    timeZone: timezone,
    day: "numeric",
    month: "long",
    year: "numeric",
  }).format(date);
}

/**
 * Money is stored as integer minor units with an explicit currency, so the
 * exponent comes from the currency itself — never a hardcoded /100, which
 * would be wrong for zero-decimal currencies such as JPY.
 */
export function formatMoney(minorUnits: number, currency: string, locale: Locale) {
  const fmt = new Intl.NumberFormat(intlLocale(locale), { style: "currency", currency });
  const digits = fmt.resolvedOptions().maximumFractionDigits ?? 2;
  return fmt.format(minorUnits / 10 ** digits);
}

/** Plain number in the reader's digits — Persian digits under `fa`. */
export function formatNumber(value: number, locale: Locale) {
  return new Intl.NumberFormat(intlLocale(locale)).format(value);
}

/** Absolute URL for links in email — relative hrefs are meaningless in an inbox. */
export function absoluteUrl(path: string) {
  const origin = process.env.BETTER_AUTH_URL ?? "http://localhost:3000";
  return `${origin}${path.startsWith("/") ? path : `/${path}`}`;
}

/** Locale-prefixed app link, e.g. `/fa/sessions/abc`. */
export function appUrl(locale: Locale, path: string) {
  return absoluteUrl(`/${locale}${path.startsWith("/") ? path : `/${path}`}`);
}
