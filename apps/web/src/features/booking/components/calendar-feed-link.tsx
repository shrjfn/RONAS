"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";

/**
 * The private calendar (ICS) address (audit J-09). Only its hash is stored, so
 * the address is shown once, right after it is made. Making a new one retires
 * the old; turning it off stops it. A password reset turns it off as well.
 */
export function CalendarFeedLink({ active: initial, origin }: Readonly<{ active: boolean; origin: string }>) {
  const t = useTranslations("Sessions");
  const [active, setActive] = useState(initial);
  const [url, setUrl] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState(false);
  const [pending, startTransition] = useTransition();

  function create() {
    setError(false);
    startTransition(async () => {
      const res = await apiFetch<{ token: string }>("/api/v1/calendar/feed-token", { method: "POST" });
      if (!res.ok) {
        setError(true);
        return;
      }
      setUrl(`${origin}/api/calendar/${res.token}`);
      setActive(true);
    });
  }

  function turnOff() {
    setError(false);
    startTransition(async () => {
      const res = await apiFetch("/api/v1/calendar/feed-token", { method: "DELETE" });
      if (!res.ok) {
        setError(true);
        return;
      }
      setUrl(null);
      setActive(false);
    });
  }

  const button =
    "rounded-full border border-line px-4 py-1.5 font-medium transition hover:bg-canvas active:scale-[0.98] disabled:opacity-50";

  return (
    <div className="mt-4 space-y-3 text-sm">
      <p className="text-mist">{t("calendarFeedHint")}</p>
      {url ? (
        <div className="space-y-2">
          <p className="font-medium">{t("calendarFeedShownOnce")}</p>
          <div className="flex flex-wrap items-center gap-3">
            <code dir="ltr" className="max-w-full truncate rounded-card bg-canvas px-3 py-1.5 text-xs">
              {url}
            </code>
            <button
              type="button"
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText(url);
                  setCopied(true);
                  setTimeout(() => setCopied(false), 2000);
                } catch {
                  // clipboard unavailable: the address is on screen to select
                }
              }}
              className={button}
            >
              {copied ? t("calendarFeedCopied") : t("calendarFeedCopy")}
            </button>
            <a href={url} className="text-brand underline">
              {t("calendarFeedDownload")}
            </a>
          </div>
        </div>
      ) : (
        active && <p>{t("calendarFeedActive")}</p>
      )}
      <div className="flex flex-wrap gap-3">
        <button type="button" disabled={pending} onClick={create} className={button}>
          {active ? t("calendarFeedReplace") : t("calendarFeedCreate")}
        </button>
        {active && (
          <button type="button" disabled={pending} onClick={turnOff} className={`${button} text-danger-ink`}>
            {t("calendarFeedOff")}
          </button>
        )}
      </div>
      {active && !url && <p className="text-xs text-mist">{t("calendarFeedReplaceHint")}</p>}
      {error && (
        <p role="alert" className="font-medium text-danger-ink">
          {t("calendarFeedError")}
        </p>
      )}
    </div>
  );
}
