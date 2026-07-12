import { headers } from "next/headers";
import { getTranslations, getLocale } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { SignOutButton } from "@/components/sign-out-button";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { getClientProfile, getTherapistProfile } from "@/features/onboarding/queries";
import {
  getTherapistEarnings,
  getUpcomingClientBookings,
  getUpcomingTherapistBookings,
} from "@/features/booking/queries";
import { BookingList } from "@/features/booking/components/booking-list";
import { CalendarFeedLink } from "@/features/booking/components/calendar-feed-link";
import { ensureCalendarToken } from "@/features/booking/calendar";
import { getSubscriptionCredits } from "@/features/payments/queries";
import {
  ManageBillingButton,
  PayoutOnboardingButton,
} from "@/features/payments/components/billing-buttons";
import { CalendarConnections } from "@/features/calendar-sync/components/calendar-connections";
import { isProviderConfigured } from "@/lib/calendar-sync";
import { db } from "@/db";
import { calendarConnections } from "@/db/schema";
import { eq } from "drizzle-orm";

export default async function DashboardPage() {
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });

  if (!session) {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  // Route users without a profile into onboarding first.
  const isTherapist = session.user.role === "therapist";
  // 2FA is mandatory for therapist accounts (CLAUDE.md).
  if (isTherapist && !session.user.twoFactorEnabled) {
    redirect({ href: "/security", locale });
    return null;
  }
  const profile = isTherapist
    ? await getTherapistProfile(session.user.id)
    : await getClientProfile(session.user.id);
  if (!profile) {
    redirect({ href: "/onboarding", locale });
    return null;
  }

  const upcoming = isTherapist
    ? await getUpcomingTherapistBookings(profile.id)
    : await getUpcomingClientBookings(profile.id);

  const credits = isTherapist ? null : await getSubscriptionCredits(profile.id);
  const earnings = isTherapist ? await getTherapistEarnings(profile.id) : null;

  const t = await getTranslations("Dashboard");
  const tPayments = await getTranslations("Payments");
  const tSessions = await getTranslations("Sessions");
  const tLanding = await getTranslations("Landing");
  const role = session.user.role === "therapist" ? t("roleTherapist") : t("roleClient");

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      <header className="border-b border-line">
        <div className="mx-auto flex h-16 w-full max-w-6xl items-center justify-between px-5 sm:px-8">
          <BrandLogo locale={locale} alt={tLanding("brand")} className="h-12 w-auto shrink-0" />
          <div className="flex items-center gap-3">
            <LocaleSwitcher />
            <SignOutButton />
          </div>
        </div>
      </header>

      <section className="mx-auto flex w-full max-w-2xl flex-1 flex-col items-center justify-center px-5 py-16 text-center">
        <h1 className="display text-3xl font-bold">{t("welcome", { name: session.user.name })}</h1>
        <p className="mt-3 rounded-full bg-brand-soft px-4 py-1 text-sm font-medium">{role}</p>
        {!isTherapist && (
          <div className="mt-8 flex flex-wrap justify-center gap-3">
            <Link
              href="/matches"
              className="inline-block rounded-full border border-line px-8 py-3 font-medium transition hover:bg-surface active:scale-[0.98]"
            >
              {t("viewMatches")}
            </Link>
            <Link
              href="/book"
              className="inline-block rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
            >
              {t("bookSession")}
            </Link>
          </div>
        )}

        <div className="mt-4 flex flex-wrap justify-center gap-3">
          {!isTherapist && (
            <>
              <Link
                href="/progress"
                className="inline-block rounded-full border border-line px-6 py-2 text-sm font-medium transition hover:bg-surface active:scale-[0.98]"
              >
                {t("viewProgress")}
              </Link>
              <Link
                href="/messages"
                className="inline-block rounded-full border border-line px-6 py-2 text-sm font-medium transition hover:bg-surface active:scale-[0.98]"
              >
                {t("viewMessages")}
              </Link>
            </>
          )}
          {isTherapist && (
            <Link
              href="/clients"
              className="inline-block rounded-full border border-line px-6 py-2 text-sm font-medium transition hover:bg-surface active:scale-[0.98]"
            >
              {t("viewClients")}
            </Link>
          )}
          <Link
            href="/groups"
            className="inline-block rounded-full border border-line px-6 py-2 text-sm font-medium transition hover:bg-surface active:scale-[0.98]"
          >
            {t("viewGroups")}
          </Link>
        </div>

        {!isTherapist && (
          <div className="mt-10 w-full rounded-2xl border border-line bg-surface p-5 text-start">
            <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
              {tPayments("subscriptionHeading")}
            </h2>
            {credits ? (
              <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
                <p className="text-sm">
                  {tPayments("creditsRemaining", {
                    remaining: credits.remaining,
                    total: credits.subscription.sessionsPerPeriod,
                  })}
                </p>
                <ManageBillingButton />
              </div>
            ) : (
              <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
                <p className="text-sm">{tPayments("noSubscription")}</p>
                <Link
                  href="/plans"
                  className="rounded-full border border-line px-6 py-2 text-sm font-medium transition hover:bg-canvas active:scale-[0.98]"
                >
                  {tPayments("viewPlans")}
                </Link>
              </div>
            )}
          </div>
        )}

        {isTherapist && earnings && (
          <div className="mt-10 w-full rounded-2xl border border-line bg-surface p-5 text-start">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
                {tPayments("earningsHeading")}
              </h2>
              <Link href="/availability" className="text-sm font-medium text-brand hover:underline">
                {tPayments("editAvailability")}
              </Link>
            </div>
            <div className="mt-3 flex flex-wrap gap-8 text-sm">
              <div>
                <p className="text-mist">{tPayments("earningsDelivered")}</p>
                <p className="mt-0.5 text-xl font-bold">
                  {new Intl.NumberFormat(locale, {
                    style: "currency",
                    currency: earnings.currency,
                  }).format(earnings.deliveredCents / 100)}
                </p>
              </div>
              <div>
                <p className="text-mist">{tPayments("earningsUpcoming")}</p>
                <p className="mt-0.5 text-xl font-bold">
                  {new Intl.NumberFormat(locale, {
                    style: "currency",
                    currency: earnings.currency,
                  }).format(earnings.upcomingCents / 100)}
                </p>
              </div>
            </div>
          </div>
        )}

        {isTherapist && "payoutsEnabled" in profile && (
          <div className="mt-10 w-full rounded-2xl border border-line bg-surface p-5 text-start">
            <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
              {tPayments("payoutsHeading")}
            </h2>
            <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
              {profile.payoutsEnabled ? (
                <p className="text-sm">{tPayments("payoutsEnabled")}</p>
              ) : (
                <>
                  <p className="text-sm">{tPayments("payoutsPending")}</p>
                  <PayoutOnboardingButton resume={Boolean(profile.stripeAccountId)} />
                </>
              )}
            </div>
          </div>
        )}

        <div className="mt-12 w-full text-start">
          <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
            {tSessions("upcoming")}
          </h2>
          <div className="mt-4">
            <BookingList bookings={upcoming} timezone={profile.timezone} canReschedule={!isTherapist} />
          </div>
          <CalendarFeedLink
            url={`${process.env.BETTER_AUTH_URL ?? "http://localhost:3000"}/api/calendar/${await ensureCalendarToken(session.user.id)}`}
          />
          <CalendarConnections
            available={(["google", "outlook"] as const).filter(isProviderConfigured)}
            connected={(
              await db.query.calendarConnections.findMany({
                where: eq(calendarConnections.userId, session.user.id),
              })
            ).map((c) => c.provider)}
          />
        </div>
      </section>
    </main>
  );
}
