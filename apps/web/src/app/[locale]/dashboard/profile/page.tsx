import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { redirect, Link } from "@/i18n/navigation";
import { getAccountContext } from "@/lib/session";
import { apiFetch } from "@/lib/api";
import { ProfileForm } from "@/features/account/components/profile-form";
import type { PublicPricing } from "@/features/admin/types";

/** The client's own record: identity, contact, and the intake answers. */
export default async function ProfilePage() {
  const locale = await getLocale();
  const account = await getAccountContext();
  if (!account) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  // Therapists edit their practice profile through the vetted onboarding form.
  if (account.role !== "client") {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  const details = account.account;
  const t = await getTranslations("Account");
  const tSecurity = await getTranslations("Security");

  const memberSince = dateFormatter(locale, {
    dateStyle: "long",
    timeZone: account.profile.timezone,
  }).format(details?.createdAt ? new Date(details.createdAt) : new Date());

  const pricingRes = await apiFetch<PublicPricing>("/api/v1/pricing");

  return (
    <div className="max-w-3xl space-y-8">
      <header>
        <h1 className="display text-3xl font-bold">{t("profileHeading")}</h1>
        <p className="mt-2 max-w-prose text-sm text-mist">{t("profileIntro")}</p>
      </header>

      <section className="card p-6 sm:p-8">
        <ProfileForm
          initial={{
            name: details?.name ?? account.user.name,
            phone: details?.phone ?? "",
            concerns: account.profile.concerns,
            preferredDialect: account.profile.preferredDialect,
            budgetTier: account.profile.budgetTier,
          }}
          initialPricing={pricingRes.ok ? pricingRes : null}
        />
      </section>

      <section className="card p-6 sm:p-8">
        <h2 className="display text-xl font-semibold">{t("accountHeading")}</h2>
        <dl className="mt-5 grid gap-4 sm:grid-cols-2">
          <div>
            <dt className="text-xs font-medium uppercase tracking-[0.14em] text-mist">
              {t("emailLabel")}
            </dt>
            <dd className="mt-1 text-sm break-all" dir="ltr">
              {details?.email}
            </dd>
            <p className="mt-1 text-xs text-mist">{t("emailHint")}</p>
          </div>
          <div>
            <dt className="text-xs font-medium uppercase tracking-[0.14em] text-mist">
              {t("memberSince")}
            </dt>
            <dd className="mt-1 text-sm">{memberSince}</dd>
          </div>
        </dl>
        <Link
          href="/security"
          className="mt-6 inline-block text-sm font-medium text-brand-deep hover:underline"
        >
          {tSecurity("heading")}
        </Link>
      </section>
    </div>
  );
}
