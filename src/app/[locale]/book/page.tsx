import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { getClientProfile } from "@/features/onboarding/queries";
import { getBookableTherapist, getBookingById, getOpenSlots } from "@/features/booking/queries";
import { SlotPicker } from "@/features/booking/components/slot-picker";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";
import { applySlidingScale } from "@/features/payments/pricing";

export default async function BookPage({
  searchParams,
}: {
  searchParams: Promise<{ reschedule?: string }>;
}) {
  const { reschedule } = await searchParams;
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  if (session.user.role !== "client") {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  const profile = await getClientProfile(session.user.id);
  if (!profile) {
    redirect({ href: "/onboarding", locale });
    return null;
  }
  if (!profile.selectedTherapistId) {
    redirect({ href: "/matches", locale });
    return null;
  }

  const therapist = await getBookableTherapist(profile.selectedTherapistId);
  if (!therapist) {
    redirect({ href: "/matches", locale });
    return null;
  }

  // Reschedule mode: only for the client's own upcoming confirmed booking
  // with this therapist; otherwise fall back to a normal booking.
  let rescheduleBookingId: string | undefined;
  if (reschedule) {
    const existing = await getBookingById(reschedule);
    // Past-start guard lives in the reschedule action, which re-validates.
    if (
      existing &&
      existing.clientId === profile.id &&
      existing.therapistId === therapist.id &&
      existing.status === "confirmed"
    ) {
      rescheduleBookingId = existing.id;
    }
  }

  const slots = await getOpenSlots(therapist.id, therapist.timezone);
  const t = await getTranslations("Booking");
  const tLanding = await getTranslations("Landing");

  // Show the price the client will actually pay (sliding scale applied).
  const priceCents = applySlidingScale(therapist.sessionPriceCents, profile.budgetTier);
  const price = new Intl.NumberFormat(locale, {
    style: "currency",
    currency: therapist.currency,
    maximumFractionDigits: priceCents % 100 === 0 ? 0 : 2,
  }).format(priceCents / 100);

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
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

      <section className="mx-auto w-full max-w-3xl flex-1 px-5 py-14 sm:px-8">
        <span className="eyebrow">{t("eyebrow")}</span>
        <h1 className="display mt-3 text-3xl font-semibold sm:text-4xl">
          {t("heading", { name: (locale === "fa" && therapist.nameFa) || therapist.name })}
        </h1>
        <p className="mt-3 max-w-prose text-mist">
          {rescheduleBookingId ? t("rescheduleSubheading") : t("subheading", { price })}
        </p>
        <p className="mt-2 max-w-prose text-sm text-mist">
          {t("cancellationPolicy", { hours: therapist.cancellationWindowHours })}
        </p>
        <div className="mt-10">
          <SlotPicker
            therapistId={therapist.id}
            slotsMs={slots.map((s) => s.getTime())}
            timezone={profile.timezone}
            rescheduleBookingId={rescheduleBookingId}
          />
        </div>
        <CrisisNotice className="mt-10" />
      </section>
    </main>
  );
}
