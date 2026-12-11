import { dateFormatter } from "@/lib/dates";
import { getTranslations, getLocale } from "next-intl/server";
import { redirect, Link } from "@/i18n/navigation";
import { apiFetch, withQuery } from "@/lib/api";
import {
  IconArrow,
  IconCalendar,
  IconChart,
  IconFlag,
  IconHeartMessage,
  IconPeople,
} from "@/components/icons";
import { getAccountContext } from "@/lib/session";
import {
  toListItem,
  type ClientBooking,
  type TherapistBooking,
  type TherapistEarnings,
} from "@/features/booking/types";
import type { Billing } from "@/features/payments/types";
import { BookingList } from "@/features/booking/components/booking-list";
import { CalendarFeedLink } from "@/features/booking/components/calendar-feed-link";
import { PayoutOnboardingButton } from "@/features/payments/components/billing-buttons";
import { CalendarConnections } from "@/features/calendar-sync/components/calendar-connections";
import { TherapistDocuments } from "@/features/vetting/components/therapist-documents";
import { loadCalendarPanel } from "@/features/calendar-sync/server";

export default async function DashboardPage() {
  const locale = await getLocale();
  const account = await getAccountContext();
  // The shell has already guarded these; this is the type narrowing.
  if (!account || account.role === "onboarding" || account.role === "admin") {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  const t = await getTranslations("Dashboard");
  const tSessions = await getTranslations("Sessions");

  const panel = await loadCalendarPanel();
  const calendar = (
    <>
      <CalendarFeedLink active={panel.feedActive} origin={panel.origin} />
      <CalendarConnections available={panel.available} connected={panel.connected} />
    </>
  );

  const today = dateFormatter(locale, {
    dateStyle: "full",
    timeZone: account.profile.timezone,
  }).format(new Date());
  // Persian reads its own digits — every bare count goes through Intl too.
  const num = new Intl.NumberFormat(locale);

  if (account.role === "therapist") {
    const profile = account.profile;
    const [upcomingRes, earningsRes] = await Promise.all([
      apiFetch<{ bookings: TherapistBooking[] }>("/api/v1/therapist/bookings"),
      apiFetch<TherapistEarnings>("/api/v1/therapist/earnings"),
    ]);
    const upcoming = upcomingRes.ok ? upcomingRes.bookings.map(toListItem) : [];
    const earnings: TherapistEarnings = earningsRes.ok
      ? earningsRes
      : { deliveredCents: 0, upcomingCents: 0, currency: "USD" };
    const tPayments = await getTranslations("Payments");
    const tVetting = await getTranslations("Vetting.documents");
    const documentsCard = (
      <section className="card p-6" id="vetting-documents">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="display text-xl font-semibold">{tVetting("heading")}</h2>
          <span className="rounded-full bg-surface px-3 py-1 text-xs font-medium ring-1 ring-line">
            {tVetting(`status.${profile.vettingStatus}`)}
          </span>
        </div>
        <div className="mt-4">
          <TherapistDocuments locked={profile.vettingCredentials === "passed"} />
        </div>
      </section>
    );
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

        {profile.vettingStatus !== "approved" && documentsCard}

        {!profile.payoutsEnabled && (
          <section className="card p-6">
            <h2 className="eyebrow">{tPayments("payoutsHeading")}</h2>
            <div className="mt-3 flex flex-wrap items-center justify-between gap-4">
              <p className="text-sm text-mist">{tPayments("payoutsPending")}</p>
              <PayoutOnboardingButton />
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

        {profile.vettingStatus === "approved" && documentsCard}
      </div>
    );
  }

  // ---- client panel ----
  const profile = account.profile;
  const [upcomingRes, billingRes] = await Promise.all([
    apiFetch<{ bookings: ClientBooking[] }>(withQuery("/api/v1/bookings", { scope: "upcoming" })),
    apiFetch<Billing>("/api/v1/billing"),
  ]);
  const upcoming = upcomingRes.ok ? upcomingRes.bookings.map(toListItem) : [];
  const billing = billingRes.ok ? billingRes : null;
  const subscriptionCredits = billing?.credits ?? null;
  const packageRemaining = billing?.packages.remaining ?? 0;
  const delivered = billing?.model?.deliveredSessions ?? 0;

  const creditsLeft = (subscriptionCredits?.remaining ?? 0) + packageRemaining;
  const planLabel = subscriptionCredits
    ? t("planMonthly")
    : packageRemaining > 0
      ? t("planPackage")
      : t("planPayPerSession");

  const next = upcoming[0];
  const nextLabel = next
    ? dateFormatter(locale, {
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
