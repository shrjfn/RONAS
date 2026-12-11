"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";
import { RevealSection } from "@/components/motion/reveal-section";
import { apiFetch } from "@/lib/api";
import type { PublicPricing } from "@/features/admin/types";
import {
  LIST_SESSION_PRICE_CENTS,
  SESSION_PACKAGE,
  CARE_PLAN,
} from "@/features/payments/pricing";
import type { Locale } from "@/i18n/routing";
import { IconCheck } from "@/components/icons";

export function LandingPricing({
  initialPricing,
  locale,
}: {
  initialPricing: PublicPricing | null;
  locale: Locale;
}) {
  const t = useTranslations("Landing");
  const [pricing, setPricing] = useState<PublicPricing | null>(initialPricing);

  // Client-side fetch ensures immediate reactivity if pricing settings are updated
  useEffect(() => {
    let active = true;
    apiFetch<PublicPricing>("/api/v1/pricing").then((res) => {
      if (active && res.ok) {
        setPricing(res);
      }
    });
    return () => {
      active = false;
    };
  }, []);

  const num = new Intl.NumberFormat(locale);
  const currency = pricing?.currency ?? "USD";
  const formatMoney = (cents: number) => {
    return new Intl.NumberFormat(locale, {
      style: "currency",
      currency,
      maximumFractionDigits: cents % 100 === 0 ? 0 : 2,
    }).format(cents / 100);
  };

  const sessionRateCents = pricing?.sessionPriceCents ?? LIST_SESSION_PRICE_CENTS;
  const activePkg =
    pricing?.packages && pricing.packages.length > 0 ? pricing.packages[0] : null;
  const pkgSessions = activePkg?.sessionsCount ?? SESSION_PACKAGE.sessions;
  const pkgDiscountBps = activePkg?.discountBps ?? SESSION_PACKAGE.discountBps;
  const packageTotalCents =
    activePkg && activePkg.priceCents > 0
      ? activePkg.priceCents
      : (sessionRateCents - Math.ceil((sessionRateCents * pkgDiscountBps) / 10_000)) *
        pkgSessions;
  const packageUnitCents = Math.round(packageTotalCents / pkgSessions);

  const reducedDiscountBps = pricing?.tierDiscounts?.["reduced"] ?? 2000;
  const studentCents =
    pricing?.tierMaxPrices?.["reduced"] ??
    (sessionRateCents - Math.ceil((sessionRateCents * reducedDiscountBps) / 10_000));

  const carePlan =
    pricing?.plans?.find((p) => p.key === "care_monthly") ??
    pricing?.plans?.[0] ??
    null;
  const careSessions = carePlan?.sessionsCount ?? CARE_PLAN.sessionsPerPeriod;
  const careTotalCents = carePlan?.priceCents ?? CARE_PLAN.priceCents;
  const careUnitCents = Math.round(careTotalCents / careSessions);
  const carePlanName =
    locale === "fa" && carePlan?.nameFa
      ? carePlan.nameFa
      : (carePlan?.name ?? "RONAS Care Monthly");

  const rates = [
    {
      key: "intro",
      detail: t("pricing.tiers.intro.detail"),
      price: t("pricing.free"),
      unit: null,
      note: null,
      strikethrough: null,
    },
    {
      key: "single",
      detail: t("pricing.tiers.single.detail"),
      price: formatMoney(sessionRateCents),
      unit: t("pricing.perSession"),
      note: null,
      strikethrough: null,
    },
    {
      key: "package",
      detail: t("pricing.packageDetail", { count: num.format(pkgSessions) }),
      price: formatMoney(packageUnitCents),
      unit: t("pricing.perSession"),
      note: `${formatMoney(packageTotalCents)} ${t("pricing.total")}`,
      strikethrough: formatMoney(sessionRateCents),
    },
    {
      key: "student",
      detail: t("pricing.tiers.student.detail"),
      price: formatMoney(studentCents),
      unit: t("pricing.perSession"),
      note: null,
      strikethrough: null,
    },
  ] as const;

  return (
    <>
      {/* Pricing cards: stacked on phones, two across on tablets, one row of
          four on desktop. No horizontal scroller: centred overflow hid the
          first card under RTL (audit F-38). */}
      <RevealSection delay={0.1} className="mb-14">
        <div className="mx-auto grid max-w-sm grid-cols-1 gap-4 sm:max-w-none sm:grid-cols-2 lg:grid-cols-4">
          {rates.map((rate, i) => {
            const isSingleSession = rate.key === "single";

            return (
              <RevealSection
                key={rate.key}
                delay={0.08 + i * 0.06}
                className="flex flex-col"
              >
                <div
                  className={`group flex w-full flex-1 flex-col rounded-card border transition-all duration-300 ${
                    isSingleSession
                      ? "border-brand bg-gradient-to-br from-surface via-surface to-brand-wash shadow-lg ring-1 ring-brand/10"
                      : "border-line bg-surface hover:border-line-strong hover:shadow-md"
                  }`}
                >
                  {/* Price tier header */}
                  <div className="flex flex-col border-b border-line/50 px-5 py-4">
                    <div className="flex items-start justify-between gap-2">
                      <div className="flex-1">
                        <p className="font-semibold leading-snug text-ink">
                          {t(`pricing.tiers.${rate.key}.title`)}
                        </p>
                      </div>
                      {isSingleSession ? (
                        <span className="ms-2 shrink-0 whitespace-nowrap rounded-full bg-gold/15 px-2.5 py-1 text-xs font-semibold text-gold-ink">
                          {t("pricing.popular")}
                        </span>
                      ) : null}
                    </div>
                    <p className="mt-2 text-xs leading-relaxed text-mist">
                      {rate.detail}
                    </p>
                  </div>

                  {/* Price display */}
                  <div className="flex items-baseline gap-2 px-5 py-5">
                    <span
                      className={`${
                        isSingleSession ? "text-brand" : "text-ink"
                      } display text-3xl leading-none`}
                    >
                      {rate.price}
                    </span>
                    {rate.unit ? (
                      <span className="text-xs text-mist">{rate.unit}</span>
                    ) : null}
                  </div>

                  {/* Package note with clear savings and original rate */}
                  {rate.note ? (
                    <div className="mb-3 px-5">
                      <p className="text-xs leading-relaxed text-mist">
                        <span>{rate.note}</span>
                        {rate.strikethrough ? (
                          <span className="ms-1.5 inline-block text-mist/75">
                            ·{" "}
                            <span>
                              {t("pricing.insteadOf", {
                                price: rate.strikethrough,
                              })}
                            </span>
                          </span>
                        ) : null}
                      </p>
                    </div>
                  ) : null}

                  {/* CTA Button */}
                  <div className="flex-1" aria-hidden />
                  <div className="px-5 py-3">
                    <Link
                      href="/onboarding"
                      className={`block w-full rounded-btn py-2.5 text-center text-xs font-semibold transition-all ${
                        isSingleSession
                          ? "bg-brand text-on-brand shadow-md hover:bg-brand-deep hover:shadow-lg"
                          : "border border-line bg-surface text-ink hover:border-brand hover:text-brand"
                      }`}
                    >
                      {t("pricing.choose")}
                    </Link>
                  </div>
                </div>
              </RevealSection>
            );
          })}
        </div>
      </RevealSection>

      {/* Care Monthly Subscription Feature Banner */}
      <RevealSection delay={0.3} className="mx-auto mb-16 max-w-3xl">
        <div className="flex flex-col items-center justify-between gap-5 rounded-2xl border border-brand/20 bg-gradient-to-r from-surface via-brand-wash/40 to-surface p-6 shadow-sm sm:flex-row sm:px-8 sm:py-6">
          <div className="flex-1 text-center sm:text-start">
            <div className="inline-flex items-center gap-1.5 rounded-full bg-brand/10 px-2.5 py-0.5 text-xs font-semibold text-brand">
              <IconCheck className="h-3.5 w-3.5" />
              <span>{t("pricing.careMonthlyBadge")}</span>
            </div>
            <h3 className="mt-2 text-base font-bold text-ink sm:text-lg">
              {carePlanName}
            </h3>
            <p className="mt-1 text-xs leading-relaxed text-mist sm:text-sm">
              {t("pricing.careMonthlyDesc", {
                count: num.format(careSessions),
                price: formatMoney(careTotalCents),
                perSession: formatMoney(careUnitCents),
              })}
            </p>
          </div>
          <div className="shrink-0">
            <Link
              href="/plans"
              className="btn btn-outline-band whitespace-nowrap px-5 py-2.5 text-xs font-semibold"
            >
              {t("pricing.careMonthlyCta")}
            </Link>
          </div>
        </div>
      </RevealSection>
    </>
  );
}
