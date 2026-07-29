import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { getClientProfile } from "@/features/onboarding/queries";
import {
  INTRO_SESSION_DURATION_MIN,
  introBookingMode,
  needsIntroOffer,
} from "@/features/onboarding/intro";
import { hasIntroSessionBooking } from "@/features/booking/queries";
import { findMatches } from "@/features/matching/engine";
import { MatchList } from "@/features/matching/components/match-list";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";
import type { BudgetTier } from "@/features/onboarding/constants";

export default async function MatchesPage() {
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
  // The free intro offer sits between intake and matching — an unanswered
  // one is asked before the matches, never after.
  if (needsIntroOffer(profile)) {
    redirect({ href: "/onboarding/intro", locale });
    return null;
  }

  // What the "book" action on a card should do: start the free intro, or go
  // to the ordinary booking flow.
  const introMode = introBookingMode({
    ...profile,
    used: await hasIntroSessionBooking(profile.id),
  });

  const matches = await findMatches({
    concerns: profile.concerns,
    preferredDialect: profile.preferredDialect,
    budgetTier: profile.budgetTier as BudgetTier,
    timezone: profile.timezone,
  });

  const t = await getTranslations("Matching");
  const tLanding = await getTranslations("Landing");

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
        <h1 className="display mt-3 text-3xl font-semibold sm:text-4xl">{t("heading")}</h1>
        <p className="mt-3 max-w-prose text-mist">{t("subheading")}</p>
        {introMode === "intro" && (
          <p className="mt-4 max-w-prose rounded-card border border-line bg-brand-soft p-4 text-sm">
            {t("introNote", {
              minutes: new Intl.NumberFormat(locale).format(INTRO_SESSION_DURATION_MIN),
            })}
          </p>
        )}
        <div className="mt-10">
          <MatchList
            matches={matches}
            selectedTherapistId={profile.selectedTherapistId}
            intro={introMode === "intro"}
          />
        </div>
        <div className="mt-8">
          <Link
            href="/onboarding?edit=1"
            className="text-sm font-medium text-brand hover:underline"
          >
            {t("editIntake")}
          </Link>
        </div>
        <CrisisNotice className="mt-10" />
      </section>
    </main>
  );
}
