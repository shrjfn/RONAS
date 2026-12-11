import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { redirect, Link } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { getAccountContext } from "@/lib/session";
import type { Billing } from "@/features/payments/types";
import { CARE_PLAN, subscriptionPriceForTier } from "@/features/payments/pricing";
import { ManageBillingButton } from "@/features/payments/components/billing-buttons";
import { AutoRenewToggle } from "@/features/payments/components/auto-renew-toggle";

/** What the client is currently on: a monthly plan, prepaid packages, or neither. */
export default async function SubscriptionPage() {
  const locale = await getLocale();
  const account = await getAccountContext();
  if (!account) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  if (account.role !== "client") {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  const profile = account.profile;
  const billingRes = await apiFetch<Billing>("/api/v1/billing");
  const subscription = billingRes.ok ? billingRes.subscription : null;
  const credits = billingRes.ok ? billingRes.credits : null;
  const packages = billingRes.ok ? billingRes.packages : { packages: [], remaining: 0, next: null };
  const autoRenew = billingRes.ok ? billingRes.autoRenew : { optedIn: false, activatedAt: null };

  const t = await getTranslations("Account");
  const tPayments = await getTranslations("Payments");

  const money = (cents: number, currency: string) =>
    new Intl.NumberFormat(locale, {
      style: "currency",
      currency,
      maximumFractionDigits: cents % 100 === 0 ? 0 : 2,
    }).format(cents / 100);
  const date = (value: string) =>
    dateFormatter(locale, { dateStyle: "long", timeZone: profile.timezone }).format(new Date(value));

  const nothingActive = !subscription && packages.packages.length === 0;

  const autoRenewPlanPrice =
    billingRes.ok && billingRes.model?.subscriptionPriceCents
      ? money(billingRes.model.subscriptionPriceCents, billingRes.model.currency || CARE_PLAN.currency)
      : money(subscriptionPriceForTier(profile.budgetTier), CARE_PLAN.currency);

  return (
    <div className="max-w-3xl space-y-8">
      <header>
        <h1 className="display text-3xl font-bold">{t("subscriptionHeading")}</h1>
        <p className="mt-2 max-w-prose text-sm text-mist">{t("subscriptionIntro")}</p>
      </header>

      {subscription && (
        <section className="card p-6 sm:p-8">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div>
              <p className="eyebrow">{tPayments("plansEyebrow")}</p>
              <h2 className="display mt-2 text-2xl font-semibold">{tPayments("carePlanName")}</h2>
              <p className="mt-1 text-sm text-mist">
                {tPayments("pricePerMonth", {
                  price: money(subscription.priceCents, subscription.currency),
                })}
              </p>
            </div>
            <span
              className={`rounded-full px-3 py-1 text-xs font-medium ${
                subscription.status === "active"
                  ? "bg-brand-tint text-brand-deep"
                  : "bg-gold-soft/25 text-gold-ink"
              }`}
            >
              {t(`status.${subscription.status}`)}
            </span>
          </div>

          {credits && (
            <div className="mt-6">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <p className="text-sm font-medium">
                  {tPayments("creditsRemaining", {
                    remaining: credits.remaining,
                    total: subscription.sessionsPerPeriod,
                  })}
                </p>
                <p className="text-xs text-mist">
                  {t("renewsOn", { date: date(subscription.currentPeriodEnd) })}
                </p>
              </div>
              <div
                className="mt-2 h-2 w-full overflow-hidden rounded-full bg-brand-tint"
                role="img"
                aria-label={tPayments("creditsRemaining", {
                  remaining: credits.remaining,
                  total: subscription.sessionsPerPeriod,
                })}
              >
                <div
                  className="h-full rounded-full bg-brand transition-all"
                  style={{
                    inlineSize: `${(credits.remaining / subscription.sessionsPerPeriod) * 100}%`,
                  }}
                />
              </div>
              <p className="mt-2 text-xs text-mist">{tPayments("careFeatureNoRollover")}</p>
            </div>
          )}

          {subscription.status === "past_due" && (
            <p role="alert" className="mt-5 rounded-card border border-line bg-brand-wash p-4 text-sm">
              {t("pastDueNotice")}
            </p>
          )}

          <div className="mt-6">
            <ManageBillingButton />
          </div>
        </section>
      )}

      {packages.packages.length > 0 && (
        <section className="card p-6 sm:p-8">
          <h2 className="display text-xl font-semibold">{t("packagesHeading")}</h2>
          <ul className="mt-5 space-y-4">
            {packages.packages.map((p) => (
              <li key={p.id} className="rounded-card border border-line bg-canvas p-4">
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <p className="text-sm font-medium">
                    {t("packageCredits", { remaining: p.remaining, total: p.sessionsTotal })}
                  </p>
                  <p className="text-xs text-mist">
                    {t("expiresOn", { date: date(p.expiresAt) })}
                  </p>
                </div>
                <div className="mt-2 h-2 w-full overflow-hidden rounded-full bg-brand-tint">
                  <div
                    className="h-full rounded-full bg-brand"
                    style={{ inlineSize: `${(p.remaining / p.sessionsTotal) * 100}%` }}
                  />
                </div>
                <p className="mt-2 text-xs text-mist">
                  {t("packageUnitPrice", {
                    price: money(p.sessionPriceCents, p.currency),
                  })}
                </p>
              </li>
            ))}
          </ul>
          {/* Once these sessions are delivered the plan can take over — the
              client decides whether it does. */}
          {!subscription && (
            <AutoRenewToggle
              enabled={autoRenew.optedIn}
              planPrice={autoRenewPlanPrice}
            />
          )}
        </section>
      )}

      {nothingActive && (
        <section className="card p-6 sm:p-8">
          <h2 className="display text-xl font-semibold">{tPayments("noSubscription")}</h2>
          <p className="mt-2 max-w-prose text-sm text-mist">{t("payPerSessionBody")}</p>
          <div className="mt-6 flex flex-wrap gap-3">
            <Link href="/plans" className="btn btn-primary px-6 py-2.5 text-sm">
              {tPayments("viewPlans")}
            </Link>
            <Link href="/book" className="btn btn-outline px-6 py-2.5 text-sm">
              {t("bookInstead")}
            </Link>
          </div>
        </section>
      )}

      <p className="text-xs text-mist">{t("billingFootnote")}</p>
    </div>
  );
}
