"use client";

import { useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";

type Provider = "google" | "outlook";

/** Connect/disconnect Google & Outlook calendar sync (PRD 4.2). */
export function CalendarConnections({
  available,
  connected,
}: {
  available: Provider[];
  connected: Provider[];
}) {
  const t = useTranslations("CalendarSync");
  const router = useRouter();
  const [pending, startTransition] = useTransition();

  if (available.length === 0) return null;

  return (
    <div className="mt-4 flex flex-wrap items-center gap-3">
      <span className="text-sm text-mist">{t("label")}</span>
      {available.map((provider) => {
        const isConnected = connected.includes(provider);
        return isConnected ? (
          <button
            key={provider}
            type="button"
            disabled={pending}
            onClick={() =>
              startTransition(async () => {
                await apiFetch(`/api/v1/calendar/connections/${provider}`, { method: "DELETE" });
                router.refresh();
              })
            }
            className="rounded-full border border-line px-4 py-1.5 text-sm font-medium transition hover:bg-canvas active:scale-[0.98] disabled:opacity-50"
          >
            {t("disconnect", { provider: t(`provider_${provider}`) })}
          </button>
        ) : (
          <a
            key={provider}
            href={`/api/calendar-sync/${provider}/start`}
            className="rounded-full border border-line px-4 py-1.5 text-sm font-medium transition hover:bg-canvas active:scale-[0.98]"
          >
            {t("connect", { provider: t(`provider_${provider}`) })}
          </a>
        );
      })}
    </div>
  );
}
