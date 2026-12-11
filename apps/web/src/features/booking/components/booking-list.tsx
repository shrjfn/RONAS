"use client";

import { dateFormatter } from "@/lib/dates";
import { useSyncExternalStore, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Link, useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";

export type BookingListItem = {
  id: string;
  startsAt: Date;
  durationMin: number;
  status: string;
  counterpartName: string;
  // Persian display name (therapist profiles only); falls back to counterpartName
  counterpartNameFa?: string | null;
  // client-side lists only; therapists never see a pay affordance
  paymentStatus?: string;
  /** the free 15-minute intro session — shorter, and nothing to pay */
  isIntroSession?: boolean;
};

const JOIN_WINDOW_BEFORE_MS = 15 * 60 * 1000;
const CLOCK_TICK_MS = 30_000;

// Current time quantized to the tick, null during SSR/hydration so the
// server and first client render agree.
function useNow(): number | null {
  const tick = useSyncExternalStore(
    (onChange) => {
      const id = setInterval(onChange, CLOCK_TICK_MS);
      return () => clearInterval(id);
    },
    () => Math.floor(Date.now() / CLOCK_TICK_MS),
    () => null
  );
  return tick === null ? null : tick * CLOCK_TICK_MS;
}

export function BookingList({
  bookings,
  timezone,
  canReschedule = false,
}: {
  bookings: BookingListItem[];
  timezone: string;
  /** clients may move their own confirmed sessions to another open slot */
  canReschedule?: boolean;
}) {
  const t = useTranslations("Sessions");
  const tPayments = useTranslations("Payments");
  const locale = useLocale();
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const now = useNow();

  if (bookings.length === 0) {
    return <p className="text-sm text-mist">{t("empty")}</p>;
  }

  const minutes = new Intl.NumberFormat(locale);
  const fmt = dateFormatter(locale, {
    timeZone: timezone,
    weekday: "long",
    month: "long",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });

  return (
    <ul className="grid gap-3 text-start">
      {bookings.map((b) => {
        const start = b.startsAt.getTime();
        const joinable =
          b.status === "confirmed" &&
          now !== null &&
          now >= start - JOIN_WINDOW_BEFORE_MS &&
          now <= start + b.durationMin * 60_000;
        return (
          <li
            key={b.id}
            className="flex flex-wrap items-center justify-between gap-3 rounded-2xl bg-surface p-4 ring-1 ring-line"
          >
            <div>
              <p className="font-semibold">
                {(locale === "fa" && b.counterpartNameFa) || b.counterpartName}
              </p>
              <p className="text-sm text-mist">{fmt.format(b.startsAt)}</p>
              {/* A free intro runs shorter than a full session — both sides
                  plan the hour around that, so it is named on the row. */}
              {b.isIntroSession && (
                <p className="mt-1">
                  <span className="inline-block rounded-full bg-brand-soft px-2.5 py-0.5 text-xs font-medium">
                    {t("introBadge", { minutes: minutes.format(b.durationMin) })}
                  </span>
                </p>
              )}
              {b.status === "pending" && (
                <p className="mt-1 flex flex-wrap items-center gap-2">
                  <span className="inline-block rounded-full bg-canvas px-2.5 py-0.5 text-xs font-medium text-mist">
                    {t("awaitingPayment")}
                  </span>
                  {b.paymentStatus === "unpaid" && (
                    <Link
                      href={`/pay?booking=${b.id}`}
                      className="text-xs font-medium text-brand hover:underline"
                    >
                      {tPayments("payManually")}
                    </Link>
                  )}
                </p>
              )}
            </div>
            <div className="flex items-center gap-2">
              {joinable ? (
                <Link
                  href={`/sessions/${b.id}`}
                  className="rounded-full bg-brand px-5 py-2 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
                >
                  {t("join")}
                </Link>
              ) : (
                <>
                  {canReschedule && b.status === "confirmed" && (
                    <Link
                      href={`/book?reschedule=${b.id}`}
                      className="rounded-full border border-line px-5 py-2 text-sm font-medium transition hover:bg-canvas active:scale-[0.98]"
                    >
                      {t("reschedule")}
                    </Link>
                  )}
                <button
                  type="button"
                  disabled={pending}
                  onClick={() =>
                    startTransition(async () => {
                      await apiFetch(`/api/v1/bookings/${b.id}/cancel`, { method: "POST" });
                      router.refresh();
                    })
                  }
                  className="rounded-full border border-line px-5 py-2 text-sm font-medium transition hover:bg-canvas active:scale-[0.98] disabled:opacity-50"
                >
                  {t("cancel")}
                </button>
                </>
              )}
            </div>
          </li>
        );
      })}
    </ul>
  );
}
