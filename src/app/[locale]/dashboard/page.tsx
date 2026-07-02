import { headers } from "next/headers";
import { getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect } from "@/i18n/navigation";
import { getLocale } from "next-intl/server";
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
  const role = session.user.role === "therapist" ? t("roleTherapist") : t("roleClient");

  return (
    <main className="flex min-h-screen flex-col bg-[#faf7f2] text-stone-900">
      <header className="flex items-center justify-between px-6 py-4 sm:px-10">
        <span className="text-lg font-bold tracking-tight">Roshan Mind</span>
        <div className="flex items-center gap-4">
          <LocaleSwitcher />
          <SignOutButton />
        </div>
      </header>

      <section className="mx-auto flex max-w-2xl flex-1 flex-col items-center justify-center px-6 text-center">
        <h1 className="text-3xl font-bold">{t("welcome", { name: session.user.name })}</h1>
        <p className="mt-2 rounded-full bg-emerald-50 px-4 py-1 text-sm text-emerald-900">{role}</p>
        <p className="mt-6 text-stone-600">{t("comingSoon")}</p>
      </section>
    </main>
  );
}
