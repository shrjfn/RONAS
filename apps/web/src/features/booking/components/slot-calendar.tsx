"use client";

import { dateFormatter } from "@/lib/dates";
import { useMemo, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { anchorOf, DAY_MS, isoDateIn } from "../date-format";

/** Safety bound on the rendered date rail (booking horizon is 14 days). */
const MAX_DAYS = 21;

type Props = {
  /** open UTC slots as epoch ms — serializable across the RSC boundary */
  slotsMs: number[];
  /** the viewer's IANA timezone (from their profile) */
  timezone: string;
  /** the currently chosen slot, or null */
  selected: number | null;
  onSelect: (slotMs: number | null) => void;
  /** step numbers rendered before the two headings — the flow around this
   *  calendar decides where in the sequence it sits */
  dateStep: number;
  timeStep: number;
};

/**
 * The date rail and time rail, shared by the booking flow and the reschedule
 * picker. Which day is open is presentation state and stays here; the chosen
 * slot is lifted so the surrounding flow can act on it.
 */
export function SlotCalendar({
  slotsMs,
  timezone,
  selected,
  onSelect,
  dateStep,
  timeStep,
}: Props) {
  const t = useTranslations("Booking");
  const locale = useLocale();

  // Every calendar day spanned by the open slots, in the viewer's zone. Days
  // without slots still render (disabled) so the rail reads as a calendar
  // rather than an arbitrary list. Derived only from the slots — no clock read
  // during render, so server and client agree.
  const days = useMemo(() => {
    const byDate = new Map<string, number[]>();
    for (const ms of slotsMs) {
      const key = isoDateIn(ms, timezone);
      byDate.set(key, [...(byDate.get(key) ?? []), ms]);
    }
    if (byDate.size === 0) return [];
    const keys = [...byDate.keys()].sort();
    const last = keys[keys.length - 1];
    const out: { date: string; anchor: number; times: number[] }[] = [];
    for (let i = 0; i < MAX_DAYS; i++) {
      const anchor = anchorOf(keys[0]) + i * DAY_MS;
      const date = new Date(anchor).toISOString().slice(0, 10);
      out.push({ date, anchor, times: byDate.get(date) ?? [] });
      if (date >= last) break;
    }
    return out;
  }, [slotsMs, timezone]);

  // A slot handed in from outside (returning from an abandoned checkout) opens
  // its own day, so the rail comes up on the client's earlier choice.
  const [selectedDate, setSelectedDate] = useState<string | null>(() =>
    selected === null ? null : isoDateIn(selected, timezone)
  );

  // Day labels are formatted from a UTC anchor in UTC, so the calendar date the
  // key stands for is what renders — under `fa` that converts to the Persian
  // calendar with Persian digits.
  const fmt = useMemo(() => {
    const day = (opts: Intl.DateTimeFormatOptions) =>
      dateFormatter(locale, { timeZone: "UTC", ...opts });
    return {
      weekday: day({ weekday: "short" }),
      dayNum: day({ day: "numeric" }),
      month: day({ month: "short" }),
      full: day({ weekday: "long", month: "long", day: "numeric" }),
      time: dateFormatter(locale, {
        timeZone: timezone,
        hour: "numeric",
        minute: "2-digit",
      }),
      step: new Intl.NumberFormat(locale),
    };
  }, [locale, timezone]);

  if (slotsMs.length === 0) {
    return <p className="max-w-prose text-mist">{t("noSlots")}</p>;
  }

  const activeDay = days.find((d) => d.date === selectedDate) ?? null;

  const pickDate = (date: string) => {
    setSelectedDate(date);
    onSelect(null);
  };

  return (
    <>
      <p className="text-sm text-mist">{t("timezoneNote", { timezone })}</p>

      {/* Date */}
      <section className="mt-6" aria-labelledby="step-date">
        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          <h2 id="step-date" className="text-sm font-semibold">
            {`${fmt.step.format(dateStep)}. ${t("stepDate")}`}
          </h2>
          {activeDay && <p className="text-sm text-mist">{fmt.full.format(activeDay.anchor)}</p>}
        </div>
        <div className="mt-3 grid grid-cols-3 gap-2 sm:grid-cols-5 lg:grid-cols-7">
          {days.map(({ date, anchor, times }) => {
            const open = times.length > 0;
            const active = date === selectedDate;
            return (
              <button
                key={date}
                type="button"
                aria-pressed={active}
                disabled={!open}
                onClick={() => pickDate(date)}
                aria-label={`${fmt.full.format(anchor)} — ${
                  open ? t("openTimes", { count: times.length }) : t("dayFull")
                }`}
                className={`rounded-2xl px-2 py-3 text-center ring-1 transition active:scale-[0.98] ${
                  active
                    ? "bg-brand text-on-brand ring-brand"
                    : open
                      ? "bg-surface ring-line hover:bg-canvas"
                      : "cursor-not-allowed bg-transparent text-mist/50 ring-line/50"
                }`}
              >
                <span className="block text-xs font-medium opacity-80">
                  {fmt.weekday.format(anchor)}
                </span>
                <span className="mt-0.5 block text-lg font-semibold tabular-nums">
                  {fmt.dayNum.format(anchor)}
                </span>
                <span className="mt-0.5 block text-[0.6875rem] opacity-70">
                  {open ? t("openTimes", { count: times.length }) : fmt.month.format(anchor)}
                </span>
              </button>
            );
          })}
        </div>
      </section>

      {/* Time */}
      <section className="mt-10" aria-labelledby="step-time">
        <h2 id="step-time" className="text-sm font-semibold">
          {`${fmt.step.format(timeStep)}. ${t("stepTime")}`}
        </h2>
        {!activeDay ? (
          <p className="mt-3 max-w-prose text-sm text-mist">{t("pickDateFirst")}</p>
        ) : (
          <div className="mt-3 flex flex-wrap gap-2">
            {activeDay.times.map((ms) => (
              <button
                key={ms}
                type="button"
                aria-pressed={selected === ms}
                onClick={() => onSelect(ms)}
                className={`rounded-full px-4 py-2 text-sm font-medium ring-1 transition active:scale-[0.98] ${
                  selected === ms
                    ? "bg-brand text-on-brand ring-brand"
                    : "bg-surface ring-line hover:bg-canvas"
                }`}
              >
                {fmt.time.format(ms)}
              </button>
            ))}
          </div>
        )}
      </section>
    </>
  );
}
