"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";

/**
 * Facilitator picks a local date/time; the browser's Date parsing of the
 * datetime-local value converts it from the facilitator's zone to a UTC
 * instant, which is what the server stores.
 */
export function ScheduleSessionForm({ groupId }: { groupId: string }) {
  const t = useTranslations("Groups");
  const router = useRouter();
  const [when, setWhen] = useState("");
  const [durationMin, setDurationMin] = useState(60);
  const [error, setError] = useState(false);
  const [pending, startTransition] = useTransition();

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        const ms = new Date(when).getTime();
        if (!Number.isFinite(ms)) return;
        startTransition(async () => {
          setError(false);
          const res = await apiFetch(`/api/v1/groups/${encodeURIComponent(groupId)}/sessions`, {
            method: "POST",
            json: { startsAtMs: ms, durationMin },
          });
          if (res.ok) {
            setWhen("");
            router.refresh();
          } else setError(true);
        });
      }}
      className="flex flex-wrap items-end gap-3"
    >
      <label className="block text-sm">
        <span className="mb-1 block text-mist">{t("sessionTimeLabel")}</span>
        <input
          type="datetime-local"
          required
          value={when}
          onChange={(e) => setWhen(e.target.value)}
          className="rounded-xl border border-line bg-canvas px-3 py-2 text-sm outline-none focus:border-brand"
        />
      </label>
      <label className="block text-sm">
        <span className="mb-1 block text-mist">{t("durationLabel")}</span>
        <select
          value={durationMin}
          onChange={(e) => setDurationMin(Number(e.target.value))}
          className="rounded-xl border border-line bg-canvas px-3 py-2 text-sm outline-none focus:border-brand"
        >
          {[45, 60, 90].map((m) => (
            <option key={m} value={m}>
              {m}
            </option>
          ))}
        </select>
      </label>
      <button
        type="submit"
        disabled={pending || !when}
        className="rounded-full bg-brand px-6 py-2 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
      >
        {t("scheduleSession")}
      </button>
      {error && (
        <p role="alert" className="text-sm text-red-700">
          {t("actionError")}
        </p>
      )}
    </form>
  );
}
