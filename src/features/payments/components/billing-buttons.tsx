"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { openBillingPortal, startPayoutOnboarding } from "../actions";

function ActionButton({
  action,
  label,
}: {
  action: () => Promise<{ ok: false; error: string } | undefined | void>;
  label: string;
}) {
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
            // Redirects to Stripe on success; only returns on failure.
            const result = await action();
            if (result && !result.ok) setError(true);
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
  return <ActionButton action={openBillingPortal} label={t("manageBilling")} />;
}

export function PayoutOnboardingButton({ resume }: { resume: boolean }) {
  const t = useTranslations("Payments");
  return (
    <ActionButton
      action={startPayoutOnboarding}
      label={resume ? t("resumePayoutSetup") : t("setUpPayouts")}
    />
  );
}
