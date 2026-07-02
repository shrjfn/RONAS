"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { startSubscriptionCheckout } from "../actions";

export function SubscribeButton({
  label,
  pendingLabel,
}: {
  label: string;
  pendingLabel: string;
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
            const result = await startSubscriptionCheckout();
            if (result && !result.ok) setError(true);
          })
        }
        className="w-full rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-60"
      >
        {pending ? pendingLabel : label}
      </button>
      {error && (
        <p role="alert" className="mt-3 text-sm text-red-600">
          {t("actionError")}
        </p>
      )}
    </div>
  );
}
