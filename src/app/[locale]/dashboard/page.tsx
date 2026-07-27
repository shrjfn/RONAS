import { getTranslations, getLocale } from "next-intl/server";
import { eq } from "drizzle-orm";
import { redirect, Link } from "@/i18n/navigation";
import { db } from "@/db";
import { calendarConnections } from "@/db/schema";
import {
  IconArrow,
  IconCalendar,
  IconChart,
  IconFlag,
  IconHeartMessage,
  IconPeople,
} from "@/components/icons";
import { getAccountContext } from "@/features/account/queries";
import {
  getTherapistEarnings,
  getUpcomingClientBookings,
  getUpcomingTherapistBookings,
} from "@/features/booking/queries";
import { BookingList } from "@/features/booking/components/booking-list";
import { CalendarFeedLink } from "@/features/booking/components/calendar-feed-link";
import { ensureCalendarToken } from "@/features/booking/calendar";
import {
  getDeliveredSessionCount,
  getPackageCredits,
  getSubscriptionCredits,
} from "@/features/payments/queries";
import { PayoutOnboardingButton } from "@/features/payments/components/billing-buttons";
import { CalendarConnections } from "@/features/calendar-sync/components/calendar-connections";
import { isProviderConfigured } from "@/lib/calendar-sync";

export default async function DashboardPage() {
  const locale = await getLocale();
  const account = await getAccountContext();
  // The shell has already guarded these; this is the type narrowing.
  if (!account || account.role === "onboarding") {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  const t = await getTranslations("Dashboard");
  const tSessions = await getTranslations("Sessions");

  const calendarFeedUrl = `${process.env.BETTER_AUTH_URL ?? "http://localhost:3000"}/api/calendar/${await ensureCalendarToken(account.user.id)}`;
  const connected = (
    await db.query.calendarConnections.findMany({
      where: eq(calendarConnections.userId, account.user.id),
    })
  ).map((c) => c.provider);
  const calendar = (
    <>
      <CalendarFeedLink url={calendarFeedUrl} />
      <CalendarConnections
        available={(["google", "outlook"] as const).filter(isProviderConfigured)}
        connected={connected}
      />
    </>
  );

  const today = new Intl.DateTimeFormat(locale, {
    dateStyle: "full",
    timeZone: account.profile.timezone,
  }).format(new Date());
  // Persian reads its own digits — every bare count goes through Intl too.
  const num = new Intl.NumberFormat(locale);

  if (account.role === "therapist") {
    const profile = account.profile;
    const [upcoming, earnings] = await Promise.all([
      getUpcomingTherapistBookings(profile.id),
      getTherapistEarnings(profile.id),
    ]);
    const tPayments = await getTranslations("Payments");
    const money = (cents: number) =>
      new Intl.NumberFormat(locale, { style: "currency", currency: earnings.currency }).format(
        cents / 100
      );

    return (
      <div className="space-y-10">
        <Greeting
          eyebrow={t("roleTherapist")}
          title={t("welcome", { name: account.user.name })}
          subtitle={today}
        />

        <div className="grid gap-4 sm:grid-cols-3">
          <Stat label={tSessions("upcoming")} value={num.format(upcoming.length)} />
          <Stat label={tPayments("earningsDelivered")} value={money(earnings.deliveredCents)} />
          <Stat label={tPayments("earningsUpcoming")} value={money(earnings.upcomingCents)} />
        </div>

        {!profile.payoutsEnabled && (
          <section className="card p-6">
            <h2 className="eyebrow">{tPayments("payoutsHeading")}</h2>
            <div className="mt-3 flex flex-wrap items-center justify-between gap-4">
              <p className="text-sm text-mist">{tPayments("payoutsPending")}</p>
              <PayoutOnboardingButton resume={Boolean(profile.stripeAccountId)} />
            </div>
          </section>
        )}

        <section className="card p-6">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h2 className="display text-xl font-semibold">{tSessions("upcoming")}</h2>
            <Link
              href="/availability"
              className="text-sm font-medium text-brand-deep hover:underline"
            >
              {tPayments("editAvailability")}
            </Link>
          </div>
          <div className="mt-5">
            <BookingList bookings={upcoming} timezone={profile.timezone} />
          </div>
          {calendar}
        </section>
      </div>
    );
  }

  // ---- client panel ----
  const profile = account.profile;
  const [upcoming, subscriptionCredits, packageCredits, delivered] = await Promise.all([
    getUpcomingClientBookings(profile.id),
    getSubscriptionCredits(profile.id),
    getPackageCredits(profile.id),
    getDeliveredSessionCount(profile.id),
  ]);

  const creditsLeft = (subscriptionCredits?.remaining ?? 0) + packageCredits.remaining;
  const planLabel = subscriptionCredits
    ? t("planMonthly")
    : packageCredits.remaining > 0
      ? t("planPackage")
      : t("planPayPerSession");

  const next = upcoming[0];
  const nextLabel = next
    ? new Intl.DateTimeFormat(locale, {
        timeZone: profile.timezone,
        weekday: "long",
        day: "numeric",
        month: "long",
        hour: "numeric",
        minute: "2-digit",
      }).format(next.startsAt)
    : null;

  return (
    <div className="space-y-10">
      <Greeting
        eyebrow={t("roleClient")}
        title={t("welcome", { name: account.user.name })}
        subtitle={today}
      />

      {/* The one thing the panel exists to make easy: when the next session is,
          and how to get another one. */}
      <section className="card">
        <div className="flex flex-col gap-6 p-6 sm:flex-row sm:items-center sm:justify-between sm:p-8">
          <div className="min-w-0">
            <p className="eyebrow">{next ? t("nextSession") : t("noNextSession")}</p>
            {next ? (
              <>
                <p className="display mt-2 text-2xl font-semibold sm:text-3xl">{nextLabel}</p>
                <p className="mt-1.5 text-sm text-mist">
                  {(locale === "fa" && next.counterpartNameFa) || next.counterpartName}
                </p>
              </>
            ) : (
              <p className="mt-2 max-w-prose text-sm text-mist">{t("noNextSessionBody")}</p>
            )}
          </div>
          <div className="flex shrink-0 flex-wrap gap-3">
            {profile.selectedTherapistId ? (
              <Link href="/book" className="btn btn-primary px-6 py-3 text-sm">
                {t("bookSession")}
              </Link>
            ) : (
              <Link href="/matches" className="btn btn-primary px-6 py-3 text-sm">
                {t("viewMatches")}
              </Link>
            )}
          </div>
        </div>
      </section>

      <div className="grid gap-4 sm:grid-cols-3">
        <Stat label={t("statPlan")} value={planLabel} href="/dashboard/subscription" />
        <Stat
          label={t("statCredits")}
          value={num.format(creditsLeft)}
          href="/dashboard/subscription"
        />
        <Stat label={t("statCompleted")} value={num.format(delivered)} href="/progress" />
      </div>

      <div className="grid gap-6 lg:grid-cols-[1.6fr_1fr]">
        <section className="card p-6">
          <h2 className="display text-xl font-semibold">{tSessions("upcoming")}</h2>
          <div className="mt-5">
            <BookingList bookings={upcoming} timezone={profile.timezone} canReschedule />
          </div>
          {calendar}
        </section>

        <section className="card p-6">
          <h2 className="display text-xl font-semibold">{t("quickLinks")}</h2>
          <ul className="mt-5 space-y-1">
            {[
              { href: "/progress", icon: <IconChart size={18} />, label: t("viewProgress") },
              {
                href: "/messages",
                icon: <IconHeartMessage size={18} />,
                label: t("viewMessages"),
              },
              { href: "/groups", icon: <IconPeople size={18} />, label: t("viewGroups") },
              { href: "/dashboard/reports", icon: <IconFlag size={18} />, label: t("nav.reports") },
              { href: "/book", icon: <IconCalendar size={18} />, label: t("bookSession") },
            ].map((link) => (
              <QuickLink key={link.href} {...link} rtl={locale === "fa"} />
            ))}
          </ul>
        </section>
      </div>
    </div>
  );
}

function Greeting({
  eyebrow,
  title,
  subtitle,
}: {
  eyebrow: string;
  title: string;
  subtitle: string;
}) {
  return (
    <header>
      <p className="eyebrow">{eyebrow}</p>
      <h1 className="display mt-2 text-3xl font-bold sm:text-4xl">{title}</h1>
      <p className="mt-2 text-sm text-mist">{subtitle}</p>
    </header>
  );
}

/** A single number worth glancing at, optionally a way into its detail page. */
function Stat({ label, value, href }: { label: string; value: string; href?: string }) {
  const body = (
    <>
      <p className="text-xs font-medium uppercase tracking-[0.14em] text-mist">{label}</p>
      <p className="display mt-2 text-2xl font-semibold">{value}</p>
    </>
  );
  return href ? (
    <Link href={href} className="card card-hover block p-5">
      {body}
    </Link>
  ) : (
    <div className="card p-5">{body}</div>
  );
}

function QuickLink({
  href,
  icon,
  label,
  rtl,
}: {
  href: string;
  icon: React.ReactNode;
  label: string;
  /** the arrow points along the reading direction, so the caller resolves it */
  rtl: boolean;
}) {
  return (
    <li>
      <Link
        href={href}
        className="group flex items-center gap-3 rounded-btn px-3 py-2.5 text-sm font-medium transition hover:bg-canvas"
      >
        <span className="icon-tile h-9 w-9 shrink-0">{icon}</span>
        <span className="flex-1">{label}</span>
        <span className="text-mist opacity-50 transition-opacity group-hover:opacity-100">
          <IconArrow direction={rtl ? "start" : "end"} size={16} />
        </span>
      </Link>
    </li>
  );
}
