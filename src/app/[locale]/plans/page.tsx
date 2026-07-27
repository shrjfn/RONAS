import { headers } from "next/headers";
import { getTranslations, getLocale } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { db } from "@/db";
import { eq } from "drizzle-orm";
import { clientProfiles } from "@/db/schema";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";
import { CARE_PLAN, SESSION_PACKAGE, subscriptionPriceForTier } from "@/features/payments/pricing";
import { getClientSubscription, getSessionModelState } from "@/features/payments/queries";
import { SubscribeButton } from "@/features/payments/components/subscribe-button";
import { PlanChooser } from "@/features/payments/components/plan-chooser";
import { getBookableTherapist, getOpenSlots, getRecurringSeries } from "@/features/booking/queries";

const FORMATS = ["video", "audio", "chat"] as const;
type SessionFormat = (typeof FORMATS)[number];

function money(locale: string, cents: number, currency: string) {
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
    maximumFractionDigits: cents % 100 === 0 ? 0 : 2,
  }).format(cents / 100);
}

/**
 * Payment step of the booking flow (PRD 4.4). Reached from /book with the
 * chosen slot: pay for that one session, or start the monthly plan, which
 * reserves the same weekday and time for four consecutive weeks. Without a
 * slot it stays the plain plan page reached from the dashboard.
 */
export default async function PlansPage({
  searchParams,
}: {
  searchParams: Promise<{ slot?: string; format?: string }>;
}) {
  const { slot, format: formatParam } = await searchParams;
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

  const t = await getTranslations("Payments");
  const existing = await getClientSubscription(client.id);
  const planPriceCents = subscriptionPriceForTier(client.budgetTier);
  const planPrice = money(locale, planPriceCents, CARE_PLAN.currency);

  const slotMs = Number(slot);
  const inBookingFlow = Number.isSafeInteger(slotMs) && slotMs > 0;

  // --- Plain plan page (from the dashboard) ---
  if (!inBookingFlow) {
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
          <Link
            href={{ pathname: "/pay", query: { plan: CARE_PLAN.id } }}
            className="mt-6 block text-sm font-medium text-brand hover:underline"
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

  // --- Payment step of the booking flow ---
  if (!client.selectedTherapistId) {
    redirect({ href: "/matches", locale });
    return null;
  }
  const therapist = await getBookableTherapist(client.selectedTherapistId);
  if (!therapist) {
    redirect({ href: "/matches", locale });
    return null;
  }

  const format: SessionFormat = FORMATS.includes(formatParam as SessionFormat)
    ? (formatParam as SessionFormat)
    : "video";

  const tLanding = await getTranslations("Landing");
  const therapistName = (locale === "fa" && therapist.nameFa) || therapist.name;

  const header = (
    <header className="border-b border-line">
      <div className="mx-auto flex h-16 w-full max-w-6xl items-center justify-between px-5 sm:px-8">
        <BrandLogo locale={locale} alt={tLanding("brand")} className="h-12 w-auto shrink-0" />
        <div className="flex items-center gap-3">
          <LocaleSwitcher />
          <Link
            href="/book"
            className="rounded-full border border-line px-4 py-1.5 text-sm font-medium transition hover:bg-surface active:scale-[0.98]"
          >
            {t("changeTime")}
          </Link>
        </div>
      </div>
    </header>
  );

  // The slot must still be open — the client may have sat on this page, or
  // come back from an abandoned checkout.
  const open = await getOpenSlots(therapist.id, therapist.timezone);
  const chosen = open.find((s) => s.getTime() === slotMs);
  if (!chosen) {
    return (
      <main className="flex min-h-dvh flex-col bg-canvas text-ink">
        {header}
        <section className="mx-auto w-full max-w-3xl flex-1 px-5 py-14 sm:px-8">
          <h1 className="display text-3xl font-semibold">{t("slotTakenHeading")}</h1>
          <p className="mt-3 max-w-prose text-mist">{t("slotTakenBody")}</p>
          <Link
            href="/book"
            className="mt-8 inline-block rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
          >
            {t("pickAnotherTime")}
          </Link>
        </section>
      </main>
    );
  }

  const series = await getRecurringSeries(therapist.id, therapist.timezone, chosen);
  const state = await getSessionModelState(
    { id: client.id, budgetTier: client.budgetTier, autoRenewOptIn: client.autoRenewOptIn },
    { sessionPriceCents: therapist.sessionPriceCents, currency: therapist.currency }
  );
  const when = new Intl.DateTimeFormat(locale, {
    timeZone: client.timezone,
    weekday: "long",
    month: "long",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  }).format(chosen);

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      {header}
      <section className="mx-auto w-full max-w-3xl flex-1 px-5 py-14 sm:px-8">
        <span className="eyebrow">{t("plansEyebrow")}</span>
        <h1 className="display mt-3 text-3xl font-semibold sm:text-4xl">{t("chooseHeading")}</h1>
        <p className="mt-3 max-w-prose text-mist">
          {t("chooseSubheading", { name: therapistName, when })}
        </p>
        <div className="mt-10">
          <PlanChooser
            therapistId={therapist.id}
            slotMs={chosen.getTime()}
            format={format}
            timezone={client.timezone}
            sessionPrice={money(locale, state.singlePriceCents, state.currency)}
            planPrice={money(locale, state.subscriptionPriceCents, CARE_PLAN.currency)}
            sessionsPerPeriod={CARE_PLAN.sessionsPerPeriod}
            packagePrice={money(locale, state.packageTotalCents, state.currency)}
            packageSessionPrice={money(locale, state.packageUnitPriceCents, state.currency)}
            sessionsPerPackage={state.sessionsPerPackage}
            packageValidityDays={SESSION_PACKAGE.validityDays}
            packageCreditsRemaining={state.packageRemaining}
            autoRenewOptIn={state.autoRenewOptIn}
            planReady={state.planReady}
            series={series.map((o) => ({ startsAtMs: o.startsAt.getTime(), available: o.available }))}
            subscribed={state.hasSubscription}
            creditsRemaining={state.subscriptionRemaining}
            slidingScale={client.budgetTier !== "standard"}
          />
        </div>
        <CrisisNotice className="mt-10" />
      </section>
    </main>
  );
}
