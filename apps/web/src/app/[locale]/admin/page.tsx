import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import { getAdminOverview } from "@/features/admin/server";
import {
  AdminPageHeader,
  ArrowLink,
  FigureRow,
  KpiCard,
  ModuleCard,
  StatePanel,
} from "@/features/admin/components/admin-ui";
import { PipelineBar } from "@/features/admin/components/pipeline-bar";

/**
 * The cockpit. It answers two questions in order: what is waiting on a person
 * right now, and how is the platform doing. Every figure is a count from
 * `GET /api/v1/admin/overview`; nothing personal or clinical is shown here.
 */
export default async function AdminHomePage() {
  const locale = await getLocale();
  const t = await getTranslations("Admin.overview");
  const data = await getAdminOverview();
  const today = dateFormatter(locale, { dateStyle: "full" }).format(new Date());

  const header = <AdminPageHeader eyebrow={t("eyebrow")} title={t("title")} description={today} />;

  if (!data) {
    return (
      <div className="space-y-8">
        {header}
        <StatePanel tone="error" title={t("loadErrorTitle")} body={t("loadErrorBody")}>
          <Link href="/admin" className="btn btn-outline px-5 py-2 text-sm">
            {t("retry")}
          </Link>
        </StatePanel>
      </div>
    );
  }

  const { accounts, therapists, bookings, care, billing } = data;

  // Everything below is waiting on a person; a row appears only while it is.
  const attention = [
    { key: "safety", count: care.openSafety, href: "/admin/safety" },
    { key: "vetting", count: therapists.awaiting, href: "/admin/vetting?view=awaiting" },
    { key: "inbox", count: care.awaitingReply, href: "/admin/inbox" },
    { key: "payouts", count: therapists.payoutsNotSet, href: "/admin/vetting?view=approved" },
    { key: "owed", count: billing.payoutsOwed, href: "/admin/settings" },
    { key: "paymentIssues", count: billing.paymentIssues, href: "/admin/sessions" },
    { key: "transfers", count: billing.awaitingTransfer, href: "/admin/sessions" },
  ].filter((item) => item.count > 0);
  const num = new Intl.NumberFormat(locale);

  return (
    <div className="space-y-8">
      {header}

      <section aria-labelledby="attention-heading">
        <h2 id="attention-heading" className="eyebrow">
          {t("attention.heading")}
        </h2>
        {attention.length === 0 ? (
          <div className="mt-3">
            <StatePanel title={t("attention.clearTitle")} body={t("attention.clearBody")} />
          </div>
        ) : (
          <ul className="card mt-3 divide-y divide-line">
            {attention.map((item) => (
              <li
                key={item.key}
                className="flex flex-wrap items-center justify-between gap-3 px-5 py-4 sm:px-6"
              >
                <div className="flex min-w-0 items-center gap-4">
                  <span className="display min-w-8 text-2xl font-semibold tabular-nums text-warning-ink">
                    {num.format(item.count)}
                  </span>
                  <span className="text-sm font-medium">{t(`attention.${item.key}`)}</span>
                </div>
                <ArrowLink href={item.href}>{t(`attention.${item.key}Action`)}</ArrowLink>
              </li>
            ))}
          </ul>
        )}
      </section>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <KpiCard label={t("kpi.clients")} value={accounts.clients} />
        <KpiCard label={t("kpi.therapists")} value={therapists.approved} href="/admin/vetting?view=approved" />
        <KpiCard label={t("kpi.next7Days")} value={bookings.next7Days} />
        <KpiCard
          label={t("kpi.awaitingReply")}
          value={care.awaitingReply}
          href="/admin/inbox"
          tone="attention"
        />
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <ModuleCard title={t("pipeline.title")} href="/admin/vetting" linkLabel={t("pipeline.open")}>
          <PipelineBar
            emptyLabel={t("pipeline.empty")}
            segments={[
              { key: "pending", label: t("pipeline.pending"), value: therapists.pending, swatch: "bg-line-strong" },
              { key: "inReview", label: t("pipeline.inReview"), value: therapists.inReview, swatch: "bg-brand-tint-deep" },
              { key: "approved", label: t("pipeline.approved"), value: therapists.approved, swatch: "bg-brand" },
              { key: "rejected", label: t("pipeline.rejected"), value: therapists.rejected, swatch: "bg-danger" },
            ]}
          />
        </ModuleCard>

        <ModuleCard title={t("sessions.title")}>
          <dl>
            <FigureRow label={t("sessions.upcoming")} value={bookings.upcomingConfirmed} />
            <FigureRow label={t("sessions.next7Days")} value={bookings.next7Days} />
            <FigureRow label={t("sessions.completed")} value={bookings.completed30Days} />
            <FigureRow label={t("sessions.cancelled")} value={bookings.cancelled30Days} />
          </dl>
        </ModuleCard>

        <ModuleCard title={t("care.title")} href="/admin/inbox" linkLabel={t("care.open")}>
          <dl>
            <FigureRow label={t("care.threads")} value={care.threads} />
            <FigureRow label={t("care.awaiting")} value={care.awaitingReply} tone="attention" />
            <FigureRow label={t("care.reports")} value={care.openReports} tone="attention" />
            <FigureRow label={t("care.crisis")} value={care.crisisFlagged30d} tone="attention" />
          </dl>
          <p className="mt-4 text-sm text-mist">{t("care.note")}</p>
        </ModuleCard>

        <ModuleCard title={t("people.title")}>
          <dl>
            <FigureRow label={t("people.clients")} value={accounts.clients} />
            <FigureRow label={t("people.therapists")} value={accounts.therapists} />
            <FigureRow label={t("people.staff")} value={accounts.staff} />
            <FigureRow label={t("people.newWeek")} value={accounts.newLast7Days} />
            <FigureRow label={t("people.newMonth")} value={accounts.newLast30Days} />
          </dl>
        </ModuleCard>

        <ModuleCard title={t("billing.title")} href="/admin/settings" linkLabel={t("billing.open")}>
          <dl>
            <FigureRow label={t("billing.subscriptions")} value={billing.activeSubscriptions} />
            <FigureRow label={t("billing.gifts")} value={billing.activeGiftCodes} />
            <FigureRow label={t("billing.owed")} value={billing.payoutsOwed} tone="attention" />
            <FigureRow label={t("billing.paymentIssues")} value={billing.paymentIssues} tone="attention" />
            <FigureRow label={t("billing.transfers")} value={billing.awaitingTransfer} />
          </dl>
          <div className="mt-4">
            <ArrowLink href="/admin/gift-codes">{t("billing.openGifts")}</ArrowLink>
          </div>
        </ModuleCard>
      </div>
    </div>
  );
}
