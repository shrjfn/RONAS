"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { saveAvailability } from "../actions";

type Window = { weekday: number; startMinute: number; endMinute: number };

// Weekday order follows the schema convention: 0 = Sunday … 6 = Saturday.
const WEEKDAYS = [0, 1, 2, 3, 4, 5, 6] as const;

function toTime(minute: number): string {
  return `${String(Math.floor(minute / 60)).padStart(2, "0")}:${String(minute % 60).padStart(2, "0")}`;
}

function toMinute(time: string): number {
  const [h, m] = time.split(":").map(Number);
  return h * 60 + m;
}

export function AvailabilityEditor({ initial, timezone }: { initial: Window[]; timezone: string }) {
  const t = useTranslations("Availability");
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState(false);
  // one window per weekday (MVP); null = day off
  const [days, setDays] = useState<(Omit<Window, "weekday"> | null)[]>(() =>
    WEEKDAYS.map((wd) => {
      const w = initial.find((x) => x.weekday === wd);
      return w ? { startMinute: w.startMinute, endMinute: w.endMinute } : null;
    })
  );

  const weekdayName = (wd: number) =>
    // any Sunday works as an anchor for weekday names; 2026-01-04 is a Sunday
    new Intl.DateTimeFormat(undefined, { weekday: "long" }).format(
      new Date(Date.UTC(2026, 0, 4 + wd, 12))
    );

  const update = (i: number, patch: Partial<Omit<Window, "weekday">> | null) => {
    setSaved(false);
    setDays((d) =>
      d.map((w, j) =>
        j === i ? (patch === null ? null : { startMinute: 540, endMinute: 1020, ...w, ...patch }) : w
      )
    );
  };

  const submit = () => {
    setError(false);
    startTransition(async () => {
      const windows = days.flatMap((w, wd) =>
        w && w.startMinute < w.endMinute ? [{ weekday: wd, ...w }] : []
      );
      const res = await saveAvailability({ windows });
      if (res.ok) {
        setSaved(true);
        router.refresh();
      } else {
        setError(true);
      }
    });
  };

  return (
    <div className="w-full max-w-xl">
      <p className="text-sm text-mist">{t("timezoneNote", { timezone })}</p>
      <ul className="mt-6 grid gap-3">
        {WEEKDAYS.map((wd, i) => {
          const w = days[i];
          return (
            <li
              key={wd}
              className="flex flex-wrap items-center justify-between gap-3 rounded-2xl bg-surface p-4 ring-1 ring-line"
            >
              <label className="flex items-center gap-3 text-sm font-medium">
                <input
                  type="checkbox"
                  checked={w !== null}
                  onChange={(e) => update(i, e.target.checked ? {} : null)}
                  className="size-4 accent-[var(--color-brand,#3a5a40)]"
                />
                {weekdayName(wd)}
              </label>
              {w && (
                <div className="flex items-center gap-2 text-sm" dir="ltr">
                  <input
                    type="time"
                    value={toTime(w.startMinute)}
                    step={1800}
                    aria-label={t("from")}
                    onChange={(e) => update(i, { startMinute: toMinute(e.target.value) })}
                    className="rounded-lg border border-line bg-canvas px-2 py-1"
                  />
                  <span className="text-mist">–</span>
                  <input
                    type="time"
                    value={toTime(w.endMinute)}
                    step={1800}
                    aria-label={t("to")}
                    onChange={(e) => update(i, { endMinute: toMinute(e.target.value) })}
                    className="rounded-lg border border-line bg-canvas px-2 py-1"
                  />
                </div>
              )}
            </li>
          );
        })}
      </ul>
      {error && (
        <p role="alert" className="mt-4 text-sm font-medium text-red-700">
          {t("saveError")}
        </p>
      )}
      <button
        type="button"
        disabled={pending}
        onClick={submit}
        className="mt-6 rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
      >
        {pending ? t("saving") : saved ? t("savedLabel") : t("save")}
      </button>
    </div>
  );
}
