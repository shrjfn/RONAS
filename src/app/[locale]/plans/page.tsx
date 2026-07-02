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

export default async function PlansPage() {
  const locale = await getLocale();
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

  const existing = await getClientSubscription(client.id);
  if (existing) {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  const t = await getTranslations("Payments");
  const priceCents = subscriptionPriceForTier(client.budgetTier);
  const price = new Intl.NumberFormat(locale, {
    style: "currency",
    currency: CARE_PLAN.currency,
    maximumFractionDigits: priceCents % 100 === 0 ? 0 : 2,
  }).format(priceCents / 100);

  return (
    <main className="flex min-h-dvh flex-col items-center justify-center bg-canvas px-5 py-16 text-ink">
      <section className="w-full max-w-md rounded-3xl border border-line bg-surface p-8 text-center">
        <p className="text-sm font-semibold uppercase tracking-wide text-mist">
          {t("plansEyebrow")}
        </p>
        <h1 className="display mt-2 text-3xl font-bold">{t("carePlanName")}</h1>
        <p className="mt-4 text-4xl font-bold">
          {t("pricePerMonth", { price })}
        </p>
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
        <Link href="/dashboard" className="mt-6 inline-block text-sm text-mist underline">
          {t("backToDashboard")}
        </Link>
      </section>
    </main>
  );
}
