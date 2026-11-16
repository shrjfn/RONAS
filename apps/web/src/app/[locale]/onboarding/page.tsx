import Image from "next/image";
import { getLocale, getTranslations } from "next-intl/server";
import { getAccountContext } from "@/lib/session";
import { redirect } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { RevealSection } from "@/components/motion/reveal-section";
import { ClientIntakeWizard } from "@/features/onboarding/components/client-intake-wizard";
import { needsIntroOffer } from "@/features/onboarding/intro";
import type { PublicPricing } from "@/features/admin/types";

/**
 * The client intake — what every "find your therapist" CTA opens on. Only
 * client accounts can answer it (`saveClientIntake` refuses any other role),
 * so a signed-in therapist is sent back to their own side of the app rather
 * than shown a form they cannot submit. Their practice profile lives at
 * `/onboarding/therapist`.
 */
export default async function OnboardingPage({
  searchParams,
}: Readonly<{ searchParams: Promise<{ edit?: string }> }>) {
  const { edit } = await searchParams;
  const locale = await getLocale();
  // Anonymous visitors answer the intake first; the wizard asks for
  // name/email and creates the account on its final step.
  const account = await getAccountContext();

  if (account?.user.role === "therapist") {
    redirect({ href: "/dashboard", locale });
    return null;
  }
  // Staff never answer an intake — they have no client profile to build.
  if (account?.role === "admin") {
    redirect({ href: "/admin", locale });
    return null;
  }

  // Clients who already completed intake go on to the next step — the free
  // intro offer if they haven't answered it yet, otherwise their matches
  // (unless they explicitly asked to edit their answers).
  if (account && edit !== "1" && account.role === "client") {
    redirect({
      href: needsIntroOffer(account.profile) ? "/onboarding/intro" : "/matches",
      locale,
    });
    return null;
  }

  const [t, pricingRes] = await Promise.all([
    getTranslations("Landing"),
    apiFetch<PublicPricing>("/api/v1/pricing"),
  ]);

  return (
    <>
      {/* Solid variant: this page opens on cream, so white type would vanish */}
      <SiteHeader locale={locale} variant="solid" />

      <main className="bg-canvas pt-20 lg:pt-24">
        <section className="mx-auto w-full max-w-6xl px-5 py-14 sm:px-6 sm:py-20">
          <div className="grid grid-cols-1 gap-12 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)] lg:gap-16">
            {/*
              The rail carries the landing page's closing promise into the
              intake, so the form reads as the next paragraph of the same page
              rather than a separate app. Below `lg` only the heading survives —
              the wizard should be the first thing a phone shows.
            */}
            <RevealSection as="aside" className="lg:sticky lg:top-32 lg:self-start">
              <span className="eyebrow">{t("closing.eyebrow")}</span>
              <h1 className="display section-title mt-3 text-balance">
                {t("closing.headingStart")}{" "}
                <span className="accent">{t("closing.headingAccent")}</span>
              </h1>
              <p className="mt-4 max-w-md leading-relaxed text-mist">{t("closing.lede")}</p>

              <div className="hidden lg:block">
                <div className="relative mt-10 max-w-sm">
                  <div className="relative aspect-[4/3] overflow-hidden rounded-card shadow-xl">
                    <Image
                      src="/feature-lounge.webp"
                      alt={t("stepsImageAlt")}
                      fill
                      sizes="24rem"
                      className="object-cover"
                    />
                    <div
                      aria-hidden
                      className="absolute inset-0 bg-gradient-to-t from-band/25 to-transparent"
                    />
                  </div>
                  <div className="absolute -bottom-5 -end-4 rounded-card border border-line bg-surface px-5 py-4 shadow-xl">
                    <p className="display text-sm">{t("stepsCard.title")}</p>
                  </div>
                </div>
              </div>
            </RevealSection>

            <RevealSection delay={0.12}>
              <div className="card p-6 shadow-xl sm:p-9">
                <ClientIntakeWizard
                  needsAccount={!account}
                  initialPricing={pricingRes.ok ? pricingRes : null}
                />
              </div>
            </RevealSection>
          </div>
        </section>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
