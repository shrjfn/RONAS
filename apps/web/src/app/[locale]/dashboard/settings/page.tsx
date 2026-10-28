import { getLocale, getTranslations } from "next-intl/server";
import { redirect, Link } from "@/i18n/navigation";
import { getAccountContext } from "@/lib/session";
import { PreferencesForm } from "@/features/account/components/preferences-form";
import { CalendarConnections } from "@/features/calendar-sync/components/calendar-connections";
import { CalendarFeedLink } from "@/features/booking/components/calendar-feed-link";
import { loadCalendarPanel } from "@/features/calendar-sync/server";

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

  const details = account.account;
  const panel = await loadCalendarPanel();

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
        {panel.feedUrl && <CalendarFeedLink url={panel.feedUrl} />}
        <CalendarConnections available={panel.available} connected={panel.connected} />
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
