import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { ClientIntakeWizard } from "@/features/onboarding/components/client-intake-wizard";
import { TherapistProfileForm } from "@/features/onboarding/components/therapist-profile-form";
import { getClientProfile } from "@/features/onboarding/queries";

export default async function OnboardingPage({
  searchParams,
}: Readonly<{ searchParams: Promise<{ edit?: string }> }>) {
  const { edit } = await searchParams;
  const locale = await getLocale();
  // Anonymous visitors answer the intake first; the wizard asks for
  // name/email and creates the account on its final step.
  const session = await auth.api.getSession({ headers: await headers() });

  const isTherapist = session?.user.role === "therapist";

  // Clients who already completed intake go straight to their matches
  // (unless they explicitly asked to edit their answers).
  if (session && !isTherapist && edit !== "1") {
    const profile = await getClientProfile(session.user.id);
    if (profile) {
      redirect({ href: "/matches", locale });
      return null;
    }
  }

  const tLanding = await getTranslations("Landing");

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      <header className="border-b border-line">
        <div className="mx-auto flex h-16 w-full max-w-6xl items-center justify-between px-5 sm:px-8">
          <BrandLogo locale={locale} alt={tLanding("brand")} className="h-12 w-auto shrink-0" />
          <LocaleSwitcher />
        </div>
      </header>
      <section className="mx-auto flex w-full max-w-6xl flex-1 justify-center px-5 py-14 sm:px-8">
        {isTherapist ? (
          <TherapistProfileForm />
        ) : (
          <ClientIntakeWizard needsAccount={!session} />
        )}
      </section>
    </main>
  );
}
