import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { redirect } from "@/i18n/navigation";
import { apiFetch, withQuery } from "@/lib/api";
import { getAccountContext } from "@/lib/session";
import type { ClientBooking, HistoryBooking } from "@/features/booking/types";
import type { ReportRow } from "@/features/support/types";
import { ReportForm } from "@/features/support/components/report-form";
import { ReportList } from "@/features/support/components/report-list";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";

/**
 * Report something to the care team. This is a free-text surface, so the
 * emergency-resources notice stays on the page and the submitted text is
 * crisis-screened server-side.
 */
export default async function ReportsPage() {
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

  const profile = account.profile;
  const [reportsRes, upcomingRes, pastRes] = await Promise.all([
    apiFetch<{ reports: ReportRow[] }>("/api/v1/reports"),
    apiFetch<{ bookings: ClientBooking[] }>(withQuery("/api/v1/bookings", { scope: "upcoming" })),
    apiFetch<{ bookings: HistoryBooking[] }>(withQuery("/api/v1/bookings", { scope: "history" })),
  ]);
  const reports = (reportsRes.ok ? reportsRes.reports : []).map((r) => ({
    ...r,
    createdAt: new Date(r.createdAt),
  }));
  const upcoming = (upcomingRes.ok ? upcomingRes.bookings : []).map((b) => ({
    ...b,
    startsAt: new Date(b.startsAtMs),
  }));
  const past = (pastRes.ok ? pastRes.bookings : []).map((b) => ({
    ...b,
    startsAt: new Date(b.startsAtMs),
  }));

  const t = await getTranslations("Support");
  const fmt = dateFormatter(locale, {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: profile.timezone,
  });

  // A short, unambiguous label per session so the client can point at the one
  // they mean without us showing anything they didn't already know.
  const sessions = [
    ...upcoming.map((b) => ({
      id: b.id,
      startsAt: b.startsAt,
      name: (locale === "fa" && b.counterpartNameFa) || b.counterpartName,
    })),
    ...past.map((b) => ({ id: b.id, startsAt: b.startsAt, name: b.therapistName })),
  ]
    .slice(0, 20)
    .map((b) => ({ id: b.id, label: `${fmt.format(b.startsAt)} — ${b.name}` }));

  return (
    <div className="max-w-3xl space-y-8">
      <header>
        <h1 className="display text-3xl font-bold">{t("heading")}</h1>
        <p className="mt-2 max-w-prose text-sm text-mist">{t("intro")}</p>
      </header>

      <section className="card p-6 sm:p-8">
        <h2 className="display text-xl font-semibold">{t("newReport")}</h2>
        <div className="mt-6">
          <ReportForm sessions={sessions} />
        </div>
      </section>

      <section className="card p-6 sm:p-8">
        <h2 className="display text-xl font-semibold">{t("yourReports")}</h2>
        <div className="mt-5">
          <ReportList reports={reports} locale={locale} timezone={profile.timezone} />
        </div>
      </section>

      <CrisisNotice />
    </div>
  );
}
