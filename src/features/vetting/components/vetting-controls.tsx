"use client";

import { useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { setVettingStatus } from "../actions";

const NEXT_STEPS: Record<string, readonly string[]> = {
  pending: ["in_review"],
  in_review: ["approved", "rejected"],
  approved: ["in_review"],
  rejected: ["in_review"],
};

export function VettingControls({
  therapistId,
  status,
}: {
  therapistId: string;
  status: string;
}) {
  const t = useTranslations("Admin");
  const router = useRouter();
  const [pending, startTransition] = useTransition();

  return (
    <div className="flex flex-wrap gap-2">
      {(NEXT_STEPS[status] ?? []).map((next) => (
        <button
          key={next}
          type="button"
          disabled={pending}
          onClick={() =>
            startTransition(async () => {
              await setVettingStatus({
                therapistId,
                status: next as "pending" | "in_review" | "approved" | "rejected",
              });
              router.refresh();
            })
          }
          className={`rounded-full px-4 py-1.5 text-sm font-medium ring-1 transition active:scale-[0.98] disabled:opacity-50 ${
            next === "approved"
              ? "bg-brand text-on-brand ring-brand hover:bg-brand-deep"
              : "bg-surface ring-line hover:bg-canvas"
          }`}
        >
          {t(`action.${next}`)}
        </button>
      ))}
    </div>
  );
}
