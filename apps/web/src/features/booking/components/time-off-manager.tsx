"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";

type TimeOffRange = { id: string; startDate: string; endDate: string; note: string | null };

export function TimeOffManager({
  ranges,
  today,
}: {
  ranges: TimeOffRange[];
  /** "yyyy-MM-dd" in the therapist's zone, from the server so SSR matches. */
  today: string;
}) {
  const t = useTranslations("Availability");
  const locale = useLocale();
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [startDate, setStartDate] = useState("");
  const [endDate, setEndDate] = useState("");
  const [note, setNote] = useState("");
  const [error, setError] = useState<"add" | "range" | null>(null);

  const formatDate = (iso: string) => {
    const [y, m, d] = iso.split("-").map(Number);
    return dateFormatter(locale, {
      year: "numeric",
      month: "short",
      day: "numeric",
    }).format(new Date(Date.UTC(y, m - 1, d, 12)));
  };

  const submit = () => {
    if (!startDate) return;
    // A blank end date means a single day off.
    const end = endDate || startDate;
    if (end < startDate) {
      setError("range");
      return;
    }
    setError(null);
    startTransition(async () => {
      const res = await apiFetch("/api/v1/therapist/time-off", {
        method: "POST",
        json: { startDate, endDate: end, note: note.trim() || undefined },
      });
      if (res.ok) {
        setStartDate("");
        setEndDate("");
        setNote("");
        router.refresh();
      } else {
        setError("add");
      }
    });
  };

  const remove = (id: string) => {
    startTransition(async () => {
      const res = await apiFetch(`/api/v1/therapist/time-off/${encodeURIComponent(id)}`, {
        method: "DELETE",
      });
      if (res.ok) router.refresh();
      else setError("add");
    });
  };

  return (
    <section className="rounded-2xl border border-line bg-surface p-5">
      <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
        {t("timeOffHeading")}
      </h2>
      <p className="mt-2 max-w-prose text-sm text-mist">{t("timeOffHint")}</p>

      {ranges.length > 0 && (
        <ul className="mt-4 grid gap-2">
          {ranges.map((r) => (
            <li
              key={r.id}
              className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-line bg-canvas px-4 py-3"
            >
              <div className="text-sm">
                <span className="font-medium">
                  {r.startDate === r.endDate
                    ? formatDate(r.startDate)
                    : `${formatDate(r.startDate)} – ${formatDate(r.endDate)}`}
                </span>
                {r.note && <span className="ms-2 text-mist">{r.note}</span>}
              </div>
              <button
                type="button"
                onClick={() => remove(r.id)}
                disabled={pending}
                className="rounded-full border border-line px-3 py-1 text-xs font-medium text-mist transition hover:bg-surface active:scale-[0.98] disabled:opacity-50"
              >
                {t("timeOffRemove")}
              </button>
            </li>
          ))}
        </ul>
      )}

      <div className="mt-4 flex flex-wrap items-end gap-3">
        <label className="grid gap-1 text-xs font-medium text-mist">
          {t("timeOffFrom")}
          <input
            type="date"
            value={startDate}
            min={today}
            onChange={(e) => {
              setStartDate(e.target.value);
              setError(null);
            }}
            className="rounded-xl border border-line bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-brand"
          />
        </label>
        <label className="grid gap-1 text-xs font-medium text-mist">
          {t("timeOffTo")}
          <input
            type="date"
            value={endDate}
            min={startDate || today}
            onChange={(e) => {
              setEndDate(e.target.value);
              setError(null);
            }}
            className="rounded-xl border border-line bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-brand"
          />
        </label>
        <label className="grid flex-1 gap-1 text-xs font-medium text-mist">
          {t("timeOffNote")}
          <input
            type="text"
            value={note}
            maxLength={80}
            placeholder={t("timeOffNotePlaceholder")}
            onChange={(e) => setNote(e.target.value)}
            className="min-w-40 rounded-xl border border-line bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-brand"
          />
        </label>
        <button
          type="button"
          onClick={submit}
          disabled={pending || !startDate}
          className="rounded-full bg-brand px-6 py-2 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("timeOffAdd")}
        </button>
      </div>

      {error && (
        <p role="alert" className="mt-3 text-sm font-medium text-red-700">
          {error === "range" ? t("timeOffRangeError") : t("saveError")}
        </p>
      )}
    </section>
  );
}
