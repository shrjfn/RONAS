"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";

export function CalendarFeedLink({ url }: { url: string }) {
  const t = useTranslations("Sessions");
  const [copied, setCopied] = useState(false);

  return (
    <div className="mt-4 flex flex-wrap items-center gap-3 text-sm">
      <span className="text-mist">{t("calendarFeedHint")}</span>
      <button
        type="button"
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(url);
            setCopied(true);
            setTimeout(() => setCopied(false), 2000);
          } catch {
            // clipboard unavailable — the href below still works
          }
        }}
        className="rounded-full border border-line px-4 py-1.5 font-medium transition hover:bg-canvas active:scale-[0.98]"
      >
        {copied ? t("calendarFeedCopied") : t("calendarFeedCopy")}
      </button>
      <a href={url} className="text-brand underline">
        {t("calendarFeedDownload")}
      </a>
    </div>
  );
}
