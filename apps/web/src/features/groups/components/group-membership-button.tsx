"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useLocale } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch, goToCheckout } from "@/lib/api";
import type { GatewayId, Gateways } from "@/features/payments/types";
import { GatewayPicker, initialGateway } from "@/features/payments/components/gateway-picker";

export function GroupMembershipButton({
  groupId,
  isMember,
  isFull,
  priced = false,
  gateways,
}: {
  groupId: string;
  isMember: boolean;
  isFull: boolean;
  /** enrolment costs money, so joining goes through a gateway */
  priced?: boolean;
  /** the gateways the admin has turned on */
  gateways?: Gateways;
}) {
  const t = useTranslations("Groups");
  const locale = useLocale();
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);
  const [gateway, setGateway] = useState<GatewayId | null>(() =>
    gateways ? initialGateway(gateways) : null
  );

  if (!isMember && isFull) {
    return <span className="text-sm text-mist">{t("groupFull")}</span>;
  }

  return (
    <div className="flex flex-wrap items-center gap-3">
      {!isMember && priced && gateways && (
        <GatewayPicker
          gateways={gateways}
          value={gateway}
          onChange={setGateway}
          disabled={pending}
          className="mt-0"
        />
      )}
      {error && (
        <p role="alert" className="text-sm text-red-700">
          {error}
        </p>
      )}
      <button
        type="button"
        disabled={pending}
        onClick={() =>
          startTransition(async () => {
            setError(null);
            const res = isMember
              ? await apiFetch<{ checkoutUrl?: string }>(`/api/v1/groups/${encodeURIComponent(groupId)}/leave`, {
                  method: "POST",
                })
              : await apiFetch<{ checkoutUrl?: string }>(
                  `/api/v1/groups/${encodeURIComponent(groupId)}/join`,
                  { method: "POST", json: { ...(priced && gateway ? { gateway } : {}), locale } }
                );
            if (!res.ok) {
              setError(res.error === "full" ? t("groupFull") : t("actionError"));
              return;
            }
            // Paid enrollment continues at the provider's checkout.
            if (!isMember && goToCheckout(res)) return;
            router.refresh();
          })
        }
        className={`rounded-full px-6 py-2 text-sm font-semibold transition active:scale-[0.98] disabled:opacity-50 ${
          isMember
            ? "border border-line hover:bg-canvas"
            : "bg-brand text-on-brand hover:bg-brand-deep"
        }`}
      >
        {isMember ? t("leave") : t("join")}
      </button>
    </div>
  );
}
