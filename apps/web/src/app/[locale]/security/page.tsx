import { getLocale, getTranslations } from "next-intl/server";
import { getSessionUser } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import { isProtected, isStaff, landingFor } from "@/features/account/roles";
import { TwoFactorSetup } from "@/features/security/components/two-factor-setup";

/** Account security: TOTP 2FA setup. Mandatory for therapists and staff. */
export default async function SecurityPage() {
  const locale = await getLocale();
  const user = await getSessionUser();
  if (!user) {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  const t = await getTranslations("Security");
  const isTherapist = user.role === "therapist";
  const staff = isStaff(user.role);
  const enabled = Boolean(user.twoFactorEnabled);
  const required = (isTherapist || staff) && !enabled;

  return (
    <main className="min-h-dvh bg-canvas text-ink">
      <section className="mx-auto w-full max-w-xl px-5 py-10 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-2xl font-semibold">{t("heading")}</h1>
          {!required && (
            <Link href={landingFor(user.role)} className="text-sm font-medium text-brand hover:underline">
              {t("backToDashboard")}
            </Link>
          )}
        </div>
        {required && (
          <p role="alert" className="mt-4 rounded-xl border border-line bg-brand-soft p-4 text-sm">
            {t(staff ? "staffRequired" : "therapistRequired")}
          </p>
        )}
        {isProtected(user.role) && (
          <p role="status" className="mt-4 rounded-xl border border-line bg-surface p-4 text-sm text-mist">
            {t("managedByEnvironment")}
          </p>
        )}
        <div className="mt-8">
          <TwoFactorSetup enabled={enabled} />
        </div>
      </section>
    </main>
  );
}
