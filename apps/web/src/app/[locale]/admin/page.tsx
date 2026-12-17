import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import { getAdminOverview } from "@/features/admin/server";
import {
  AdminPageHeader,
  ArrowLink,
  FigureRow,
  KpiCard,
  Panel,
  StatePanel,
} from "@/features/admin/components/admin-ui";
import { PipelineBar } from "@/features/admin/components/pipeline-bar";
import {
  IconCalendar,
  IconCard,
  IconFlag,
  IconHeartMessage,
  IconPeople,
  IconShield,
  IconUser,
} from "@/components/icons";
import type { IconComponent } from "@/features/admin/nav";

type Severity = "urgent" | "soon" | "routine";

/**
 * The cockpit. It answers two questions in order: what is waiting on a person
 * right now (sorted by how much it matters, safety first), and how the
 * platform is doing. Every figure is a count from `GET /api/v1/admin/overview`;
 * nothing personal or clinical is shown here.
 */
export default async function AdminHomePage() {
  const locale = await getLocale();
  const t = await getTranslations("Admin.overview");
  const data = await getAdminOverview();
  const today = dateFormatter(locale, { dateStyle: "full" }).format(new Date());

  const header = <AdminPageHeader eyebrow={today} title={t("title")} description={t("subtitle")} />;

  if (!data) {
    return (
      <div className="space-y-8">
        {header}
        <StatePanel tone="error" title={t("loadErrorTitle")} body={t("loadErrorBody")}>
          <Link href="/admin" className="btn btn-secondary px-5 py-2 text-sm">
            {t("retry")}
          </Link>
        </StatePanel>
      </div>
    );
  }

  const { accounts, therapists, bookings, care, billing } = data;

  // Everything below is waiting on a person; a card appears only while it is.
  const attention: { key: string; count: number; href: string; icon: IconComponent; severity: Severity }[] = [
    { key: "safety", count: care.openSafety, href: "/admin/safety", icon: IconFlag, severity: "urgent" as const },
    { key: "paymentIssues", count: billing.paymentIssues, href: "/admin/sessions", icon: IconCard, severity: "urgent" as const },
    { key: "inbox", count: care.awaitingReply, href: "/admin/inbox", icon: IconHeartMessage, severity: "soon" as const },
    { key: "vetting", count: therapists.awaiting, href: "/admin/vetting?view=awaiting", icon: IconShield, severity: "soon" as const },
    { key: "transfers", count: billing.awaitingTransfer, href: "/admin/sessions", icon: IconCalendar, severity: "soon" as const },
    { key: "owed", count: billing.payoutsOwed, href: "/admin/settings", icon: IconCard, severity: "routine" as const },
    { key: "payouts", count: therapists.payoutsNotSet, href: "/admin/vetting?view=approved", icon: IconPeople, severity: "routine" as const },
  ].filter((item) => item.count > 0);
  const num = new Intl.NumberFormat(locale);

  const severityStyle: Record<Severity, { pill: string; tile: string }> = {
    urgent: { pill: "pill-danger", tile: "bg-danger-wash text-danger-ink" },
    soon: { pill: "pill-warning", tile: "bg-warning-wash text-warning-ink" },
    routine: { pill: "pill-neutral", tile: "" },
  };

  return (
    <div className="space-y-10">
      {header}

      <section aria-labelledby="attention-heading">
        <div className="flex items-baseline justify-between gap-4">
          <h2 id="attention-heading" className="display text-xl font-semibold text-ink">
            {t("attention.heading")}
          </h2>
          {attention.length > 0 && (
            <p className="text-sm text-mist">{t("attention.count", { count: attention.length })}</p>
          )}
        </div>
        {attention.length === 0 ? (
          <div className="mt-4">
            <StatePanel title={t("attention.clearTitle")} body={t("attention.clearBody")} />
          </div>
        ) : (
          <ul className="mt-4 grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {attention.map((item) => {
              const Icon = item.icon;
              const style = severityStyle[item.severity];
              return (
                <li key={item.key} className="card flex flex-col p-5">
                  <div className="flex items-start justify-between gap-3">
                    <span className={`icon-tile size-10 shrink-0 ${style.tile}`}>
                      <Icon size={20} />
                    </span>
                    <span className={`pill ${style.pill} pill-dot`}>{t(`attention.severity.${item.severity}`)}</span>
                  </div>
                  <p className="display mt-4 text-3xl font-semibold tabular-nums text-ink">{num.format(item.count)}</p>
                  <p className="mt-1 flex-1 text-sm text-mist">{t(`attention.${item.key}`)}</p>
                  <div className="mt-3 border-t border-line pt-1">
                    <ArrowLink href={item.href}>{t(`attention.${item.key}Action`)}</ArrowLink>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </section>

      <section aria-labelledby="pulse-heading">
        <h2 id="pulse-heading" className="display text-xl font-semibold text-ink">
          {t("pulse")}
        </h2>
        <div className="mt-4 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <KpiCard
            label={t("kpi.clients")}
            value={accounts.clients}
            icon={IconUser}
            hint={t("kpi.newThisWeek", { count: num.format(accounts.newLast7Days) })}
            href="/admin/users"
          />
          <KpiCard
            label={t("kpi.therapists")}
            value={therapists.approved}
            icon={IconPeople}
            hint={t("kpi.inReview", { count: num.format(therapists.inReview + therapists.pending) })}
            href="/admin/vetting?view=approved"
          />
          <KpiCard
            label={t("kpi.next7Days")}
            value={bookings.next7Days}
            icon={IconCalendar}
            hint={t("kpi.upcoming", { count: num.format(bookings.upcomingConfirmed) })}
            href="/admin/sessions"
          />
          <KpiCard
            label={t("kpi.awaitingReply")}
            value={care.awaitingReply}
            icon={IconHeartMessage}
            href="/admin/inbox"
            tone="attention"
          />
        </div>
      </section>

      <div className="grid gap-6 lg:grid-cols-2">
        <Panel
          title={t("pipeline.title")}
          footer={<ArrowLink href="/admin/vetting">{t("pipeline.open")}</ArrowLink>}
        >
          <PipelineBar
            emptyLabel={t("pipeline.empty")}
            segments={[
              { key: "pending", label: t("pipeline.pending"), value: therapists.pending, swatch: "bg-line-strong" },
              { key: "inReview", label: t("pipeline.inReview"), value: therapists.inReview, swatch: "bg-brand-tint-deep" },
              { key: "approved", label: t("pipeline.approved"), value: therapists.approved, swatch: "bg-brand" },
              { key: "rejected", label: t("pipeline.rejected"), value: therapists.rejected, swatch: "bg-danger" },
            ]}
          />
        </Panel>

        <Panel title={t("sessions.title")} footer={<ArrowLink href="/admin/sessions">{t("sessions.open")}</ArrowLink>}>
          <dl>
            <FigureRow label={t("sessions.upcoming")} value={bookings.upcomingConfirmed} />
            <FigureRow label={t("sessions.next7Days")} value={bookings.next7Days} />
            <FigureRow label={t("sessions.completed")} value={bookings.completed30Days} />
            <FigureRow label={t("sessions.cancelled")} value={bookings.cancelled30Days} />
          </dl>
        </Panel>

        <Panel
          title={t("care.title")}
          description={t("care.note")}
          footer={<ArrowLink href="/admin/inbox">{t("care.open")}</ArrowLink>}
        >
          <dl>
            <FigureRow label={t("care.threads")} value={care.threads} />
            <FigureRow label={t("care.awaiting")} value={care.awaitingReply} tone="attention" />
            <FigureRow label={t("care.reports")} value={care.openReports} tone="attention" />
            <FigureRow label={t("care.crisis")} value={care.crisisFlagged30d} tone="attention" />
          </dl>
        </Panel>

        <Panel title={t("people.title")} footer={<ArrowLink href="/admin/users">{t("people.open")}</ArrowLink>}>
          <dl>
            <FigureRow label={t("people.clients")} value={accounts.clients} />
            <FigureRow label={t("people.therapists")} value={accounts.therapists} />
            <FigureRow label={t("people.staff")} value={accounts.staff} />
            <FigureRow label={t("people.newWeek")} value={accounts.newLast7Days} />
            <FigureRow label={t("people.newMonth")} value={accounts.newLast30Days} />
          </dl>
        </Panel>

        <Panel
          title={t("billing.title")}
          className="lg:col-span-2"
          footer={
            <div className="flex flex-wrap gap-x-6">
              <ArrowLink href="/admin/settings">{t("billing.open")}</ArrowLink>
              <ArrowLink href="/admin/gift-codes">{t("billing.openGifts")}</ArrowLink>
            </div>
          }
        >
          <div className="grid gap-x-10 sm:grid-cols-2">
            <dl>
              <FigureRow label={t("billing.subscriptions")} value={billing.activeSubscriptions} />
              <FigureRow label={t("billing.gifts")} value={billing.activeGiftCodes} />
              <FigureRow label={t("billing.transfers")} value={billing.awaitingTransfer} />
            </dl>
            <dl className="mt-2.5 border-t border-line pt-2.5 sm:mt-0 sm:border-t-0 sm:pt-0">
              <FigureRow label={t("billing.owed")} value={billing.payoutsOwed} tone="attention" />
              <FigureRow label={t("billing.paymentIssues")} value={billing.paymentIssues} tone="attention" />
            </dl>
          </div>
        </Panel>
      </div>
    </div>
  );
}
