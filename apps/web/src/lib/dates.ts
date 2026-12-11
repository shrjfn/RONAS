/**
 * One date formatter for every screen (audit F-37).
 *
 * `Intl` is right for English, but its Persian data has two faults on the
 * Persian calendar: a weekday together with a year comes out reversed with a
 * Latin comma ("۱۴۰۵ آذر ۱۹, پنجشنبه"), and a short date with a time is
 * joined with a Latin comma too. Each piece alone is correct, so for Persian
 * the weekday, the date, and the time are formatted separately and joined in
 * Persian order: "پنجشنبه ۱۹ آذر ۱۴۰۵، ۱۶:۴۳". Every other locale gets one
 * plain `Intl.DateTimeFormat`.
 *
 * Use `dateFormatter(locale, options)` wherever a date or time is shown.
 * Keys and machine values (ISO dates) keep using `Intl` with `en-CA`.
 */

export type DateFormatter = { format(value: Date | number): string };

type Options = Intl.DateTimeFormatOptions;

const SHARED = ["timeZone", "calendar", "numberingSystem", "hourCycle", "hour12"] as const;
const DATE_FIELDS = ["era", "year", "month", "day"] as const;
const TIME_FIELDS = ["hour", "minute", "second", "fractionalSecondDigits", "dayPeriod", "timeZoneName"] as const;

function pick(options: Options, keys: readonly string[]): Options {
  const out: Record<string, unknown> = {};
  for (const key of keys) {
    const value = (options as Record<string, unknown>)[key];
    if (value !== undefined) out[key] = value;
  }
  return out as Options;
}

const isEmpty = (o: Options) => Object.keys(o).length === 0;

/** Splits Persian options into weekday, date, and time parts, each formatted alone. */
function persianParts(options: Options): { weekday: Options | null; date: Options | null; time: Options | null } {
  const shared = pick(options, SHARED);
  let weekday: Options | null = null;
  let date: Options | null = null;
  let time: Options | null = null;

  if (options.dateStyle || options.timeStyle) {
    if (options.dateStyle === "full") {
      weekday = { ...shared, weekday: "long" };
      date = { ...shared, dateStyle: "long" };
    } else if (options.dateStyle) {
      date = { ...shared, dateStyle: options.dateStyle };
    }
    if (options.timeStyle) time = { ...shared, timeStyle: options.timeStyle };
    return { weekday, date, time };
  }

  if (options.weekday) weekday = { ...shared, weekday: options.weekday };
  const dateOpts = pick(options, DATE_FIELDS);
  if (!isEmpty(dateOpts)) date = { ...shared, ...dateOpts };
  const timeOpts = pick(options, TIME_FIELDS);
  if (!isEmpty(timeOpts)) time = { ...shared, ...timeOpts };
  return { weekday, date, time };
}

export function dateFormatter(locale: string, options: Options = {}): DateFormatter {
  if (!locale.startsWith("fa")) {
    const single = new Intl.DateTimeFormat(locale, options);
    return { format: (value) => single.format(value) };
  }
  const parts = persianParts(options);
  const make = (o: Options | null) => (o ? new Intl.DateTimeFormat(locale, o) : null);
  const weekday = make(parts.weekday);
  const date = make(parts.date);
  const time = make(parts.time);
  return {
    format(value) {
      const day = [weekday?.format(value), date?.format(value)].filter(Boolean).join(" ");
      const clock = time?.format(value);
      return day && clock ? `${day}، ${clock}` : day || clock || "";
    },
  };
}

/** One-off formatting. Prefer `dateFormatter` in loops. */
export function formatDate(locale: string, value: Date | number | string, options: Options = {}): string {
  const instant = typeof value === "string" ? new Date(value) : value;
  if (typeof instant !== "number" && Number.isNaN(instant.getTime())) return "";
  return dateFormatter(locale, options).format(instant);
}
