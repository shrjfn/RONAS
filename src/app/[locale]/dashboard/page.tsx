import { headers } from "next/headers";
import { getTranslations, getLocale } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect } from "@/i18n/navigation";
import { SignOutButton } from "@/components/sign-out-button";
import { LocaleSwitcher } from "@/components/locale-switcher";

export default async function DashboardPage() {
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });

  if (!session) {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  const t = await getTranslations("Dashboard");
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
        <p className="mt-8 text-mist">{t("comingSoon")}</p>
      </section>
    </main>
  );
}
