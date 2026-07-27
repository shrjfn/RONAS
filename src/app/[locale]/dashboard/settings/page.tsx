import { getLocale, getTranslations } from "next-intl/server";
import { eq } from "drizzle-orm";
import { redirect, Link } from "@/i18n/navigation";
import { db } from "@/db";
import { calendarConnections } from "@/db/schema";
import { getAccountContext, getAccountDetails } from "@/features/account/queries";
import { PreferencesForm } from "@/features/account/components/preferences-form";
import { CalendarConnections } from "@/features/calendar-sync/components/calendar-connections";
import { CalendarFeedLink } from "@/features/booking/components/calendar-feed-link";
import { ensureCalendarToken } from "@/features/booking/calendar";
import { isProviderConfigured } from "@/lib/calendar-sync";

/** Display, privacy, calendar and security preferences for the client panel. */
export default async function SettingsPage() {
  const locale = await getLocale();
  const account = await getAccountContext();
  if (!account) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  if (account.role !== "client") {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  const [details, connected, calendarToken] = await Promise.all([
    getAccountDetails(account.user.id),
    db.query.calendarConnections
      .findMany({ where: eq(calendarConnections.userId, account.user.id) })
      .then((rows) => rows.map((c) => c.provider)),
    ensureCalendarToken(account.user.id),
  ]);

  const t = await getTranslations("Account");
  const tSecurity = await getTranslations("Security");

  return (
    <div className="max-w-3xl space-y-8">
      <header>
        <h1 className="display text-3xl font-bold">{t("settingsHeading")}</h1>
        <p className="mt-2 max-w-prose text-sm text-mist">{t("settingsIntro")}</p>
      </header>

      <section className="card p-6 sm:p-8">
        <PreferencesForm
          initial={{
            timezone: account.profile.timezone,
            preferredLocale: account.profile.preferredLocale,
            shareProgressWithTherapist: account.profile.shareProgressWithTherapist,
          }}
        />
      </section>

      <section className="card p-6 sm:p-8">
        <h2 className="display text-xl font-semibold">{t("calendarHeading")}</h2>
        <CalendarFeedLink
          url={`${process.env.BETTER_AUTH_URL ?? "http://localhost:3000"}/api/calendar/${calendarToken}`}
        />
        <CalendarConnections
          available={(["google", "outlook"] as const).filter(isProviderConfigured)}
          connected={connected}
        />
      </section>

      <section className="card p-6 sm:p-8">
        <h2 className="display text-xl font-semibold">{tSecurity("heading")}</h2>
        <p className="mt-2 max-w-prose text-sm text-mist">
          {details?.twoFactorEnabled ? tSecurity("enabledNotice") : tSecurity("setupIntro")}
        </p>
        <Link href="/security" className="btn btn-outline mt-5 inline-block px-6 py-2.5 text-sm">
          {details?.twoFactorEnabled ? t("manageSecurity") : tSecurity("startSetup")}
        </Link>
      </section>
    </div>
  );
}
