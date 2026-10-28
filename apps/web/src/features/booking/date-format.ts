/**
 * Calendar helpers shared by the client-side booking views. Days are keyed by
 * their Gregorian ISO date in the viewer's zone and labelled from a UTC
 * anchor, so the same key renders as a Persian-calendar date under `fa`
 * without any calendar math of our own.
 */

export const DAY_MS = 86_400_000;

/** Calendar date ("yyyy-MM-dd") of an instant, as seen in the given zone. */
export function isoDateIn(ms: number, timezone: string): string {
  // en-CA renders ISO-ordered dates regardless of the display locale, so this
  // key stays Gregorian even when the UI is showing a Persian calendar.
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: timezone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(ms);
}

/** Today's calendar date ("yyyy-MM-dd") in the given zone. */
export function todayIn(timezone: string): string {
  return isoDateIn(Date.now(), timezone);
}

/** UTC-midnight instant for a "yyyy-MM-dd" key — a label anchor, not a slot time. */
export function anchorOf(isoDate: string): number {
  const [y, m, d] = isoDate.split("-").map(Number);
  return Date.UTC(y, m - 1, d);
}

/**
 * First day of the week for a locale, as a `getUTCDay()` index
 * (0 = Sunday … 6 = Saturday) — Saturday for Persian, Sunday for English.
 */
export function weekStartDay(locale: string): number {
  try {
    // weekInfo.firstDay is 1 = Monday … 7 = Sunday; not in every runtime's
    // type surface yet, and absent in a few, hence the guard.
    const info = (new Intl.Locale(locale) as Intl.Locale & { weekInfo?: { firstDay?: number } })
      .weekInfo;
    if (info?.firstDay) return info.firstDay % 7;
  } catch {
    // fall through to the locale default below
  }
  return locale.startsWith("fa") ? 6 : 0;
}
