import Image from "next/image";
import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect } from "@/i18n/navigation";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { RevealSection } from "@/components/motion/reveal-section";
import { IntroSessionOffer } from "@/features/onboarding/components/intro-session-offer";
import { getClientProfile } from "@/features/onboarding/queries";
import { needsIntroOffer } from "@/features/onboarding/intro";

/**
 * The step between intake and matching (PRD onboarding funnel): the free
 * 15-minute intro session, which the client either claims or skips. It is
 * asked once — an answered offer sends the client straight on to their
 * matches, so a back button can't strand them here.
 */
export default async function IntroOfferPage() {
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
  if (!needsIntroOffer(profile)) {
    redirect({ href: "/matches", locale });
    return null;
  }

  const t = await getTranslations("Onboarding.intro");
  const tLanding = await getTranslations("Landing");

  return (
    <>
      {/* Solid variant: cream page, so the transparent header's white type
          would vanish — same reasoning as the intake step before it. */}
      <SiteHeader locale={locale} variant="solid" />

      <main className="bg-canvas pt-20 lg:pt-24">
        <section className="mx-auto w-full max-w-6xl px-5 py-14 sm:px-6 sm:py-20">
          <div className="grid grid-cols-1 gap-12 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)] lg:gap-16">
            <RevealSection as="aside" className="lg:sticky lg:top-32 lg:self-start">
              <span className="eyebrow">{t("railEyebrow")}</span>
              <h1 className="display section-title mt-3 text-balance">
                {t("railHeadingStart")} <span className="accent">{t("railHeadingAccent")}</span>
              </h1>
              <p className="mt-4 max-w-md leading-relaxed text-mist">{t("railLede")}</p>

              <div className="relative mt-10 hidden max-w-sm lg:block">
                <div className="relative aspect-[4/3] overflow-hidden rounded-card shadow-xl">
                  <Image
                    src="/feature-lounge.webp"
                    alt={tLanding("stepsImageAlt")}
                    fill
                    sizes="24rem"
                    className="object-cover"
                  />
                  <div
                    aria-hidden
                    className="absolute inset-0 bg-gradient-to-t from-band/25 to-transparent"
                  />
                </div>
              </div>
            </RevealSection>

            <RevealSection delay={0.12}>
              <div className="card p-6 shadow-xl sm:p-9">
                <IntroSessionOffer />
              </div>
            </RevealSection>
          </div>
        </section>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
