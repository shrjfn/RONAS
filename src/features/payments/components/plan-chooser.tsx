"use client";

import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Link, useRouter } from "@/i18n/navigation";
import { bookSession } from "@/features/booking/actions";
import {
  RecurringCalendar,
  type RecurringOccurrenceView,
} from "@/features/booking/components/recurring-calendar";
import { startMonthlyPlan } from "../actions";
import type { GiftPreview } from "../gift-actions";
import { GiftCodeField } from "./gift-code-field";

type Props = {
  therapistId: string;
  /** the slot the client picked on /book, epoch ms */
  slotMs: number;
  format: "video" | "audio" | "chat";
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
  /** the client already consented to continue as a monthly plan */
  autoRenewOptIn: boolean;
  /** a full package has been delivered — the plan can take over */
  planReady: boolean;
  /** the weekly series the monthly plan would reserve */
  series: RecurringOccurrenceView[];
  /** the client is already on a plan — sessions come out of their credits */
  subscribed: boolean;
  creditsRemaining: number;
  slidingScale: boolean;
};

type Choice = "single" | "package" | "monthly";

export function PlanChooser({
  therapistId,
  slotMs,
  format,
  timezone,
  sessionPrice,
  planPrice,
  sessionsPerPeriod,
  packagePrice,
  packageSessionPrice,
  sessionsPerPackage,
  packageValidityDays,
  packageCreditsRemaining,
  autoRenewOptIn,
  planReady,
  series,
  subscribed,
  creditsRemaining,
  slidingScale,
}: Props) {
  const t = useTranslations("Payments");
  const tGift = useTranslations("GiftCode");
  const locale = useLocale();
  const router = useRouter();
  const [choice, setChoice] = useState<Choice | null>(null);
  const [autoRenew, setAutoRenew] = useState(autoRenewOptIn);
  const [gift, setGift] = useState<GiftPreview | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  const weeks = series.length;
  const availableWeeks = series.filter((o) => o.available).length;
  // What the confirm actually reserves: never more than the plan includes,
  // and never more than the credits an existing plan has left.
  const reservedWeeks = Math.min(
    availableWeeks,
    subscribed ? creditsRemaining : sessionsPerPeriod
  );
  const monthlyDisabled = subscribed && creditsRemaining < 1;

  const timeLabel = new Intl.DateTimeFormat(locale, {
    timeZone: timezone,
    hour: "numeric",
    minute: "2-digit",
  }).format(slotMs);
  const weekdayLabel = new Intl.DateTimeFormat(locale, {
    timeZone: timezone,
    weekday: "long",
  }).format(slotMs);

  const fail = (code: string) =>
    setError(
      code === "slot_taken"
        ? t("slotTakenError")
        : code === "no_credits"
          ? t("noCreditsError")
          : code === "payment_failed"
            ? t("paymentFailedError")
            : t("actionError")
    );

  const confirm = () => {
    if (!choice) return;
    setError(null);
    startTransition(async () => {
      const res =
        choice === "monthly"
          ? await startMonthlyPlan({ startsAtMs: slotMs, format })
          : await bookSession({
              therapistId,
              startsAtMs: slotMs,
              format,
              payWith: choice,
              // Consent only travels with a package purchase, and only when
              // the client ticked the box themselves.
              autoRenew: choice === "package" && autoRenew,
              // Only the code travels — the server re-prices the credit.
              ...(giftUsable && gift ? { giftCode: gift.code } : {}),
            });

      if (!res.ok) {
        if (res.error === "gift_rejected") {
          // The balance moved between applying the code and confirming, or
          // the code stopped being usable — drop it and say why.
          setGift(null);
          setError(tGift(`error.${res.reason}`));
        } else {
          fail(res.error);
        }
        router.refresh();
        return;
      }
      if ("checkoutUrl" in res && typeof res.checkoutUrl === "string") {
        window.location.assign(res.checkoutUrl);
        return;
      }
      // Booked without a checkout: the confirmation page says how the
      // payment is settled (over email or WhatsApp) or that it's covered.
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

  return (
    <div>
      <div className="grid gap-4 sm:grid-cols-3">
        {/* Pay per session */}
        <button
          type="button"
          aria-pressed={choice === "single"}
          onClick={() => {
            setChoice("single");
            setError(null);
          }}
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
          onClick={() => {
            setChoice("package");
            setError(null);
          }}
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
          onClick={() => {
            setChoice("monthly");
            setError(null);
          }}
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
            <li>• {t("monthlyFeatureSeries", { weeks, weekday: weekdayLabel, time: timeLabel })}</li>
            <li>• {t("careFeatureSessions", { count: sessionsPerPeriod })}</li>
            <li>• {t("careFeatureCancel")}</li>
          </ul>
          {monthlyDisabled && <p className="mt-4 text-sm">{t("noCreditsError")}</p>}
        </button>
      </div>

      {/* The calendar the monthly plan books into — shown once it's chosen. */}
      {choice === "monthly" && !monthlyDisabled && (
        <section className="mt-8 rounded-3xl border border-line bg-surface p-6 sm:p-8">
          <h2 className="text-sm font-semibold">{t("seriesHeading", { count: reservedWeeks })}</h2>
          <p className="mt-1 text-sm text-mist">
            {t("seriesIntro", { weekday: weekdayLabel, time: timeLabel, weeks })}
          </p>
          <div className="mt-5">
            <RecurringCalendar occurrences={series} timezone={timezone} />
          </div>
          {reservedWeeks < weeks && (
            <p className="mt-4 text-sm font-medium">
              {t("seriesSkippedNote", { count: weeks - reservedWeeks })}
            </p>
          )}
        </section>
      )}

      {/* What happens after the package: the client decides, nobody else. */}
      {choice === "package" && !packageDisabled && (
        <section className="mt-8 rounded-3xl border border-line bg-surface p-6 sm:p-8">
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
              <span className="mt-1 block text-mist">{t("autoRenewNote")}</span>
            </span>
          </label>
        </section>
      )}

      {/* Gift credit, once paying for this session is what's on the table. */}
      {giftUsable && (
        <section className="mt-8">
          <GiftCodeField applied={gift} onChange={setGift} disabled={pending} />
        </section>
      )}

      {/* A delivered package already qualifies — say so instead of hiding it. */}
      {planReady && !subscribed && (
        <p className="mt-6 text-sm text-mist">{t("planReadyNote", { count: sessionsPerPackage })}</p>
      )}

      {error && (
        <p role="alert" className="mt-6 text-sm font-medium text-red-700">
          {error}
        </p>
      )}

      <button
        type="button"
        disabled={!choice || pending}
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

      {/* The off-Stripe route: settle by transfer arranged over email or
          WhatsApp, reconciled by a human on our side. */}
      {willCharge && (
        <p className="mt-4 text-sm text-mist">
          {t("manualHint")}{" "}
          <Link
            href={
              choice === "monthly"
                ? { pathname: "/pay", query: { plan: "care" } }
                : "/pay"
            }
            className="font-medium text-brand hover:underline"
          >
            {t("payManually")}
          </Link>
        </p>
      )}
    </div>
  );
}
