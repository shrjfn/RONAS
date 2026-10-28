"use client";

import { useMemo, useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";

/**
 * Zones the platform's therapists actually work from, plus whatever the
 * browser reports and whatever is already saved — so the list is short but
 * never omits the therapist's own zone.
 */
const COMMON_ZONES = [
  "Europe/London",
  "Europe/Berlin",
  "Europe/Paris",
  "Europe/Stockholm",
  "Europe/Amsterdam",
  "Asia/Tehran",
  "Asia/Dubai",
  "Asia/Istanbul",
  "America/New_York",
  "America/Chicago",
  "America/Denver",
  "America/Los_Angeles",
  "America/Toronto",
  "Australia/Sydney",
  "UTC",
];

export function TimezoneForm({ current }: { current: string }) {
  const t = useTranslations("Availability");
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [timezone, setTimezone] = useState(current);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState(false);

  const zones = useMemo(() => {
    const detected = Intl.DateTimeFormat().resolvedOptions().timeZone;
    return [...new Set([current, detected, ...COMMON_ZONES].filter(Boolean))].sort();
  }, [current]);

  // Current local time in the selected zone — the fastest way to confirm the
  // choice is right before saving.
  const preview = useMemo(() => {
    try {
      return new Intl.DateTimeFormat("en-GB", {
        timeZone: timezone,
        hour: "2-digit",
        minute: "2-digit",
      }).format(new Date());
    } catch {
      return null;
    }
  }, [timezone]);

  return (
    <section className="rounded-2xl border border-line bg-surface p-5">
      <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
        {t("timezoneHeading")}
      </h2>
      <p className="mt-2 max-w-prose text-sm text-mist">{t("timezoneHint")}</p>
      <div className="mt-4 flex flex-wrap items-center gap-3">
        <select
          value={timezone}
          aria-label={t("timezoneHeading")}
          onChange={(e) => {
            setTimezone(e.target.value);
            setSaved(false);
            setError(false);
          }}
          className="rounded-xl border border-line bg-canvas px-3 py-2 text-sm outline-none focus:border-brand"
        >
          {zones.map((z) => (
            <option key={z} value={z}>
              {z.replace(/_/g, " ")}
            </option>
          ))}
        </select>
        {preview && (
          <span className="text-sm text-mist" dir="ltr">
            {t("timezoneNow", { time: preview })}
          </span>
        )}
        <button
          type="button"
          disabled={pending || timezone === current}
          onClick={() =>
            startTransition(async () => {
              const res = await apiFetch("/api/v1/therapist/timezone", {
                method: "PUT",
                json: { timezone },
              });
              if (res.ok) {
                setSaved(true);
                router.refresh();
              } else {
                setError(true);
              }
            })
          }
          className="rounded-full bg-brand px-6 py-2 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("timezoneSave")}
        </button>
        {saved && <p className="text-sm text-brand">{t("policySaved")}</p>}
        {error && (
          <p role="alert" className="text-sm text-red-700">
            {t("saveError")}
          </p>
        )}
      </div>
    </section>
  );
}
