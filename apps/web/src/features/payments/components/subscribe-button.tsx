"use client";

import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { apiFetch, goToCheckout } from "@/lib/api";
import type { GatewayId, Gateways } from "../types";
import { GatewayPicker, initialGateway } from "./gateway-picker";

export function SubscribeButton({
  label,
  pendingLabel,
  gateways,
}: {
  label: string;
  pendingLabel: string;
  /** the gateways the admin has turned on */
  gateways: Gateways;
}) {
  const t = useTranslations("Payments");
  const locale = useLocale();
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState(false);
  const [gateway, setGateway] = useState<GatewayId | null>(() => initialGateway(gateways));

  return (
    <div>
      <GatewayPicker gateways={gateways} value={gateway} onChange={setGateway} disabled={pending} />
      <button
        type="button"
        disabled={pending}
        onClick={() =>
          startTransition(async () => {
            setError(false);
            // The API returns the provider's URL; the browser goes there.
            const result = await apiFetch<{ checkoutUrl?: string }>(
              "/api/v1/billing/subscription-checkout",
              { method: "POST", json: { ...(gateway ? { gateway } : {}), locale } }
            );
            if (!result.ok || !goToCheckout(result)) setError(true);
          })
        }
        className="mt-4 w-full rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-60"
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
