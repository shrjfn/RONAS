"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { apiFetch, goToCheckout } from "@/lib/api";

function ActionButton({ path, label }: { path: string; label: string }) {
  const t = useTranslations("Payments");
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState(false);

  return (
    <div>
      <button
        type="button"
        disabled={pending}
        onClick={() =>
          startTransition(async () => {
            setError(false);
            // The endpoint answers with the provider's URL; go there on success.
            const res = await apiFetch<{ url?: string }>(path, { method: "POST" });
            if (!res.ok || !goToCheckout(res)) setError(true);
          })
        }
        className="rounded-full border border-line px-6 py-2 text-sm font-medium transition hover:bg-surface active:scale-[0.98] disabled:opacity-60"
      >
        {pending ? t("redirecting") : label}
      </button>
      {error && (
        <p role="alert" className="mt-2 text-sm text-red-600">
          {t("actionError")}
        </p>
      )}
    </div>
  );
}

export function ManageBillingButton() {
  const t = useTranslations("Payments");
  return <ActionButton path="/api/v1/billing/portal" label={t("manageBilling")} />;
}

/** `resume` is kept for the caller's label choice; the API owns the Stripe account id. */
export function PayoutOnboardingButton({ resume = false }: { resume?: boolean }) {
  const t = useTranslations("Payments");
  return (
    <ActionButton
      path="/api/v1/billing/payout-onboarding"
      label={resume ? t("resumePayoutSetup") : t("setUpPayouts")}
    />
  );
}
