"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";

export type BusyBlockRow = {
  id: string;
  date: string;
  startMinute: number;
  endMinute: number;
  reason: "own_client" | "other_clinic" | "other";
  note: string | null;
};

const REASONS = ["own_client", "other_clinic", "other"] as const;

/** Message keys for everything that can go wrong adding a block. */
type ErrorKey =
  | "busyRangeError"
  | "busyOverlapError"
  | "busyPastError"
  | "busyTooManyError"
  | "saveError";

const DEFAULT_START = 600; // 10:00
const DEFAULT_END = 720; // 12:00

function toTime(minute: number): string {
  return `${String(Math.floor(minute / 60)).padStart(2, "0")}:${String(minute % 60).padStart(2, "0")}`;
}

function toMinute(time: string): number {
  const [h, m] = time.split(":").map(Number);
  return h * 60 + m;
}

/**
 * Hours the therapist fills in by hand as taken — a client they see privately,
 * a shift at another clinic. The times are wall-clock in the therapist's own
 * timezone; clients simply stop seeing those slots.
 */
export function BusyBlockManager({
  blocks,
  today,
  timezone,
}: {
  blocks: BusyBlockRow[];
  /** "yyyy-MM-dd" in the therapist's zone, from the server so SSR matches. */
  today: string;
  timezone: string;
}) {
  const t = useTranslations("Availability");
  const locale = useLocale();
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [date, setDate] = useState("");
  const [startMinute, setStartMinute] = useState(DEFAULT_START);
  const [endMinute, setEndMinute] = useState(DEFAULT_END);
  const [reason, setReason] = useState<(typeof REASONS)[number]>("own_client");
  const [note, setNote] = useState("");
  const [error, setError] = useState<ErrorKey | null>(null);
  const [bookedInside, setBookedInside] = useState(0);

  const formatDate = (iso: string) => {
    const [y, m, d] = iso.split("-").map(Number);
    return dateFormatter(locale, {
      weekday: "short",
      month: "short",
      day: "numeric",
    }).format(new Date(Date.UTC(y, m - 1, d, 12)));
  };

  // Digits follow the active locale (Persian digits under fa) — the anchor
  // date is irrelevant, only the wall-clock minutes are shown.
  const formatTime = (minute: number) =>
    dateFormatter(locale, { hour: "2-digit", minute: "2-digit", timeZone: "UTC" }).format(
      new Date(Date.UTC(2026, 0, 1, Math.floor(minute / 60), minute % 60))
    );

  const reasonLabel = (r: BusyBlockRow["reason"]) =>
    r === "own_client"
      ? t("busyReasonOwnClient")
      : r === "other_clinic"
        ? t("busyReasonOtherClinic")
        : t("busyReasonOther");

  const submit = () => {
    if (!date) return;
    if (startMinute >= endMinute) {
      setError("busyRangeError");
      return;
    }
    setError(null);
    setBookedInside(0);
    startTransition(async () => {
      const res = await apiFetch<{ bookedInside: number }>("/api/v1/therapist/busy-blocks", {
        method: "POST",
        json: {
          date,
          startMinute,
          endMinute,
          reason,
          note: note.trim() || undefined,
        },
      });
      if (res.ok) {
        setNote("");
        setBookedInside(res.bookedInside);
        router.refresh();
      } else if (res.error === "overlap") {
        setError("busyOverlapError");
      } else if (res.error === "past") {
        setError("busyPastError");
      } else if (res.error === "too_many") {
        setError("busyTooManyError");
      } else {
        setError("saveError");
      }
    });
  };

  const remove = (id: string) => {
    setBookedInside(0);
    startTransition(async () => {
      const res = await apiFetch(`/api/v1/therapist/busy-blocks/${encodeURIComponent(id)}`, {
        method: "DELETE",
      });
      if (res.ok) router.refresh();
      else setError("saveError");
    });
  };

  return (
    <section className="rounded-2xl border border-line bg-surface p-5">
      <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
        {t("busyHeading")}
      </h2>
      <p className="mt-2 max-w-prose text-sm text-mist">{t("busyHint")}</p>
      <p className="mt-1 max-w-prose text-xs text-mist">{t("timezoneNote", { timezone })}</p>

      {blocks.length === 0 ? (
        <p className="mt-4 text-sm text-mist">{t("busyEmpty")}</p>
      ) : (
        <ul className="mt-4 grid gap-2">
          {blocks.map((b) => (
            <li
              key={b.id}
              className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-line bg-canvas px-4 py-3"
            >
              <div className="text-sm">
                <span className="font-medium">{formatDate(b.date)}</span>
                <span className="ms-2 text-mist" dir="ltr">
                  {formatTime(b.startMinute)}–{formatTime(b.endMinute)}
                </span>
                <span className="ms-2 rounded-full border border-line px-2 py-0.5 text-xs text-mist">
                  {reasonLabel(b.reason)}
                </span>
                {b.note && <span className="ms-2 text-mist">{b.note}</span>}
              </div>
              <button
                type="button"
                onClick={() => remove(b.id)}
                disabled={pending}
                className="rounded-full border border-line px-3 py-1 text-xs font-medium text-mist transition hover:bg-surface active:scale-[0.98] disabled:opacity-50"
              >
                {t("busyRemove")}
              </button>
            </li>
          ))}
        </ul>
      )}

      <div className="mt-4 flex flex-wrap items-end gap-3">
        <label className="grid gap-1 text-xs font-medium text-mist">
          {t("busyDate")}
          <input
            type="date"
            value={date}
            min={today}
            onChange={(e) => {
              setDate(e.target.value);
              setError(null);
            }}
            className="rounded-xl border border-line bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-brand"
          />
        </label>
        <label className="grid gap-1 text-xs font-medium text-mist">
          {t("busyFrom")}
          <input
            type="time"
            step={1800}
            value={toTime(startMinute)}
            onChange={(e) => {
              setStartMinute(toMinute(e.target.value));
              setError(null);
            }}
            dir="ltr"
            className="rounded-xl border border-line bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-brand"
          />
        </label>
        <label className="grid gap-1 text-xs font-medium text-mist">
          {t("busyTo")}
          <input
            type="time"
            step={1800}
            value={toTime(endMinute)}
            onChange={(e) => {
              setEndMinute(toMinute(e.target.value));
              setError(null);
            }}
            dir="ltr"
            className="rounded-xl border border-line bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-brand"
          />
        </label>
        <label className="grid gap-1 text-xs font-medium text-mist">
          {t("busyReason")}
          <select
            value={reason}
            onChange={(e) => setReason(e.target.value as (typeof REASONS)[number])}
            className="rounded-xl border border-line bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-brand"
          >
            {REASONS.map((r) => (
              <option key={r} value={r}>
                {reasonLabel(r)}
              </option>
            ))}
          </select>
        </label>
        <label className="grid flex-1 gap-1 text-xs font-medium text-mist">
          {t("busyNote")}
          <input
            type="text"
            value={note}
            maxLength={80}
            placeholder={t("busyNotePlaceholder")}
            onChange={(e) => setNote(e.target.value)}
            className="min-w-40 rounded-xl border border-line bg-canvas px-3 py-2 text-sm text-ink outline-none focus:border-brand"
          />
        </label>
        <button
          type="button"
          onClick={submit}
          disabled={pending || !date}
          className="rounded-full bg-brand px-6 py-2 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("busyAdd")}
        </button>
      </div>

      {error && (
        <p role="alert" className="mt-3 text-sm font-medium text-red-700">
          {t(error)}
        </p>
      )}
      {bookedInside > 0 && (
        <p role="status" className="mt-3 text-sm font-medium text-ink">
          {t("busyBookedWarning", { count: bookedInside })}
        </p>
      )}
    </section>
  );
}
