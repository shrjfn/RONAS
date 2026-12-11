"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { VETTING_STEPS, isStepActionable, type StepStatuses, type VettingStep } from "../steps";

/** Per-step vetting controls: pass/fail each stage in order; re-open passed steps. */
export function VettingControls({
  therapistId,
  steps,
}: {
  therapistId: string;
  steps: StepStatuses;
}) {
  const t = useTranslations("Admin");
  const router = useRouter();
  const tTherapists = useTranslations("Admin.therapists");
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);

  function act(step: VettingStep, outcome: "passed" | "failed" | "pending") {
    setError(null);
    startTransition(async () => {
      const res = await apiFetch(`/api/v1/admin/therapists/${encodeURIComponent(therapistId)}/vetting`, {
        method: "POST",
        json: { step, outcome },
      });
      if (!res.ok) {
        const key =
          res.error === "documents_required"
            ? "errorDocumentsRequired"
            : res.error === "second_reviewer_required"
              ? "errorSecondReviewer"
              : res.error === "step_locked"
                ? "errorStepLocked"
                : "errorAction";
        setError(tTherapists(key));
        return;
      }
      router.refresh();
    });
  }

  return (
    <div className="space-y-2">
      {VETTING_STEPS.map((step) => {
        const status = steps[step];
        const actionable = isStepActionable(steps, step);
        return (
          <div
            key={step}
            className="flex flex-wrap items-center justify-between gap-2 rounded-card bg-canvas px-4 py-2.5"
          >
            <div className="flex items-center gap-2 text-sm">
              <span aria-hidden>
                {status === "passed" ? "✓" : status === "failed" ? "✗" : "○"}
              </span>
              <span className="font-medium">{t(`step.${step}`)}</span>
              <span className="text-xs text-mist">{t(`stepStatus.${status}`)}</span>
            </div>
            <div className="flex gap-2">
              {status === "pending" && actionable && (
                <>
                  <button
                    type="button"
                    disabled={pending}
                    onClick={() => act(step, "passed")}
                    className="rounded-full bg-brand px-4 py-1 text-xs font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
                  >
                    {t("pass")}
                  </button>
                  <button
                    type="button"
                    disabled={pending}
                    onClick={() => act(step, "failed")}
                    className="rounded-full bg-surface px-4 py-1 text-xs font-medium ring-1 ring-line transition hover:bg-canvas active:scale-[0.98] disabled:opacity-50"
                  >
                    {t("fail")}
                  </button>
                </>
              )}
              {status !== "pending" && (
                <button
                  type="button"
                  disabled={pending}
                  onClick={() => act(step, "pending")}
                  className="rounded-full bg-surface px-4 py-1 text-xs font-medium ring-1 ring-line transition hover:bg-canvas active:scale-[0.98] disabled:opacity-50"
                >
                  {t("reopen")}
                </button>
              )}
            </div>
          </div>
        );
      })}
      {error && (
        <p role="alert" className="text-sm font-medium text-danger-ink">
          {error}
        </p>
      )}
    </div>
  );
}
