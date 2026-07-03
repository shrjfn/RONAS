"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { joinGroup, leaveGroup } from "../actions";

export function GroupMembershipButton({
  groupId,
  isMember,
  isFull,
}: {
  groupId: string;
  isMember: boolean;
  isFull: boolean;
}) {
  const t = useTranslations("Groups");
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);

  if (!isMember && isFull) {
    return <span className="text-sm text-mist">{t("groupFull")}</span>;
  }

  return (
    <div className="flex items-center gap-3">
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
            const res = isMember ? await leaveGroup({ groupId }) : await joinGroup({ groupId });
            if (!res.ok) {
              setError(res.error === "full" ? t("groupFull") : t("actionError"));
              return;
            }
            // Paid enrollment continues in Stripe Checkout.
            if ("checkoutUrl" in res && typeof res.checkoutUrl === "string") {
              window.location.href = res.checkoutUrl;
            }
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
