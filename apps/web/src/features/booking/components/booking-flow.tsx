"use client";

import { dateFormatter } from "@/lib/dates";
import { useMemo, useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Link, useRouter } from "@/i18n/navigation";
import { apiFetch, goToCheckout } from "@/lib/api";
import type { GatewayId, Gateways, GiftPreview } from "@/features/payments/types";
import { GiftCodeField } from "@/features/payments/components/gift-code-field";
import { GatewayPicker, initialGateway } from "@/features/payments/components/gateway-picker";
import { FORMATS, type Choice, type SessionFormat } from "../choices";
import { RecurringCalendar, type RecurringOccurrenceView } from "./recurring-calendar";
import { SlotCalendar } from "./slot-calendar";

type Props = {
  therapistId: string;
  /** open UTC slots as epoch ms — serializable across the RSC boundary */
  slotsMs: number[];
  /** the weekly series each open slot would reserve, keyed by slot epoch ms */
  seriesBySlot: Record<string, RecurringOccurrenceView[]>;
  /** the viewer's IANA timezone (from their profile) */
  timezone: string;
  /** formatted single-session price, sliding scale already applied */
  sessionPrice: string;
  /** formatted monthly plan price, sliding scale already applied */
  planPrice: string;
  sessionsPerPeriod: number;
  /** formatted package total and its per-session rate */
  packagePrice: string;
  packageSessionPrice: string;
  sessionsPerPackage: number;
  packageValidityDays: number;
  /** unspent prepaid package credits — this session comes out of them */
  packageCreditsRemaining: number;
  /** consecutive weeks a monthly plan reserves up front */
  recurringWeeks: number;
  /** the client already consented to continue as a monthly plan */
  autoRenewOptIn: boolean;
  /** a full package has been delivered — the plan can take over */
  planReady: boolean;
  /** the client is already on a plan — sessions come out of their credits */
  subscribed: boolean;
  creditsRemaining: number;
  slidingScale: boolean;
  /** the gateways the admin has turned on; the person picks one when a charge is due */
  gateways: Gateways;
  /** choice, slot and format carried back from an abandoned checkout */
  initialChoice?: Choice | null;
  initialSlotMs?: number | null;
  initialFormat?: SessionFormat;
};

/**
 * The whole booking flow on one page (PRD 4.4): how you pay, then when. The
 * plan comes first because it decides what the calendar means — a single
 * session books the time you pick, the monthly plan reserves that same
 * weekday and time for four weeks running.
 */
