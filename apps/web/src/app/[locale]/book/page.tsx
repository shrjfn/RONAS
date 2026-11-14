
import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { getAccountContext } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import type { BookableTherapist, BookingDetail, RecurringOccurrence } from "@/features/booking/types";
import type { MatchesResponse } from "@/features/matching/types";
import type { Billing } from "@/features/payments/types";
import { INTRO_SESSION_DURATION_MIN } from "@/features/onboarding/intro";
import { RECURRING_WEEKS } from "@/features/booking/constants";
import { SlotPicker } from "@/features/booking/components/slot-picker";
import { BookingFlow } from "@/features/booking/components/booking-flow";
import { isChoice, isFormat } from "@/features/booking/choices";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";
import { CARE_PLAN, SESSION_PACKAGE } from "@/features/payments/pricing";

function money(locale: string, cents: number, currency: string) {
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
    maximumFractionDigits: cents % 100 === 0 ? 0 : 2,
  }).format(cents / 100);
}

/**
 * The booking flow (PRD 4.4): choose how you pay, then the day, then the
 * time. Payment comes first because it decides what a chosen time means — a
 * single session books it once, the monthly plan reserves that weekday and
 * time for four weeks. `?slot=&format=&plan=` carries a client's earlier
 * choices back here after an abandoned checkout.
 */
