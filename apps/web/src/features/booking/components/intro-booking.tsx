"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { Link, useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { SlotCalendar } from "./slot-calendar";

const FORMATS = ["video", "audio", "chat"] as const;
type SessionFormat = (typeof FORMATS)[number];

type Props = {
  therapistId: string;
  /** open UTC slots as epoch ms — serializable across the RSC boundary */
  slotsMs: number[];
  /** the viewer's IANA timezone (from their profile) */
  timezone: string;
};

/**
 * Booking the free 15-minute intro session: pick a time, pick a format, done.
 * There is no plan step and no checkout — nothing is being paid for — so this
 * deliberately isn't the full `BookingFlow`. The intro starts at the top of an
 * ordinary open slot and simply ends earlier.
 */
export function IntroBooking({ therapistId, slotsMs, timezone }: Props) {
  const t = useTranslations("Booking");
  const router = useRouter();
  const [selected, setSelected] = useState<number | null>(null);
  const [format, setFormat] = useState<SessionFormat>("video");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  const pickSlot = (ms: number | null) => {
    setSelected(ms);
    setError(null);
  };

  const confirm = () => {
    if (selected === null) return;
    setError(null);
    startTransition(async () => {
      const res = await apiFetch<{ bookingId: string }>("/api/v1/bookings/intro", {
        method: "POST",
        json: { therapistId, startsAtMs: selected, format },
      });
      if (!res.ok) {
        setError(
          res.error === "slot_taken"
            ? t("slotTaken")
            : res.error === "intro_used"
              ? t("intro.alreadyUsed")
              : t("bookError")
        );
        // A taken slot is gone from the rail after this refresh, so the client
        // picks again from what is actually open.
        if (res.error === "slot_taken") setSelected(null);
        router.refresh();
        return;
      }
      router.push({ pathname: "/book/confirmed", query: { booking: res.bookingId } });
    });
  };

  return (
    <div>
      <SlotCalendar
        slotsMs={slotsMs}
        timezone={timezone}
        selected={selected}
        onSelect={pickSlot}
        dateStep={1}
        timeStep={2}
      />

      <fieldset className="mt-10">
        <legend className="text-sm font-semibold">{t("formatLegend")}</legend>
        <div className="mt-3 flex flex-wrap gap-2">
          {FORMATS.map((f) => (
            <button
              key={f}
              type="button"
              aria-pressed={format === f}
              onClick={() => setFormat(f)}
              className={`rounded-full px-4 py-2 text-sm font-medium ring-1 transition active:scale-[0.98] ${
                format === f
                  ? "bg-brand text-on-brand ring-brand"
                  : "bg-surface ring-line hover:bg-canvas"
              }`}
            >
              {t(`format.${f}`)}
            </button>
          ))}
        </div>
      </fieldset>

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
        {pending ? t("booking") : t("intro.confirm")}
      </button>
      {selected === null && <p className="mt-3 text-sm text-mist">{t("pickTimeFirst")}</p>}

      <p className="mt-6 text-sm text-mist">
        {t("intro.fullInstead")}{" "}
        <Link href="/book" className="font-medium text-brand hover:underline">
          {t("intro.fullInsteadLink")}
        </Link>
      </p>
    </div>
  );
}
