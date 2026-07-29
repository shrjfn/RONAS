import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { getClientProfile } from "@/features/onboarding/queries";
import { INTRO_SESSION_DURATION_MIN } from "@/features/onboarding/intro";
import {
  getBookableTherapist,
  getOpenSlots,
  hasIntroSessionBooking,
} from "@/features/booking/queries";
import { IntroBooking } from "@/features/booking/components/intro-booking";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";

/**
 * Booking the free 15-minute intro session with the therapist the client
 * chose. Its own route rather than a mode of /book: there is no plan to pick
 * and nothing to charge, so none of the payment flow applies. A client who
 * already has their intro is sent to the ordinary booking page.
 */
export default async function IntroBookingPage() {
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
  // One free intro per client — a second visit is an ordinary booking.
  if (await hasIntroSessionBooking(profile.id)) {
    redirect({ href: "/book", locale });
    return null;
  }

  const therapist = await getBookableTherapist(profile.selectedTherapistId);
  if (!therapist) {
    redirect({ href: "/matches", locale });
    return null;
  }

  const slots = await getOpenSlots(therapist.id, therapist.timezone);
  const t = await getTranslations("Booking");
  const tLanding = await getTranslations("Landing");
  const minutes = new Intl.NumberFormat(locale).format(INTRO_SESSION_DURATION_MIN);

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
        <span className="eyebrow">{t("intro.eyebrow")}</span>
        <h1 className="display mt-3 text-3xl font-semibold sm:text-4xl">
          {t("intro.heading", {
            name: (locale === "fa" && therapist.nameFa) || therapist.name,
            minutes,
          })}
        </h1>
        <p className="mt-3 max-w-prose text-mist">{t("intro.subheading", { minutes })}</p>
        <p className="mt-2 max-w-prose text-sm text-mist">{t("intro.cancelNote")}</p>
        <div className="mt-10">
          <IntroBooking
            therapistId={therapist.id}
            slotsMs={slots.map((s) => s.getTime())}
            timezone={profile.timezone}
          />
        </div>
        <CrisisNotice className="mt-10" />
      </section>
    </main>
  );
}
