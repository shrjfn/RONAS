"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { MAX_CANCELLATION_WINDOW_HOURS } from "../policy";

export function CancellationPolicyForm({ initialWindowHours }: { initialWindowHours: number }) {
  const t = useTranslations("Availability");
  const [hours, setHours] = useState(initialWindowHours);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState(false);
  const [pending, startTransition] = useTransition();

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        startTransition(async () => {
          setSaved(false);
          setError(false);
          const res = await apiFetch("/api/v1/therapist/cancellation-policy", {
            method: "PUT",
            json: { windowHours: hours },
          });
          if (res.ok) setSaved(true);
          else setError(true);
        });
      }}
      className="rounded-2xl border border-line bg-surface p-5"
    >
      <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
        {t("policyHeading")}
      </h2>
      <p className="mt-2 max-w-prose text-sm text-mist">{t("policyHint")}</p>
      <div className="mt-4 flex flex-wrap items-center gap-3">
        <label className="flex items-center gap-2 text-sm">
          <input
            type="number"
            min={0}
            max={MAX_CANCELLATION_WINDOW_HOURS}
            value={hours}
            onChange={(e) => setHours(Number(e.target.value))}
            aria-label={t("policyHoursLabel")}
            className="w-24 rounded-xl border border-line bg-canvas px-3 py-2 text-sm outline-none focus:border-brand"
          />
          <span>{t("policyHoursLabel")}</span>
        </label>
        <button
          type="submit"
          disabled={pending}
          className="rounded-full bg-brand px-6 py-2 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("policySave")}
        </button>
        {saved && <p className="text-sm text-brand">{t("policySaved")}</p>}
        {error && (
          <p role="alert" className="text-sm text-red-700">
            {t("policyError")}
          </p>
        )}
      </div>
    </form>
  );
}
