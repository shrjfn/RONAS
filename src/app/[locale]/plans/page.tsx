import { headers } from "next/headers";
import { getTranslations, getLocale } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { db } from "@/db";
import { eq } from "drizzle-orm";
import { clientProfiles } from "@/db/schema";
import { CARE_PLAN, subscriptionPriceForTier } from "@/features/payments/pricing";
import { getClientSubscription } from "@/features/payments/queries";
import { SubscribeButton } from "@/features/payments/components/subscribe-button";

function money(locale: string, cents: number, currency: string) {
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
    maximumFractionDigits: cents % 100 === 0 ? 0 : 2,
  }).format(cents / 100);
}

/**
 * The plain plan page reached from the dashboard (PRD 4.4). Choosing a plan
 * as part of booking happens on /book, which now runs plan → day → time on
 * one page; a `?slot=` here is an older link (or a stale Stripe cancel URL)
 * and hands straight over to it.
 */
export default async function PlansPage({
  searchParams,
}: {
  searchParams: Promise<{ slot?: string; format?: string; plan?: string }>;
}) {
  const { slot, format: formatParam, plan: planParam } = await searchParams;
  const locale = await getLocale();

  // Booking carries its own plan step now, so a slot belongs on /book — the
  // client's earlier choices travel with the redirect rather than being lost.
  const slotMs = Number(slot);
  if (Number.isSafeInteger(slotMs) && slotMs > 0) {
    redirect({
      href: {
        pathname: "/book",
        query: {
          slot: String(slotMs),
          ...(formatParam ? { format: formatParam } : {}),
          ...(planParam ? { plan: planParam } : {}),
        },
      },
      locale,
    });
    return null;
  }

  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) {
    redirect({ href: "/onboarding", locale });
    return null;
  }

  const t = await getTranslations("Payments");
  const existing = await getClientSubscription(client.id);
  const planPriceCents = subscriptionPriceForTier(client.budgetTier);
  const planPrice = money(locale, planPriceCents, CARE_PLAN.currency);

  if (existing) {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  return (
    <main className="flex min-h-dvh flex-col items-center justify-center bg-canvas px-5 py-16 text-ink">
      <section className="w-full max-w-md rounded-3xl border border-line bg-surface p-8 text-center">
        <p className="text-sm font-semibold uppercase tracking-wide text-mist">
          {t("plansEyebrow")}
        </p>
        <h1 className="display mt-2 text-3xl font-bold">{t("carePlanName")}</h1>
        <p className="mt-4 text-4xl font-bold">{t("pricePerMonth", { price: planPrice })}</p>
        {client.budgetTier !== "standard" && (
          <p className="mt-1 text-sm text-mist">{t("slidingScaleApplied")}</p>
        )}
        <ul className="mt-6 space-y-2 text-start text-sm">
          <li>• {t("careFeatureSessions", { count: CARE_PLAN.sessionsPerPeriod })}</li>
          <li>• {t("careFeatureCancel")}</li>
          <li>• {t("careFeatureNoRollover")}</li>
        </ul>
        <div className="mt-8">
          <SubscribeButton label={t("subscribe")} pendingLabel={t("redirecting")} />
        </div>
        {/* Booking a specific time — and paying for it — starts on /book. */}
        <Link
          href="/book"
          className="mt-6 block text-sm font-medium text-brand hover:underline"
        >
          {t("bookInstead")}
        </Link>
        <Link
          href={{ pathname: "/pay", query: { plan: CARE_PLAN.id } }}
          className="mt-4 block text-sm font-medium text-brand hover:underline"
        >
          {t("payManually")}
        </Link>
        <Link href="/dashboard" className="mt-4 inline-block text-sm text-mist underline">
          {t("backToDashboard")}
        </Link>
      </section>
    </main>
  );
}
