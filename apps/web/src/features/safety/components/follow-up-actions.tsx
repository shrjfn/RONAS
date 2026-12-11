"use client";

import { useId, useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { useRouter } from "@/i18n/navigation";
import type { SafetyOutcome } from "../types";

/**
 * Claim and close for one open follow-up. Closing needs an outcome code; there
 * is no free-text note, so nothing clinical is written here.
 */
export function FollowUpActions({
  id,
  outcomes,
  claimed,
}: Readonly<{ id: string; outcomes: SafetyOutcome[]; claimed: boolean }>) {
  const t = useTranslations("Admin.safety");
  const router = useRouter();
  const selectId = useId();
  const [outcome, setOutcome] = useState<SafetyOutcome | "">("");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  function post(path: string, json: Record<string, string>) {
    setError(null);
    startTransition(async () => {
      const res = await apiFetch(`/api/v1/admin/safety/${id}/${path}`, { method: "POST", json });
      if (!res.ok) {
        setError(t(res.error === "closed" ? "errorClosed" : res.error === "forbidden" ? "errorForbidden" : "errorGeneric"));
        return;
      }
      router.refresh();
    });
  }

  return (
    <div className="flex flex-wrap items-end gap-3">
      {!claimed && (
        <button
          type="button"
          disabled={pending}
          onClick={() => post("claim", {})}
          className="btn btn-outline px-4 py-2 text-sm disabled:opacity-50"
        >
          {t("claim")}
        </button>
      )}
      <label htmlFor={selectId} className="sr-only">
        {t("outcomeLabel")}
      </label>
      <select
        id={selectId}
        value={outcome}
        onChange={(e) => setOutcome(e.target.value as SafetyOutcome | "")}
        className="rounded-card border border-line bg-surface px-3 py-2 text-sm"
      >
        <option value="">{t("outcomeLabel")}</option>
        {outcomes.map((o) => (
          <option key={o} value={o}>
            {t(`outcome.${o}`)}
          </option>
        ))}
      </select>
      <button
        type="button"
        disabled={pending || outcome === ""}
        onClick={() => outcome && post("close", { outcome })}
        className="btn btn-primary px-4 py-2 text-sm disabled:opacity-50"
      >
        {t("close")}
      </button>
      {error && (
        <p role="alert" className="w-full text-sm font-medium text-danger-ink">
          {error}
        </p>
      )}
    </div>
  );
}
