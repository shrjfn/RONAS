import { getLocale, getTranslations } from "next-intl/server";
import { redirect, Link } from "@/i18n/navigation";
import { getAccountContext } from "@/lib/session";
import { PreferencesForm } from "@/features/account/components/preferences-form";
import { CalendarConnections } from "@/features/calendar-sync/components/calendar-connections";
import { CalendarFeedLink } from "@/features/booking/components/calendar-feed-link";
import { loadCalendarPanel } from "@/features/calendar-sync/server";
import { apiFetch } from "@/lib/api";
import { DataControls } from "@/features/legal/components/data-controls";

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
  const [panel, consents] = await Promise.all([
    loadCalendarPanel(),
    apiFetch<{ consents: { kind: string; granted: boolean }[] }>("/api/v1/me/consents"),
  ]);
  const healthConsent = consents.ok && consents.consents.some((c) => c.kind === "health_data" && c.granted);
  const tData = await getTranslations("Legal.data");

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
        <CalendarFeedLink active={panel.feedActive} origin={panel.origin} />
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

      <section id="your-data" className="card scroll-mt-24 p-6 sm:p-8">
        <h2 className="display text-xl font-semibold">{tData("heading")}</h2>
        <p className="mt-2 max-w-prose text-sm text-mist">
          {tData("intro")}{" "}
          <Link href="/privacy" className="font-semibold text-brand-deep underline underline-offset-4">
            {tData("privacyLink")}
          </Link>
        </p>
        <div className="mt-6">
          <DataControls healthConsent={healthConsent} />
        </div>
      </section>
    </div>
  );
}
