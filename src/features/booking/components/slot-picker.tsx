"use client";

import { useMemo, useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { rescheduleBooking } from "../actions";
import { anchorOf, DAY_MS, isoDateIn } from "../date-format";

const FORMATS = ["video", "audio", "chat"] as const;
type SessionFormat = (typeof FORMATS)[number];

/** Safety bound on the rendered date rail (booking horizon is 14 days). */
const MAX_DAYS = 21;

type Props = {
  /** open UTC slots as epoch ms — serializable across the RSC boundary */
  slotsMs: number[];
  /** the viewer's IANA timezone (from their profile) */
  timezone: string;
  /** when set, picking a slot moves this booking instead of creating one */
  rescheduleBookingId?: string;
};

export function SlotPicker({ slotsMs, timezone, rescheduleBookingId }: Props) {
  const t = useTranslations("Booking");
  const locale = useLocale();
  const router = useRouter();
  const [selectedDate, setSelectedDate] = useState<string | null>(null);
  const [selected, setSelected] = useState<number | null>(null);
  const [format, setFormat] = useState<SessionFormat>("video");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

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

  // Day labels are formatted from a UTC anchor in UTC, so the calendar date the
  // key stands for is what renders — under `fa` that converts to the Persian
  // calendar with Persian digits.
  const fmt = useMemo(() => {
    const day = (opts: Intl.DateTimeFormatOptions) =>
      new Intl.DateTimeFormat(locale, { timeZone: "UTC", ...opts });
    return {
      weekday: day({ weekday: "short" }),
      dayNum: day({ day: "numeric" }),
      month: day({ month: "short" }),
      full: day({ weekday: "long", month: "long", day: "numeric" }),
      time: new Intl.DateTimeFormat(locale, {
        timeZone: timezone,
        hour: "numeric",
        minute: "2-digit",
      }),
    };
  }, [locale, timezone]);

  if (slotsMs.length === 0) {
    return <p className="max-w-prose text-mist">{t("noSlots")}</p>;
  }

  const activeDay = days.find((d) => d.date === selectedDate) ?? null;

  const pickDate = (date: string) => {
    setSelectedDate(date);
    setSelected(null);
    setError(null);
  };

  const confirm = () => {
    if (selected === null) return;
    setError(null);

    // New bookings continue to the plan step, where the client pays for this
    // one session or puts it on the monthly plan (which reserves the same
    // time for four weeks). Rescheduling keeps its payment and moves here.
    if (!rescheduleBookingId) {
      startTransition(() => {
        router.push(`/plans?slot=${selected}&format=${format}`);
      });
      return;
    }

    startTransition(async () => {
      const res = await rescheduleBooking({
        bookingId: rescheduleBookingId,
        startsAtMs: selected,
      });
      if (res.ok) {
        router.push("/dashboard");
      } else {
        setError(res.error === "slot_taken" ? t("slotTaken") : t("bookError"));
        router.refresh();
      }
    });
  };

  return (
    <div>
      <p className="text-sm text-mist">{t("timezoneNote", { timezone })}</p>

      {/* Step 1 — date */}
      <section className="mt-8" aria-labelledby="step-date">
        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          <h2 id="step-date" className="text-sm font-semibold">
            {t("stepDate")}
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

      {/* Step 2 — time */}
      <section className="mt-10" aria-labelledby="step-time">
        <h2 id="step-time" className="text-sm font-semibold">
          {t("stepTime")}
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
                onClick={() => setSelected(ms)}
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

      {!rescheduleBookingId && (
        <fieldset className="mt-10">
          <legend className="text-sm font-semibold">{t("formatLegend")}</legend>
          <div className="mt-3 flex flex-wrap gap-2">
            {FORMATS.map((f) => (
              <button
                key={f}
                type="button"
                aria-pressed={format === f}
                onClick={() => setFormat(f)}
                className={`rounded-full px-4 py-2 text-sm font-medium ring-1 transition active:scale-[0.98] ${
                  format === f
                    ? "bg-brand text-on-brand ring-brand"
                    : "bg-surface ring-line hover:bg-canvas"
                }`}
              >
                {t(`format.${f}`)}
              </button>
            ))}
          </div>
        </fieldset>
      )}

      {error && (
        <p role="alert" className="mt-6 text-sm font-medium text-red-700">
          {error}
        </p>
      )}
      <button
        type="button"
        disabled={selected === null || pending}
        onClick={confirm}
        className="mt-8 rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
      >
        {rescheduleBookingId
          ? pending
            ? t("booking")
            : t("confirm")
          : pending
            ? t("continuing")
            : t("continue")}
      </button>
      {!rescheduleBookingId && <p className="mt-3 text-sm text-mist">{t("planStepNote")}</p>}
    </div>
  );
}
