"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";

/**
 * The client's own switch for continuing on the monthly plan once their
 * prepaid sessions are used up. This is the consent behind the automatic
 * step-up — nothing recurring is ever charged without it being on, and
 * turning it off stops it — so it stays visible and reversible.
 */
export function AutoRenewToggle({
  enabled,
  /** formatted monthly price the plan would charge */
  planPrice,
}: {
  enabled: boolean;
  planPrice: string;
}) {
  const t = useTranslations("Payments");
  const router = useRouter();
  const [on, setOn] = useState(enabled);
  const [activated, setActivated] = useState(false);
  const [failed, setFailed] = useState(false);
  const [pending, startTransition] = useTransition();

  const toggle = () =>
    startTransition(async () => {
      setFailed(false);
      const res = await apiFetch<{ enabled: boolean; activated: boolean }>("/api/v1/billing/auto-renew", {
        method: "PUT",
        json: { enabled: !on },
      });
      if (!res.ok) {
        setFailed(true);
        return;
      }
      setOn(res.enabled);
      setActivated(res.activated);
      router.refresh();
    });

  return (
    <div className="mt-5 rounded-card border border-line bg-canvas p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-sm font-medium">{t("autoRenewToggleHeading")}</p>
          <p className="mt-1 max-w-prose text-sm text-mist">
            {on ? t("autoRenewOn", { price: planPrice }) : t("autoRenewOff")}
          </p>
        </div>
        <button
          type="button"
          onClick={toggle}
          disabled={pending}
          aria-pressed={on}
          className="btn btn-outline shrink-0 px-5 py-2 text-sm disabled:opacity-60"
        >
          {on ? t("autoRenewDisable") : t("autoRenewEnable")}
        </button>
      </div>
      {activated && (
        <p role="status" className="mt-3 text-sm font-medium">
          {t("autoRenewActivated")}
        </p>
      )}
      {failed && (
        <p role="alert" className="mt-3 text-sm font-medium text-red-700">
          {t("actionError")}
        </p>
      )}
    </div>
  );
}
