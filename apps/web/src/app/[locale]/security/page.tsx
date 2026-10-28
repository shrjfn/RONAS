import { getLocale, getTranslations } from "next-intl/server";
import { getSessionUser } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import { isProtected } from "@/features/account/roles";
import { TwoFactorSetup } from "@/features/security/components/two-factor-setup";

/** Account security: TOTP 2FA setup. Mandatory for therapists. */
export default async function SecurityPage() {
  const locale = await getLocale();
  const user = await getSessionUser();
  if (!user) {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  const t = await getTranslations("Security");
  const isTherapist = user.role === "therapist";
  const enabled = Boolean(user.twoFactorEnabled);

  return (
    <main className="min-h-dvh bg-canvas text-ink">
      <section className="mx-auto w-full max-w-xl px-5 py-10 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-2xl font-semibold">{t("heading")}</h1>
          {(!isTherapist || enabled) && (
            <Link href="/dashboard" className="text-sm font-medium text-brand hover:underline">
              {t("backToDashboard")}
            </Link>
          )}
        </div>
        {isTherapist && !enabled && (
          <p role="alert" className="mt-4 rounded-xl border border-line bg-brand-soft p-4 text-sm">
            {t("therapistRequired")}
          </p>
        )}
        <div className="mt-8">
          {isProtected(user.role) ? (
            <p role="status" className="rounded-xl border border-line bg-brand-soft p-4 text-sm">
              {t("managedByEnvironment")}
            </p>
          ) : (
            <TwoFactorSetup enabled={enabled} />
          )}
        </div>
      </section>
    </main>
  );
}
