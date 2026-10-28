"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { IconCheck } from "@/components/icons";
import { apiFetch } from "@/lib/api";
import { CrisisNotice } from "./crisis-notice";

const POINTS = ["one", "two", "three"] as const;

/**
 * The step between intake and matching: a free 15-minute intro session, or
 * skip it. Both answers are recorded and both continue to the matches — the
 * skip is a real choice, not a dismissal, so it gets the same weight on the
 * page rather than being hidden as fine print.
 */
export function IntroSessionOffer() {
  const t = useTranslations("Onboarding.intro");
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [choosing, setChoosing] = useState<"claim" | "skip" | null>(null);
  const [error, setError] = useState(false);

  function choose(optIn: boolean) {
    setError(false);
    setChoosing(optIn ? "claim" : "skip");
    startTransition(async () => {
      const result = await apiFetch("/api/v1/me/intro-offer", { method: "POST", json: { optIn } });
      if (!result.ok) {
        setError(true);
        setChoosing(null);
        return;
      }
      router.push("/matches");
    });
  }

  return (
    <div className="w-full">
      <span className="eyebrow">{t("eyebrow")}</span>
      <h2 className="display mt-3 text-3xl text-balance">{t("title")}</h2>
      <p className="mt-3 leading-relaxed text-mist">{t("body")}</p>

      <ul className="mt-8 space-y-3">
        {POINTS.map((key) => (
          <li key={key} className="flex items-start gap-3">
            <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-brand-tint text-brand-deep">
              <IconCheck size={11} />
            </span>
            <span className="text-sm text-mist">{t(`points.${key}`)}</span>
          </li>
        ))}
      </ul>

      {error && (
        <p role="alert" className="mt-6 text-sm font-medium text-red-700 dark:text-red-400">
          {t("error")}
        </p>
      )}

      <div className="mt-10 flex flex-wrap items-center gap-3 border-t border-line pt-6">
        <button
          type="button"
          onClick={() => choose(true)}
          disabled={pending}
          className="btn btn-primary px-8 py-3 text-sm disabled:pointer-events-none disabled:opacity-50 disabled:shadow-none"
        >
          {pending && choosing === "claim" ? t("saving") : t("claim")}
        </button>
        <button
          type="button"
          onClick={() => choose(false)}
          disabled={pending}
          className="btn btn-outline px-6 py-3 text-sm disabled:pointer-events-none disabled:opacity-50"
        >
          {pending && choosing === "skip" ? t("saving") : t("skip")}
        </button>
      </div>
      <p className="mt-4 text-sm text-mist">{t("footnote")}</p>

      <CrisisNotice className="mt-8" />
    </div>
  );
}
