"use client";

import { dateFormatter } from "@/lib/dates";
import { useMemo, useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { MAX_WINDOWS_PER_DAY, SESSION_DURATION_MIN } from "../constants";

type Window = { weekday: number; startMinute: number; endMinute: number };
type Slot = { startMinute: number; endMinute: number };

// Weekday order follows the schema convention: 0 = Sunday … 6 = Saturday.
const WEEKDAYS = [0, 1, 2, 3, 4, 5, 6] as const;
const DEFAULT_WINDOW: Slot = { startMinute: 540, endMinute: 1020 }; // 09:00–17:00

function toTime(minute: number): string {
  return `${String(Math.floor(minute / 60)).padStart(2, "0")}:${String(minute % 60).padStart(2, "0")}`;
}

function toMinute(time: string): number {
  const [h, m] = time.split(":").map(Number);
  return h * 60 + m;
}

/** How many 50-minute sessions fit the window on the 60-minute booking grid. */
function sessionCount({ startMinute, endMinute }: Slot): number {
  return Math.max(0, Math.floor((endMinute - startMinute - SESSION_DURATION_MIN) / 60) + 1);
}

/** Overlapping windows on one day would offer the same hour twice. */
function overlapping(windows: Slot[]): boolean {
  const sorted = [...windows].sort((a, b) => a.startMinute - b.startMinute);
  return sorted.some((w, i) => i > 0 && w.startMinute < sorted[i - 1].endMinute);
}

export function AvailabilityEditor({ initial, timezone }: { initial: Window[]; timezone: string }) {
  const t = useTranslations("Availability");
  const locale = useLocale();
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<"save" | "overlap" | null>(null);
  const [days, setDays] = useState<Slot[][]>(() =>
    WEEKDAYS.map((wd) =>
      initial
        .filter((w) => w.weekday === wd)
        .map(({ startMinute, endMinute }) => ({ startMinute, endMinute }))
        .sort((a, b) => a.startMinute - b.startMinute)
    )
  );

  const weekdayName = (wd: number) =>
    // any Sunday works as an anchor for weekday names; 2026-01-04 is a Sunday
    dateFormatter(locale, { weekday: "long" }).format(
      new Date(Date.UTC(2026, 0, 4 + wd, 12))
    );

  const totalSessions = useMemo(
    () => days.flat().reduce((sum, w) => sum + sessionCount(w), 0),
    [days]
  );

  const mutate = (next: (prev: Slot[][]) => Slot[][]) => {
    setSaved(false);
    setError(null);
    setDays(next);
  };

  const addWindow = (dayIndex: number) =>
    mutate((prev) =>
      prev.map((day, i) => {
        if (i !== dayIndex || day.length >= MAX_WINDOWS_PER_DAY) return day;
        // Start the new window after the last one so it never overlaps.
        const last = day[day.length - 1];
        const start = last ? Math.min(last.endMinute + 60, 22 * 60) : DEFAULT_WINDOW.startMinute;
        const end = last ? Math.min(start + 180, 24 * 60) : DEFAULT_WINDOW.endMinute;
        return [...day, { startMinute: start, endMinute: end }];
      })
    );

  const removeWindow = (dayIndex: number, windowIndex: number) =>
    mutate((prev) => prev.map((day, i) => (i === dayIndex ? day.filter((_, j) => j !== windowIndex) : day)));

  const updateWindow = (dayIndex: number, windowIndex: number, patch: Partial<Slot>) =>
    mutate((prev) =>
      prev.map((day, i) =>
        i === dayIndex ? day.map((w, j) => (j === windowIndex ? { ...w, ...patch } : w)) : day
      )
    );

  /** Copy this day's windows onto every other weekday. */
  const copyToAll = (dayIndex: number) =>
    mutate((prev) => prev.map(() => prev[dayIndex].map((w) => ({ ...w }))));

  const clearAll = () => mutate((prev) => prev.map(() => []));

  const submit = () => {
    if (days.some(overlapping)) {
      setError("overlap");
      return;
    }
    setError(null);
    startTransition(async () => {
      const windows = days.flatMap((day, weekday) =>
        day.filter((w) => w.startMinute < w.endMinute).map((w) => ({ weekday, ...w }))
      );
      const res = await apiFetch("/api/v1/therapist/availability", {
        method: "PUT",
        json: { windows },
      });
      if (res.ok) {
        setSaved(true);
        router.refresh();
      } else {
        setError("save");
      }
    });
  };

  return (
    <section className="rounded-2xl border border-line bg-surface p-5">
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
          {t("weeklyHeading")}
        </h2>
        <button
          type="button"
          onClick={clearAll}
          className="text-sm font-medium text-mist underline-offset-4 hover:underline"
        >
          {t("clearAll")}
        </button>
      </div>
      <p className="mt-2 max-w-prose text-sm text-mist">{t("timezoneNote", { timezone })}</p>

      <ul className="mt-5 grid gap-3">
        {WEEKDAYS.map((wd, dayIndex) => {
          const day = days[dayIndex];
          const dayOverlaps = overlapping(day);
          return (
            <li key={wd} className="rounded-xl border border-line bg-canvas p-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex items-baseline gap-3">
                  <span className="text-sm font-semibold">{weekdayName(wd)}</span>
                  <span className="text-xs text-mist">
                    {day.length === 0
                      ? t("dayOff")
                      : t("sessionsAvailable", {
                          count: day.reduce((sum, w) => sum + sessionCount(w), 0),
                        })}
                  </span>
                </div>
                <div className="flex items-center gap-3">
                  {day.length > 0 && (
                    <button
                      type="button"
                      onClick={() => copyToAll(dayIndex)}
                      className="text-xs font-medium text-mist underline-offset-4 hover:underline"
                    >
                      {t("copyToAllDays")}
                    </button>
                  )}
                  {day.length < MAX_WINDOWS_PER_DAY && (
                    <button
                      type="button"
                      onClick={() => addWindow(dayIndex)}
                      className="rounded-full border border-line px-3 py-1 text-xs font-medium transition hover:bg-surface active:scale-[0.98]"
                    >
                      {day.length === 0 ? t("addHours") : t("addWindow")}
                    </button>
                  )}
                </div>
              </div>

              {day.length > 0 && (
                <ul className="mt-3 grid gap-2">
                  {day.map((w, windowIndex) => (
                    <li key={windowIndex} className="flex flex-wrap items-center gap-2">
                      <div className="flex items-center gap-2 text-sm" dir="ltr">
                        <input
                          type="time"
                          value={toTime(w.startMinute)}
                          step={1800}
                          aria-label={`${weekdayName(wd)} — ${t("from")}`}
                          onChange={(e) =>
                            updateWindow(dayIndex, windowIndex, {
                              startMinute: toMinute(e.target.value),
                            })
                          }
                          className="rounded-lg border border-line bg-surface px-2 py-1 outline-none focus:border-brand"
                        />
                        <span className="text-mist">–</span>
                        <input
                          type="time"
                          value={toTime(w.endMinute)}
                          step={1800}
                          aria-label={`${weekdayName(wd)} — ${t("to")}`}
                          onChange={(e) =>
                            updateWindow(dayIndex, windowIndex, {
                              endMinute: toMinute(e.target.value),
                            })
                          }
                          className="rounded-lg border border-line bg-surface px-2 py-1 outline-none focus:border-brand"
                        />
                      </div>
                      {w.startMinute >= w.endMinute && (
                        <span className="text-xs font-medium text-red-700">{t("invalidRange")}</span>
                      )}
                      <button
                        type="button"
                        onClick={() => removeWindow(dayIndex, windowIndex)}
                        aria-label={t("removeWindow")}
                        className="ms-auto rounded-full border border-line px-3 py-1 text-xs font-medium text-mist transition hover:bg-surface active:scale-[0.98]"
                      >
                        {t("removeWindow")}
                      </button>
                    </li>
                  ))}
                </ul>
              )}

              {dayOverlaps && (
                <p role="alert" className="mt-2 text-xs font-medium text-red-700">
                  {t("overlapError")}
                </p>
              )}
            </li>
          );
        })}
      </ul>

      <div className="mt-5 flex flex-wrap items-center gap-4">
        <button
          type="button"
          disabled={pending}
          onClick={submit}
          className="rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {pending ? t("saving") : saved ? t("savedLabel") : t("save")}
        </button>
        <p className="text-sm text-mist">{t("weeklyTotal", { count: totalSessions })}</p>
      </div>
      {error && (
        <p role="alert" className="mt-3 text-sm font-medium text-red-700">
          {error === "overlap" ? t("overlapError") : t("saveError")}
        </p>
      )}
    </section>
  );
}
