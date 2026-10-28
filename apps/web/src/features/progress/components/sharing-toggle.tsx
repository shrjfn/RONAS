"use client";

import { useTransition, useOptimistic } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";

/** Client-controlled switch for sharing progress with the selected therapist. */
export function SharingToggle({ sharing }: { sharing: boolean }) {
  const t = useTranslations("Progress");
  const [pending, startTransition] = useTransition();
  const [optimistic, setOptimistic] = useOptimistic(sharing);

  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div>
        <p className="text-sm font-medium">{t("sharingLabel")}</p>
        <p className="mt-0.5 text-xs text-mist">{t("sharingHint")}</p>
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={optimistic}
        aria-label={t("sharingLabel")}
        disabled={pending}
        onClick={() =>
          startTransition(async () => {
            setOptimistic(!optimistic);
            await apiFetch("/api/v1/progress/sharing", { method: "PUT", json: { share: !optimistic } });
          })
        }
        className={`relative h-7 w-12 rounded-full transition ${
          optimistic ? "bg-brand" : "bg-line"
        }`}
      >
        <span
          className={`absolute top-1 h-5 w-5 rounded-full bg-canvas transition-all ${
            optimistic ? "start-6" : "start-1"
          }`}
        />
      </button>
    </div>
  );
}
