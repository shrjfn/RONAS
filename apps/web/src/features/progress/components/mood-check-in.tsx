"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";

const SCORES = [1, 2, 3, 4, 5] as const;
const EMOJI: Record<number, string> = { 1: "😞", 2: "😕", 3: "😐", 4: "🙂", 5: "😊" };

export function MoodCheckIn() {
  const t = useTranslations("Progress");
  const router = useRouter();
  const [score, setScore] = useState<number | null>(null);
  const [note, setNote] = useState("");
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState(false);
  const [pending, startTransition] = useTransition();

  function submit() {
    if (!score) return;
    startTransition(async () => {
      const res = await apiFetch("/api/v1/progress/mood", {
        method: "POST",
        json: { score, note: note || undefined },
      });
      if (res.ok) {
        setSaved(true);
        setScore(null);
        setNote("");
        router.refresh();
      } else {
        setError(true);
      }
    });
  }

  return (
    <div className="rounded-2xl border border-line bg-surface p-5">
      <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
        {t("checkInHeading")}
      </h2>
      <div className="mt-4 flex gap-2" role="radiogroup" aria-label={t("checkInHeading")}>
        {SCORES.map((s) => (
          <button
            key={s}
            type="button"
            role="radio"
            aria-checked={score === s}
            aria-label={t(`mood${s}`)}
            onClick={() => {
              setScore(s);
              setSaved(false);
            }}
            className={`flex h-12 w-12 items-center justify-center rounded-full border text-2xl transition active:scale-[0.95] ${
              score === s ? "border-brand bg-brand-soft" : "border-line hover:bg-canvas"
            }`}
          >
            {EMOJI[s]}
          </button>
        ))}
      </div>
      <textarea
        value={note}
        onChange={(e) => setNote(e.target.value)}
        maxLength={1000}
        rows={2}
        placeholder={t("notePlaceholder")}
        aria-label={t("notePlaceholder")}
        className="mt-4 w-full rounded-xl border border-line bg-canvas p-3 text-sm outline-none focus:border-brand"
      />
      <div className="mt-3 flex items-center gap-3">
        <button
          type="button"
          onClick={submit}
          disabled={!score || pending}
          className="rounded-full bg-brand px-6 py-2 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("checkInButton")}
        </button>
        {saved && <p className="text-sm text-brand">{t("checkInSaved")}</p>}
        {error && (
          <p role="alert" className="text-sm text-red-700">
            {t("checkInError")}
          </p>
        )}
      </div>
    </div>
  );
}