export default async function BookPage({
  searchParams,
}: {
  searchParams: Promise<{ reschedule?: string; slot?: string; format?: string; plan?: string }>;
}) {
  const { reschedule, slot, format, plan } = await searchParams;
  const locale = await getLocale();
  const account = await getAccountContext();
  if (!account) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  if (account.user.role !== "client") {
    redirect({ href: "/dashboard", locale });
    return null;
  }
  if (account.role !== "client") {
    redirect({ href: "/onboarding", locale });
    return null;
  }
  const profile = account.profile;
  if (!profile.selectedTherapistId) {
    redirect({ href: "/matches", locale });
    return null;
  }

  const slotsRes = await apiFetch<{ startsAtMs: number[]; therapist: BookableTherapist }>(
    `/api/v1/therapists/${profile.selectedTherapistId}/slots`
  );
  if (!slotsRes.ok) {
    redirect({ href: "/matches", locale });
    return null;
  }
  const therapist = slotsRes.therapist;

  // Reschedule mode: only for the client's own upcoming confirmed booking
  // with this therapist; otherwise fall back to a normal booking.
  let rescheduleBookingId: string | undefined;
  if (reschedule) {
    const existingRes = await apiFetch<{ booking: BookingDetail }>(
      `/api/v1/bookings/${encodeURIComponent(reschedule)}`
    );
    const existing = existingRes.ok ? existingRes.booking : null;
    // Past-start guard lives in the reschedule endpoint, which re-validates.
    if (
      existing &&
      existing.clientId === profile.id &&
      existing.therapistId === therapist.id &&
      existing.status === "confirmed"
    ) {
      rescheduleBookingId = existing.id;
    }
  }

  // The API computes the slots and the series from one clock, so a slot can
  // never appear on the rail with no series behind it.
  const slotsMs = slotsRes.startsAtMs;
  const t = await getTranslations("Booking");
  const tLanding = await getTranslations("Landing");


  const header = (
    <header className="border-b border-line">
      <div className="mx-auto flex h-16 w-full max-w-6xl items-center justify-between px-5 sm:px-8">
        <BrandLogo locale={locale} alt={tLanding("brand")} className="h-12 w-auto shrink-0" />
        <div className="flex items-center gap-3">
          <LocaleSwitcher />
          <Link
            href="/dashboard"
            className="rounded-full border border-line px-4 py-1.5 text-sm font-medium transition hover:bg-surface active:scale-[0.98]"
          >
            {t("dashboard")}
          </Link>
        </div>
      </div>
    </header>
  );

  // --- Moving an existing booking: the calendar and nothing else ---
  if (rescheduleBookingId) {
    return (
      <main className="flex min-h-dvh flex-col bg-canvas text-ink">
        {header}
        <section className="mx-auto w-full max-w-3xl flex-1 px-5 py-14 sm:px-8">
          <span className="eyebrow">{t("eyebrow")}</span>
          <h1 className="display mt-3 text-3xl font-semibold sm:text-4xl">
            {t("heading", { name: (locale === "fa" && therapist.nameFa) || therapist.name })}
          </h1>
          <p className="mt-3 max-w-prose text-mist">{t("rescheduleSubheading")}</p>
          <p className="mt-2 max-w-prose text-sm text-mist">
            {t("cancellationPolicy", { hours: therapist.cancellationWindowHours })}
          </p>
          <div className="mt-10">
            <SlotPicker
              slotsMs={slotsMs}
              timezone={profile.timezone}
              rescheduleBookingId={rescheduleBookingId}
            />
          </div>
          <CrisisNotice className="mt-10" />
        </section>
      </main>
    );
  }

  // --- New booking: plan, then day, then time ---
  // A client who skipped the intro offer (or landed here straight from the
  // dashboard) can still take it — nothing is spent until it is booked.
  const [seriesRes, billingRes, matchesRes] = await Promise.all([
    apiFetch<{ seriesBySlot: Record<string, RecurringOccurrence[]> }>(
      `/api/v1/therapists/${therapist.id}/recurring`
    ),
    apiFetch<Billing>("/api/v1/billing"),
    apiFetch<MatchesResponse>("/api/v1/matches"),
  ]);
  if (!billingRes.ok || !billingRes.model) {
    redirect({ href: "/matches", locale });
    return null;
  }
  const state = billingRes.model;
  const gateways = billingRes.gateways;
  const seriesBySlot = seriesRes.ok ? seriesRes.seriesBySlot : {};
  // The API reports the intro as on offer ("intro") only while it is unused
  // and the client opted in.
  const introOffered = matchesRes.ok && matchesRes.introMode === "intro";

  // Show the price the client will actually pay (sliding scale applied).
  const price = money(locale, state.singlePriceCents, state.currency);

  // A slot carried back from an abandoned checkout only counts if it is still
  // open — otherwise the rail comes up empty and we say why.
  const carriedSlot = Number(slot);
  const carriedIsOpen = Number.isSafeInteger(carriedSlot) && slotsMs.includes(carriedSlot);
  const slotGone = Boolean(slot) && !carriedIsOpen;

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      {header}
      <section className="mx-auto w-full max-w-3xl flex-1 px-5 py-14 sm:px-8">
        <span className="eyebrow">{t("eyebrow")}</span>
        <h1 className="display mt-3 text-3xl font-semibold sm:text-4xl">
          {t("heading", { name: (locale === "fa" && therapist.nameFa) || therapist.name })}
        </h1>
        <p className="mt-3 max-w-prose text-mist">{t("subheading", { price })}</p>
        <p className="mt-2 max-w-prose text-sm text-mist">
          {t("cancellationPolicy", { hours: therapist.cancellationWindowHours })}
        </p>
        {introOffered && (
          <p className="mt-4 max-w-prose rounded-card border border-line bg-brand-soft p-4 text-sm">
            {t("intro.available", {
              minutes: new Intl.NumberFormat(locale).format(INTRO_SESSION_DURATION_MIN),
            })}{" "}
            <Link href="/book/intro" className="font-medium text-brand hover:underline">
              {t("intro.availableLink")}
            </Link>
          </p>
        )}
        {slotGone && (
          <p role="alert" className="mt-6 max-w-prose text-sm font-medium">
            {t("slotGoneNotice")}
          </p>
        )}
        <div className="mt-10">
          <BookingFlow
            therapistId={therapist.id}
            slotsMs={slotsMs}
            seriesBySlot={seriesBySlot}
            timezone={profile.timezone}
            sessionPrice={money(locale, state.singlePriceCents, state.currency)}
            planPrice={money(locale, state.subscriptionPriceCents, state.currency || CARE_PLAN.currency)}
            sessionsPerPeriod={state.sessionsPerPeriod ?? CARE_PLAN.sessionsPerPeriod}
            packagePrice={money(locale, state.packageTotalCents, state.currency)}
            packageSessionPrice={money(locale, state.packageUnitPriceCents, state.currency)}
            sessionsPerPackage={state.sessionsPerPackage}
            packageValidityDays={state.packageValidityDays ?? SESSION_PACKAGE.validityDays}
            packageCreditsRemaining={state.packageRemaining}
            recurringWeeks={RECURRING_WEEKS}
            autoRenewOptIn={state.autoRenewOptIn}
            planReady={state.planReady}
            subscribed={state.hasSubscription}
            creditsRemaining={state.subscriptionRemaining}
            slidingScale={profile.budgetTier !== "standard"}
            gateways={gateways}
            initialChoice={isChoice(plan) ? plan : null}
            initialSlotMs={carriedIsOpen ? carriedSlot : null}
            initialFormat={isFormat(format) ? format : "video"}
          />
        </div>
        <CrisisNotice className="mt-10" />
      </section>
    </main>
  );
}
