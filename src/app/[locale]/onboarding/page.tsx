import Image from "next/image";
import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect } from "@/i18n/navigation";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { RevealSection } from "@/components/motion/reveal-section";
import { ClientIntakeWizard } from "@/features/onboarding/components/client-intake-wizard";
import { TherapistProfileForm } from "@/features/onboarding/components/therapist-profile-form";
import { getClientProfile } from "@/features/onboarding/queries";
import { needsIntroOffer } from "@/features/onboarding/intro";
import { IconCheck } from "@/components/icons";

const CREDENTIALS = ["one", "two", "three", "four", "five", "six"] as const;

export default async function OnboardingPage({
  searchParams,
}: Readonly<{ searchParams: Promise<{ edit?: string }> }>) {
  const { edit } = await searchParams;
  const locale = await getLocale();
  // Anonymous visitors answer the intake first; the wizard asks for
  // name/email and creates the account on its final step.
  const session = await auth.api.getSession({ headers: await headers() });

  const isTherapist = session?.user.role === "therapist";

  // Clients who already completed intake go on to the next step — the free
  // intro offer if they haven't answered it yet, otherwise their matches
  // (unless they explicitly asked to edit their answers).
  if (session && !isTherapist && edit !== "1") {
    const profile = await getClientProfile(session.user.id);
    if (profile) {
      redirect({ href: needsIntroOffer(profile) ? "/onboarding/intro" : "/matches", locale });
      return null;
    }
  }

  const t = await getTranslations("Landing");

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
              <span className="eyebrow">
                {isTherapist ? t("footer.joinNetwork") : t("closing.eyebrow")}
              </span>
              <h1 className="display section-title mt-3 text-balance">
                {isTherapist ? (
                  <>
                    {t("stepsHeadingStart")}{" "}
                    <span className="accent">{t("stepsHeadingAccent")}</span>
                  </>
                ) : (
                  <>
                    {t("closing.headingStart")}{" "}
                    <span className="accent">{t("closing.headingAccent")}</span>
                  </>
                )}
              </h1>
              <p className="mt-4 max-w-md leading-relaxed text-mist">
                {isTherapist ? t("stepsLede") : t("closing.lede")}
              </p>

              {/* The client path and its reassurances are client-facing copy —
                  a therapist filling in their profile gets the roster's
                  credential promise instead. */}
              <div className={isTherapist ? "hidden" : "hidden lg:block"}>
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

              {isTherapist ? (
                <div className="mt-10 hidden border-t border-line pt-8 lg:block">
                  <h2 className="text-sm font-semibold text-ink">{t("credentialsHeading")}</h2>
                  <ul className="mt-4 space-y-2.5">
                    {CREDENTIALS.map((key) => (
                      <li key={key} className="flex items-center gap-2.5">
                        <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-brand-tint text-brand-deep">
                          <IconCheck />
                        </span>
                        <span className="text-sm text-mist">{t(`credentials.${key}`)}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}
            </RevealSection>

            <RevealSection delay={0.12}>
              <div className="card p-6 shadow-xl sm:p-9">
                {isTherapist ? <TherapistProfileForm /> : <ClientIntakeWizard needsAccount={!session} />}
              </div>
            </RevealSection>
          </div>
        </section>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
