import { ScopedMessages } from "@/i18n/scoped-messages";
import { PRIVATE_METADATA } from "@/lib/metadata";
import { getLocale, getTranslations } from "next-intl/server";
import { redirect, Link } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { SignOutButton } from "@/components/sign-out-button";
import { DashboardNav } from "@/features/account/components/dashboard-nav";
import { getAccountContext } from "@/lib/session";

export const metadata = PRIVATE_METADATA;

/**
 * The panel shell: masthead, section bar, and the ground every dashboard route
 * sits on. Access is decided once here — the pages below assume a signed-in
 * account with a finished profile and only re-derive their own narrowing.
 */
export default async function DashboardLayout({ children }: { children: React.ReactNode }) {
  const locale = await getLocale();
  const account = await getAccountContext();

  if (!account) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  // Staff have no client or therapist panel and nothing to onboard: their
  // home is the admin cockpit.
  if (account.role === "admin") {
    redirect({ href: "/admin", locale });
    return null;
  }
  // 2FA is mandatory for therapist accounts (CLAUDE.md).
  if (account.user.role === "therapist" && !account.user.twoFactorEnabled) {
    redirect({ href: "/security", locale });
    return null;
  }
  if (account.role === "onboarding") {
    // Therapists finish their practice profile; everyone else answers intake.
    const href = account.user.role === "therapist" ? "/onboarding/therapist" : "/onboarding";
    redirect({ href, locale });
    return null;
  }

  const t = await getTranslations("Landing");

  return (
    <ScopedMessages route="dashboard">
      <div className="flex min-h-dvh flex-col bg-canvas text-ink">
        <div className="sticky top-0 z-30 bg-canvas/95 backdrop-blur-md">
          <header className="border-b border-line">
            <div className="mx-auto flex h-16 w-full max-w-6xl items-center justify-between gap-4 px-5 sm:px-8">
              <Link href="/dashboard" className="shrink-0">
                <BrandLogo locale={locale} alt={t("brand")} className="h-11 w-auto" />
              </Link>
              <div className="flex items-center gap-3">
                <LocaleSwitcher />
                <SignOutButton />
              </div>
            </div>
          </header>

          <DashboardNav role={account.role} />
        </div>

        <main className="mx-auto w-full max-w-6xl flex-1 px-5 py-10 sm:px-8 sm:py-12">{children}</main>
      </div>
    </ScopedMessages>
  );
}
