"use client";

import { dateFormatter } from "@/lib/dates";
import { useMemo } from "react";
import { useLocale, useTranslations } from "next-intl";
import { anchorOf, DAY_MS, isoDateIn, weekStartDay } from "../date-format";

export type RecurringOccurrenceView = {
  /** UTC instant of the session, epoch ms */
  startsAtMs: number;
  /** false when the week is no longer bookable and will be skipped */
  available: boolean;
};

type Props = {
  occurrences: RecurringOccurrenceView[];
  /** the viewer's IANA timezone (from their profile) */
  timezone: string;
};

/**
 * The weeks a monthly plan reserves, as a calendar: one week row per session,
 * with the reserved day marked. Rendered from UTC anchors so `fa` shows
 * Persian-calendar dates and digits, and laid out with logical properties so
 * it mirrors under RTL.
 */
export function RecurringCalendar({ occurrences, timezone }: Props) {
  const t = useTranslations("Payments");
  const locale = useLocale();

  const fmt = useMemo(() => {
    // Day labels are formatted from a UTC anchor in UTC, so the calendar date
    // the anchor stands for is what renders, in the locale's own calendar.
    const day = (opts: Intl.DateTimeFormatOptions) =>
      dateFormatter(locale, { timeZone: "UTC", ...opts });
    return {
      weekday: day({ weekday: "narrow" }),
      dayNum: day({ day: "numeric" }),
      full: day({ weekday: "long", month: "long", day: "numeric" }),
      time: dateFormatter(locale, {
        timeZone: timezone,
        hour: "numeric",
        minute: "2-digit",
      }),
    };
  }, [locale, timezone]);

  const weeks = useMemo(() => {
    const weekStart = weekStartDay(locale);
    return occurrences.map(({ startsAtMs, available }) => {
      const anchor = anchorOf(isoDateIn(startsAtMs, timezone));
      const offsetIntoWeek = (new Date(anchor).getUTCDay() - weekStart + 7) % 7;
      const firstDay = anchor - offsetIntoWeek * DAY_MS;
      return {
        anchor,
        available,
        startsAtMs,
        days: Array.from({ length: 7 }, (_, i) => firstDay + i * DAY_MS),
      };
    });
  }, [occurrences, timezone, locale]);

  return (
    <ol className="grid gap-4">
      {weeks.map((week, i) => (
        <li key={week.startsAtMs}>
          <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
            <p className="text-sm font-semibold">{t("weekLabel", { number: i + 1 })}</p>
            <p className={`text-sm ${week.available ? "text-mist" : "text-mist/70 line-through"}`}>
              {fmt.full.format(week.anchor)} — {fmt.time.format(week.startsAtMs)}
            </p>
          </div>
          <div className="mt-2 grid grid-cols-7 gap-1" role="presentation">
            {week.days.map((day) => {
              const reserved = day === week.anchor;
              return (
                <div
                  key={day}
                  aria-current={reserved ? "date" : undefined}
                  aria-label={
                    reserved
                      ? `${fmt.full.format(day)} — ${
                          week.available
                            ? t("calendarReserved", { time: fmt.time.format(week.startsAtMs) })
                            : t("calendarUnavailable")
                        }`
                      : fmt.full.format(day)
                  }
                  className={`rounded-xl py-2 text-center text-sm ring-1 ${
                    reserved && week.available
                      ? "bg-brand font-semibold text-on-brand ring-brand"
                      : reserved
                        ? "bg-canvas font-semibold text-mist line-through ring-line"
                        : "bg-surface text-mist/70 ring-line/60"
                  }`}
                >
                  <span className="block text-[0.625rem] uppercase opacity-70">
                    {fmt.weekday.format(day)}
                  </span>
                  <span className="mt-0.5 block tabular-nums">{fmt.dayNum.format(day)}</span>
                </div>
              );
            })}
          </div>
          {!week.available && (
            <p className="mt-1.5 text-sm text-mist">{t("calendarUnavailable")}</p>
          )}
        </li>
      ))}
    </ol>
  );
}
