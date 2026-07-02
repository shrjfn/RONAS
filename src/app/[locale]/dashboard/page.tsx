import { headers } from "next/headers";
import { getTranslations, getLocale } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { SignOutButton } from "@/components/sign-out-button";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { getClientProfile, getTherapistProfile } from "@/features/onboarding/queries";
import {
  getUpcomingClientBookings,
  getUpcomingTherapistBookings,
} from "@/features/booking/queries";
import { BookingList } from "@/features/booking/components/booking-list";

export default async function DashboardPage() {
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });

  if (!session) {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  // Route users without a profile into onboarding first.
  const isTherapist = session.user.role === "therapist";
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

  const t = await getTranslations("Dashboard");
  const tSessions = await getTranslations("Sessions");
  const tLanding = await getTranslations("Landing");
  const role = session.user.role === "therapist" ? t("roleTherapist") : t("roleClient");

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      <header className="border-b border-line">
        <div className="mx-auto flex h-16 w-full max-w-6xl items-center justify-between px-5 sm:px-8">
          <span className="text-lg font-bold">{tLanding("brand")}</span>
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

        <div className="mt-12 w-full text-start">
          <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
            {tSessions("upcoming")}
          </h2>
          <div className="mt-4">
            <BookingList bookings={upcoming} timezone={profile.timezone} />
          </div>
        </div>
      </section>
    </main>
  );
}
