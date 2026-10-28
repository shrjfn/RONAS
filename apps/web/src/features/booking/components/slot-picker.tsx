"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { SlotCalendar } from "./slot-calendar";

type Props = {
  /** open UTC slots as epoch ms — serializable across the RSC boundary */
  slotsMs: number[];
  /** the viewer's IANA timezone (from their profile) */
  timezone: string;
  /** the booking being moved — its payment carries over */
  rescheduleBookingId: string;
};

/**
 * Moving an existing booking: pick a new time and confirm. There is no plan
 * step — the session is already paid for — so this is the calendar and
 * nothing else. New bookings go through `BookingFlow`.
 */
export function SlotPicker({ slotsMs, timezone, rescheduleBookingId }: Props) {
  const t = useTranslations("Booking");
  const router = useRouter();
  const [selected, setSelected] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  const pick = (ms: number | null) => {
    setSelected(ms);
    setError(null);
  };

  const confirm = () => {
    if (selected === null) return;
    setError(null);
    startTransition(async () => {
      const res = await apiFetch(
        `/api/v1/bookings/${encodeURIComponent(rescheduleBookingId)}/reschedule`,
        { method: "POST", json: { startsAtMs: selected } }
      );
      if (res.ok) {
        router.push("/dashboard");
      } else {
        setError(res.error === "slot_taken" ? t("slotTaken") : t("bookError"));
        router.refresh();
      }
    });
  };

  return (
    <div>
      <SlotCalendar
        slotsMs={slotsMs}
        timezone={timezone}
        selected={selected}
        onSelect={pick}
        dateStep={1}
        timeStep={2}
      />

      {error && (
        <p role="alert" className="mt-6 text-sm font-medium text-red-700">
          {error}
        </p>
      )}
      <button
        type="button"
        disabled={selected === null || pending}
        onClick={confirm}
        className="mt-8 rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
      >
        {pending ? t("booking") : t("confirm")}
      </button>
    </div>
  );
}
