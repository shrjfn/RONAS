import { getLocale, getTranslations } from "next-intl/server";
import { getSessionUser } from "@/lib/session";
import { redirect } from "@/i18n/navigation";
import { isStaff } from "@/features/account/roles";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { RevealSection } from "@/components/motion/reveal-section";
import { TherapistProfileForm } from "@/features/onboarding/components/therapist-profile-form";
import { IconCheck } from "@/components/icons";
import { apiFetch } from "@/lib/api";
import type { PublicPricing } from "@/features/admin/types";

const PROMISES = ["one", "two", "three", "four", "five", "six"] as const;

/**
 * The practice profile a therapist builds before their roster entry goes live,
 * and the door the "apply as a therapist" links open. It lives on its own route
 * so the public "find your therapist" CTA — which points at `/onboarding` —
 * can never land anyone in the therapist form.
 */
export default async function TherapistOnboardingPage() {
  const locale = await getLocale();
  const session = await getSessionUser();

  // Applicants arrive without an account: they fill in the profile first and
  // the form creates the therapist account on submit, mirroring how clients
  // answer the intake before signing up. A signed-in client, though, belongs
  // in the intake — only therapist accounts build a practice profile.
  if (session && isStaff(session.role)) {
    redirect({ href: "/admin", locale });
    return null;
  }
  if (session && session.role !== "therapist") {
    redirect({ href: "/onboarding", locale });
    return null;
  }

  const t = await getTranslations("Landing");
  const tOnboarding = await getTranslations("Onboarding");
  const pricing = await apiFetch<PublicPricing>("/api/v1/pricing");
  const sessionPrice =
    pricing.ok && pricing.sessionPriceCents > 0
      ? { cents: pricing.sessionPriceCents, currency: pricing.currency || "USD" }
      : null;

  return (
    <>
      {/* Solid variant: this page opens on cream, so white type would vanish */}
      <SiteHeader locale={locale} variant="solid" />

      <main className="bg-canvas pt-20 lg:pt-24">
        <section className="mx-auto w-full max-w-6xl px-5 py-14 sm:px-6 sm:py-20">
          <div className="grid grid-cols-1 gap-12 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)] lg:gap-16">
            {/*
              A therapist is joining rather than looking for help, so the rail
              is addressed to them — it lists what the platform carries on their
              behalf. Below `lg` only the heading survives; the form should be
              the first thing a phone shows.
            */}
            <RevealSection as="aside" className="lg:sticky lg:top-32 lg:self-start">
              <span className="eyebrow">{t("footer.joinNetwork")}</span>
              <h1 className="display section-title mt-3 text-balance">
                {tOnboarding("therapistRail.headingStart")}{" "}
                <span className="accent">{tOnboarding("therapistRail.headingAccent")}</span>
              </h1>
              <p className="mt-4 max-w-md leading-relaxed text-mist">
                {tOnboarding("therapistRail.lede")}
              </p>

              <div className="mt-10 hidden border-t border-line pt-8 lg:block">
                <h2 className="text-sm font-semibold text-ink">
                  {tOnboarding("therapistRail.promisesHeading")}
                </h2>
                <ul className="mt-4 space-y-2.5">
                  {PROMISES.map((key) => (
                    <li key={key} className="flex items-start gap-2.5">
                      <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-brand-tint text-brand-deep">
                        <IconCheck />
                      </span>
                      <span className="text-sm text-mist">
                        {tOnboarding(`therapistRail.promises.${key}`)}
                      </span>
                    </li>
                  ))}
                </ul>
              </div>
            </RevealSection>

            <RevealSection delay={0.12}>
              <div className="card p-6 shadow-xl sm:p-9">
                <TherapistProfileForm needsAccount={!session} sessionPrice={sessionPrice} />
              </div>
            </RevealSection>
          </div>
        </section>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
