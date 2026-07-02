"use client";

import { useMemo, useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { bookSession, rescheduleBooking } from "../actions";

const FORMATS = ["video", "audio", "chat"] as const;
type SessionFormat = (typeof FORMATS)[number];

type Props = {
  therapistId: string;
  /** open UTC slots as epoch ms — serializable across the RSC boundary */
  slotsMs: number[];
  /** the viewer's IANA timezone (from their profile) */
  timezone: string;
  /** when set, picking a slot moves this booking instead of creating one */
  rescheduleBookingId?: string;
};

export function SlotPicker({ therapistId, slotsMs, timezone, rescheduleBookingId }: Props) {
  const t = useTranslations("Booking");
  const locale = useLocale();
  const router = useRouter();
  const [selected, setSelected] = useState<number | null>(null);
  const [format, setFormat] = useState<SessionFormat>("video");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  // Group slots by the viewer's local calendar day.
  const days = useMemo(() => {
    const dayFmt = new Intl.DateTimeFormat(locale, {
      timeZone: timezone,
      weekday: "long",
      month: "long",
      day: "numeric",
    });
    const grouped = new Map<string, number[]>();
    for (const ms of slotsMs) {
      const key = dayFmt.format(ms);
      grouped.set(key, [...(grouped.get(key) ?? []), ms]);
    }
    return [...grouped.entries()];
  }, [slotsMs, locale, timezone]);

  const timeFmt = useMemo(
    () =>
      new Intl.DateTimeFormat(locale, { timeZone: timezone, hour: "numeric", minute: "2-digit" }),
    [locale, timezone]
  );

  if (slotsMs.length === 0) {
    return <p className="max-w-prose text-mist">{t("noSlots")}</p>;
  }

  const confirm = () => {
    if (selected === null) return;
    setError(null);
    startTransition(async () => {
      const res = rescheduleBookingId
        ? await rescheduleBooking({ bookingId: rescheduleBookingId, startsAtMs: selected })
        : await bookSession({ therapistId, startsAtMs: selected, format });
      if (res.ok) {
        if ("checkoutUrl" in res && typeof res.checkoutUrl === "string") {
          window.location.assign(res.checkoutUrl);
        } else {
          router.push("/dashboard");
        }
      } else {
        setError(
          res.error === "slot_taken"
            ? t("slotTaken")
            : res.error === "payment_failed"
              ? t("payment_failed")
              : t("bookError")
        );
        router.refresh();
      }
    });
  };

  return (
    <div>
      <p className="text-sm text-mist">{t("timezoneNote", { timezone })}</p>
      {!rescheduleBookingId && (
        <fieldset className="mt-4">
          <legend className="text-sm font-semibold">{t("formatLegend")}</legend>
          <div className="mt-2 flex flex-wrap gap-2">
            {FORMATS.map((f) => (
              <button
                key={f}
                type="button"
                aria-pressed={format === f}
                onClick={() => setFormat(f)}
                className={`rounded-full px-4 py-2 text-sm font-medium ring-1 transition active:scale-[0.98] ${
                  format === f ? "bg-brand text-on-brand ring-brand" : "bg-surface ring-line hover:bg-canvas"
                }`}
              >
                {t(`format.${f}`)}
              </button>
            ))}
          </div>
        </fieldset>
      )}
      <div className="mt-6 grid gap-6">
        {days.map(([day, times]) => (
          <section key={day}>
            <h2 className="text-sm font-semibold">{day}</h2>
            <div className="mt-2 flex flex-wrap gap-2">
              {times.map((ms) => (
                <button
                  key={ms}
                  type="button"
                  onClick={() => setSelected(ms)}
                  aria-pressed={selected === ms}
                  className={`rounded-full px-4 py-2 text-sm font-medium ring-1 transition active:scale-[0.98] ${
                    selected === ms
                      ? "bg-brand text-on-brand ring-brand"
                      : "bg-surface ring-line hover:bg-canvas"
                  }`}
                >
                  {timeFmt.format(ms)}
                </button>
              ))}
            </div>
          </section>
        ))}
      </div>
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
