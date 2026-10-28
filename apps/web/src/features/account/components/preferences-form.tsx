"use client";

import { useId, useMemo, useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";

/**
 * Zones the diaspora actually lives in, plus whatever the browser reports and
 * whatever is already saved — a short list that can never omit the client's
 * own zone.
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

export type PreferencesValues = {
  timezone: string;
  preferredLocale: "fa" | "en";
  shareProgressWithTherapist: boolean;
};

export function PreferencesForm({ initial }: { initial: PreferencesValues }) {
  const t = useTranslations("Account");
  const router = useRouter();
  const fieldId = useId();
  const [pending, startTransition] = useTransition();

  const [timezone, setTimezone] = useState(initial.timezone);
  const [preferredLocale, setPreferredLocale] = useState(initial.preferredLocale);
  const [sharing, setSharing] = useState(initial.shareProgressWithTherapist);
  const [state, setState] = useState<"idle" | "saved" | "error">("idle");

  const zones = useMemo(() => {
    const detected = Intl.DateTimeFormat().resolvedOptions().timeZone;
    return [...new Set([initial.timezone, detected, ...COMMON_ZONES].filter(Boolean))].sort();
  }, [initial.timezone]);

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

  const field =
    "mt-1.5 w-full rounded-btn border border-line bg-canvas px-3 py-2.5 text-sm outline-none transition focus:border-brand";

  return (
    <form
      className="space-y-8"
      onSubmit={(e) => {
        e.preventDefault();
        startTransition(async () => {
          setState("idle");
          const res = await apiFetch("/api/v1/me/preferences", {
            method: "PATCH",
            json: { timezone, preferredLocale, shareProgressWithTherapist: sharing },
          });
          if (res.ok) {
            setState("saved");
            router.refresh();
          } else {
            setState("error");
          }
        });
      }}
    >
      <div className="grid gap-5 sm:grid-cols-2">
        <div>
          <label className="text-sm font-medium" htmlFor={`${fieldId}-tz`}>
            {t("timezoneLabel")}
          </label>
          <select
            id={`${fieldId}-tz`}
            value={timezone}
            onChange={(e) => setTimezone(e.target.value)}
            className={field}
          >
            {zones.map((z) => (
              <option key={z} value={z}>
                {z.replace(/_/g, " ")}
              </option>
            ))}
          </select>
          <p className="mt-1.5 text-xs text-mist">
            {t("timezoneHint")}
            {preview && (
              <>
                {" · "}
                <span dir="ltr">{preview}</span>
              </>
            )}
          </p>
        </div>

        <div>
          <label className="text-sm font-medium" htmlFor={`${fieldId}-locale`}>
            {t("localeLabel")}
          </label>
          <select
            id={`${fieldId}-locale`}
            value={preferredLocale}
            onChange={(e) => setPreferredLocale(e.target.value as "fa" | "en")}
            className={field}
          >
            <option value="fa">{t("localeFa")}</option>
            <option value="en">{t("localeEn")}</option>
          </select>
          <p className="mt-1.5 text-xs text-mist">{t("localeHint")}</p>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-4 rounded-card border border-line bg-canvas p-4">
        <div className="max-w-prose">
          <p className="text-sm font-medium">{t("sharingLabel")}</p>
          <p className="mt-0.5 text-xs text-mist">{t("sharingHint")}</p>
        </div>
        <button
          type="button"
          role="switch"
          aria-checked={sharing}
          aria-label={t("sharingLabel")}
          onClick={() => setSharing((v) => !v)}
          className={`relative h-7 w-12 shrink-0 rounded-full transition ${
            sharing ? "bg-brand" : "bg-line-strong"
          }`}
        >
          <span
            className={`absolute top-1 h-5 w-5 rounded-full bg-surface transition-all ${
              sharing ? "start-6" : "start-1"
            }`}
          />
        </button>
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <button
          type="submit"
          disabled={pending}
          className="btn btn-primary px-7 py-2.5 text-sm disabled:opacity-50"
        >
          {pending ? t("saving") : t("save")}
        </button>
        {state === "saved" && (
          <p role="status" className="text-sm font-medium text-brand-deep">
            {t("saved")}
          </p>
        )}
        {state === "error" && (
          <p role="alert" className="text-sm text-red-700 dark:text-red-400">
            {t("saveError")}
          </p>
        )}
      </div>
    </form>
  );
}