export function BookingFlow({
  therapistId,
  slotsMs,
  seriesBySlot,
  timezone,
  sessionPrice,
  planPrice,
  sessionsPerPeriod,
  packagePrice,
  packageSessionPrice,
  sessionsPerPackage,
  packageValidityDays,
  packageCreditsRemaining,
  recurringWeeks,
  autoRenewOptIn,
  planReady,
  subscribed,
  creditsRemaining,
  slidingScale,
  gateways,
  initialChoice = null,
  initialSlotMs = null,
  initialFormat = "video",
}: Props) {
  const t = useTranslations("Payments");
  const tBooking = useTranslations("Booking");
  const tGift = useTranslations("GiftCode");
  const locale = useLocale();
  const router = useRouter();
  const [choice, setChoice] = useState<Choice | null>(initialChoice);
  const [selected, setSelected] = useState<number | null>(initialSlotMs);
  const [format, setFormat] = useState<SessionFormat>(initialFormat);
  const [autoRenew, setAutoRenew] = useState(autoRenewOptIn);
  const [gift, setGift] = useState<GiftPreview | null>(null);
  const [gateway, setGateway] = useState<GatewayId | null>(() => initialGateway(gateways));
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  const fmt = useMemo(
    () => ({
      time: dateFormatter(locale, {
        timeZone: timezone,
        hour: "numeric",
        minute: "2-digit",
      }),
      weekday: dateFormatter(locale, { timeZone: timezone, weekday: "long" }),
      step: new Intl.NumberFormat(locale),
    }),
    [locale, timezone]
  );

  const series = selected === null ? null : (seriesBySlot[String(selected)] ?? null);
  const availableWeeks = series?.filter((o) => o.available).length ?? recurringWeeks;
  // What the confirm actually reserves: never more than the plan includes,
  // and never more than the credits an existing plan has left.
  const reservedWeeks = Math.min(
    availableWeeks,
    subscribed ? creditsRemaining : sessionsPerPeriod
  );
  const monthlyDisabled = subscribed && creditsRemaining < 1;

  const fail = (code: string) =>
    setError(
      code === "slot_taken"
        ? t("slotTakenError")
        : code === "no_credits"
          ? t("noCreditsError")
          : code === "unpaid_limit"
            ? t("unpaidLimitError")
            : code === "transfer_too_soon"
              ? t("transferTooSoonError")
              : code === "payment_failed" || code === "gateway_unavailable"
                ? t("paymentFailedError")
                : t("actionError")
    );

  const pickSlot = (ms: number | null) => {
    setSelected(ms);
    setError(null);
  };

  const pickChoice = (next: Choice) => {
    setChoice(next);
    setError(null);
  };

  const confirm = () => {
    if (!choice || selected === null) return;
    setError(null);
    startTransition(async () => {
      // The gateway only matters when a charge is due; credits and a fully
      // covered session ignore it. No gateway enabled (dev) sends none.
      const picked = willCharge && gateway ? { gateway } : {};
      const res =
        choice === "monthly"
          ? await apiFetch<{ checkoutUrl?: string }>("/api/v1/billing/monthly-plan", {
              method: "POST",
              json: { startsAtMs: selected, format, ...picked },
            })
          : await apiFetch<{ bookingId?: string; checkoutUrl?: string }>("/api/v1/bookings", {
              method: "POST",
              json: {
                therapistId,
                startsAtMs: selected,
                format,
                payWith: choice,
                // Consent only travels with a package purchase, and only when
                // the client ticked the box themselves.
                autoRenew: choice === "package" && autoRenew,
                // Only the code travels — the server re-prices the credit.
                ...(giftUsable && gift ? { giftCode: gift.code } : {}),
                ...picked,
              },
            });

      if (!res.ok) {
        if (res.error === "gift_rejected") {
          // The balance moved between applying the code and confirming, or
          // the code stopped being usable — drop it and say why.
          setGift(null);
          setError(tGift(`error.${res.reason ?? "unavailable"}`));
        } else {
          fail(res.error);
        }
        // A taken slot is gone from the rail after this refresh, so the
        // client picks again from what is actually open.
        if (res.error === "slot_taken") setSelected(null);
        router.refresh();
        return;
      }
      // The API hands back the provider's URL; there is no server redirect.
      if (goToCheckout(res)) return;
      // Booked without a checkout: the confirmation page says how the
      // payment is settled (by bank transfer) or that it's covered.
      if ("bookingId" in res && typeof res.bookingId === "string") {
        router.push({ pathname: "/book/confirmed", query: { booking: res.bookingId } });
        return;
      }
      router.push("/dashboard");
    });
  };

  const cardClass = (active: boolean, disabled = false) =>
    `w-full rounded-3xl p-6 text-start ring-1 transition sm:p-8 ${
      disabled
        ? "cursor-not-allowed bg-surface/60 text-mist ring-line/60"
        : active
          ? "bg-surface ring-2 ring-brand"
          : "bg-surface ring-line hover:ring-mist/50"
    }`;

  // Prepaid credits pay for this session whichever card is picked, so buying
  // more up front is offered only once the balance is spent.
  const covered = (subscribed && creditsRemaining > 0) || packageCreditsRemaining > 0;
  const packageDisabled = covered;
  // A gift code has nothing to pay for when a prepaid credit already covers
  // the session, and it isn't offered against a package purchase — one
  // credit instrument per charge (see bookSession).
  const giftUsable = choice === "single" && !covered;

  // Whether confirming the current choice would actually take a card payment —
  // only then is the off-Stripe route worth offering.
  const willCharge =
    choice === "monthly"
      ? !subscribed
      : choice === "package"
        ? !packageDisabled
        : choice === "single"
          ? !covered && !(giftUsable && gift?.chargeCents === 0)
          : false;

  const heading = (step: number, label: string) => `${fmt.step.format(step)}. ${label}`;

  return (
    <div>
      {/* Step 1 — how you pay. It comes first because the monthly plan books
          a weekly series rather than the single time picked below. */}
      <section aria-labelledby="step-plan">
        <h2 id="step-plan" className="text-sm font-semibold">
          {heading(1, t("stepPlan"))}
        </h2>
        <div className="mt-3 grid gap-4 sm:grid-cols-3">
          {/* Pay per session */}
          <button
            type="button"
            aria-pressed={choice === "single"}
            onClick={() => pickChoice("single")}
            className={cardClass(choice === "single")}
          >
            <span className="eyebrow">{t("singlePlanName")}</span>
            <p className="display mt-2 text-2xl font-bold">
              {subscribed && creditsRemaining > 0
                ? t("coveredByPlan")
                : packageCreditsRemaining > 0
                  ? t("coveredByPackage", { count: packageCreditsRemaining })
                  : t("priceOnce", { price: sessionPrice })}
            </p>
            <ul className="mt-4 space-y-1.5 text-sm text-mist">
              <li>• {t("singleFeatureOne")}</li>
              <li>• {t("singleFeatureNoCommit")}</li>
            </ul>
          </button>

          {/* Prepaid package — four sessions at the package rate */}
          <button
            type="button"
            aria-pressed={choice === "package"}
            disabled={packageDisabled}
            onClick={() => pickChoice("package")}
            className={cardClass(choice === "package", packageDisabled)}
          >
            <span className="eyebrow">{t("packagePlanName", { count: sessionsPerPackage })}</span>
            <p className="display mt-2 text-2xl font-bold">
              {packageCreditsRemaining > 0
                ? t("coveredByPackage", { count: packageCreditsRemaining })
                : t("priceOnce", { price: packagePrice })}
            </p>
            {slidingScale && !covered && (
              <p className="mt-1 text-sm text-mist">{t("slidingScaleApplied")}</p>
            )}
            <ul className="mt-4 space-y-1.5 text-sm text-mist">
              <li>• {t("packageFeatureRate", { price: packageSessionPrice })}</li>
              <li>• {t("packageFeatureFlexible", { count: sessionsPerPackage })}</li>
              <li>• {t("packageFeatureValidity", { days: packageValidityDays })}</li>
            </ul>
          </button>

          {/* Monthly plan — reserves the same weekday for four weeks */}
          <button
            type="button"
            aria-pressed={choice === "monthly"}
            disabled={monthlyDisabled}
            onClick={() => pickChoice("monthly")}
            className={cardClass(choice === "monthly", monthlyDisabled)}
          >
            <span className="eyebrow">{t("carePlanName")}</span>
            <p className="display mt-2 text-2xl font-bold">
              {subscribed ? t("planIncluded") : t("pricePerMonth", { price: planPrice })}
            </p>
            {slidingScale && !subscribed && (
              <p className="mt-1 text-sm text-mist">{t("slidingScaleApplied")}</p>
            )}
            <ul className="mt-4 space-y-1.5 text-sm text-mist">
              <li>
                {/* Before a time is picked there is no weekday to name, so the
                    line describes the shape of the series instead. */}
                •{" "}
                {selected === null
                  ? t("monthlyFeatureSeriesAny", { weeks: recurringWeeks })
                  : t("monthlyFeatureSeries", {
                      weeks: recurringWeeks,
                      weekday: fmt.weekday.format(selected),
                      time: fmt.time.format(selected),
                    })}
              </li>
              <li>• {t("careFeatureSessions", { count: sessionsPerPeriod })}</li>
              <li>• {t("careFeatureCancel")}</li>
            </ul>
            {monthlyDisabled && <p className="mt-4 text-sm">{t("noCreditsError")}</p>}
          </button>
        </div>
      </section>

      {/* What happens after the package: the client decides, nobody else. */}
      {choice === "package" && !packageDisabled && (
        <section className="mt-6 rounded-3xl border border-line bg-surface p-6 sm:p-8">
          <label className="flex items-start gap-3 text-sm">
            <input
              type="checkbox"
              checked={autoRenew}
              onChange={(e) => setAutoRenew(e.target.checked)}
              className="mt-0.5 size-4 shrink-0 accent-[var(--color-brand)]"
            />
            <span>
              <span className="font-medium">
                {t("autoRenewLabel", { count: sessionsPerPackage, price: planPrice })}
              </span>
              <span className="mt-1 block text-mist">
                {t("autoRenewNote", { count: sessionsPerPackage })}
              </span>
            </span>
          </label>
        </section>
      )}

      {/* A delivered package already qualifies — say so instead of hiding it. */}
      {planReady && !subscribed && (
        <p className="mt-6 text-sm text-mist">{t("planReadyNote", { count: sessionsPerPackage })}</p>
      )}

      {/* Steps 2 and 3 — date and time */}
      <div className="mt-10">
        <SlotCalendar
          slotsMs={slotsMs}
          timezone={timezone}
          selected={selected}
          onSelect={pickSlot}
          dateStep={2}
          timeStep={3}
        />
      </div>

      {/* The calendar the monthly plan books into — shown once both the plan
          and a starting time are settled. */}
      {choice === "monthly" && !monthlyDisabled && series && (
        <section className="mt-8 rounded-3xl border border-line bg-surface p-6 sm:p-8">
          <h2 className="text-sm font-semibold">{t("seriesHeading", { count: reservedWeeks })}</h2>
          <p className="mt-1 text-sm text-mist">
            {t("seriesIntro", {
              weekday: fmt.weekday.format(selected!),
              time: fmt.time.format(selected!),
              weeks: recurringWeeks,
            })}
          </p>
          <div className="mt-5">
            <RecurringCalendar occurrences={series} timezone={timezone} />
          </div>
          {reservedWeeks < recurringWeeks && (
            <p className="mt-4 text-sm font-medium">
              {t("seriesSkippedNote", { count: recurringWeeks - reservedWeeks })}
            </p>
          )}
        </section>
      )}

      {/* Step 4 — session format */}
      <fieldset className="mt-10">
        <legend className="text-sm font-semibold">{heading(4, tBooking("formatLegend"))}</legend>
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
              {tBooking(`format.${f}`)}
            </button>
          ))}
        </div>
      </fieldset>

      {/* Gift credit, once paying for this session is what's on the table. */}
      {giftUsable && (
        <section className="mt-10">
          <GiftCodeField applied={gift} onChange={setGift} disabled={pending} />
        </section>
      )}

      {willCharge && (
        <GatewayPicker
          gateways={gateways}
          value={gateway}
          onChange={setGateway}
          disabled={pending}
        />
      )}

      {error && (
        <p role="alert" className="mt-6 text-sm font-medium text-red-700">
          {error}
        </p>
      )}

      <button
        type="button"
        disabled={!choice || selected === null || pending}
        onClick={confirm}
        className="mt-8 rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
      >
        {pending
          ? t("redirecting")
          : choice === "monthly"
            ? subscribed
              ? t("confirmMonthlyCovered", { count: reservedWeeks })
              : t("confirmMonthly", { count: reservedWeeks })
            : choice === "package"
              ? t("confirmPackage", { count: sessionsPerPackage })
              : covered
                ? t("confirmSingleCovered")
                : // Nothing left to charge — the button books, it doesn't pay.
                  giftUsable && gift?.chargeCents === 0
                  ? tGift("confirmCovered")
                  : t("confirmSingle")}
      </button>

      {/* Say what the disabled button is still waiting for. */}
      {(!choice || selected === null) && (
        <p className="mt-3 text-sm text-mist">
          {!choice ? t("pickPlanFirst") : tBooking("pickTimeFirst")}
        </p>
      )}

      {/* The off-Stripe route: a bank transfer to the details shown in the
          app, reconciled by a human on our side. */}
      {willCharge && (
        <p className="mt-4 text-sm text-mist">
          {t("manualHint")}{" "}
          <Link
            href={choice === "monthly" ? { pathname: "/pay", query: { plan: "care" } } : "/pay"}
            className="font-medium text-brand hover:underline"
          >
            {t("payManually")}
          </Link>
        </p>
      )}
    </div>
  );
}
