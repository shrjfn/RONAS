import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { Link } from "@/i18n/navigation";
import { AdminPageHeader, StatePanel, StatusPill } from "@/features/admin/components/admin-ui";
import { FollowUpActions } from "@/features/safety/components/follow-up-actions";
import type { SafetyFollowUp, SafetyOutcome } from "@/features/safety/types";

type ListBody = { followUps: SafetyFollowUp[]; outcomes: SafetyOutcome[] };

const VIEWS = [
  { key: "open", href: "/admin/safety", label: "viewOpen" },
  { key: "closed", href: "/admin/safety?view=closed", label: "viewClosed" },
] as const;

/**
 * The safety queue (audit J-04). Every crisis flag on an intake note, a care-team
 * message, or a report opens one follow-up here and alerts staff. The list names
 * the client so someone can reach them; the flagged words stay in the record
 * they came from.
 */
export default async function AdminSafetyPage({
  searchParams,
}: Readonly<{ searchParams: Promise<{ view?: string }> }>) {
  const { view } = await searchParams;
  const status = view === "closed" ? "closed" : "open";
  const locale = await getLocale();
  const t = await getTranslations("Admin.safety");
  const res = await apiFetch<ListBody>(`/api/v1/admin/safety?status=${status}`);
  // Rendered on the server, so the zone is named next to every time (RULES R6.4).
  const fmt = dateFormatter(locale, {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    timeZoneName: "short",
  });

  return (
    <div className="max-w-4xl space-y-8">
      <AdminPageHeader eyebrow={t("eyebrow")} title={t("title")} description={t("description")} />

      <nav aria-label={t("viewsLabel")} className="flex flex-wrap gap-2">
        {VIEWS.map((v) => {
          const active = v.key === status;
          return (
            <Link
              key={v.key}
              href={v.href}
              aria-current={active ? "page" : undefined}
              className={`inline-flex min-h-11 items-center rounded-full border px-4 text-sm font-semibold transition-colors ${
                active ? "border-brand bg-brand-tint text-ink" : "border-line bg-surface text-mist hover:text-ink"
              }`}
            >
              {t(v.label)}
            </Link>
          );
        })}
      </nav>

      {!res.ok ? (
        <StatePanel
          tone="error"
          title={t(res.error === "forbidden" ? "forbiddenTitle" : "errorTitle")}
          body={t(res.error === "forbidden" ? "forbiddenBody" : "errorBody")}
        />
      ) : res.followUps.length === 0 ? (
        <StatePanel title={t(status === "open" ? "emptyOpenTitle" : "emptyClosedTitle")} body={t("emptyBody")} />
      ) : (
        <ul className="space-y-3" aria-label={t(status === "open" ? "viewOpen" : "viewClosed")}>
          {res.followUps.map((f) => (
            <li key={f.id} className="card p-5 sm:p-6">
              <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
                <div className="min-w-0">
                  <p className="font-semibold text-ink">{f.clientName}</p>
                  <p className="text-sm text-mist" dir="ltr">
                    {f.clientEmail}
                  </p>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {f.status === "open" ? (
                    <StatusPill tone={f.overdue ? "danger" : "warning"}>
                      {t(f.overdue ? "overdueSince" : "dueBy", { when: fmt.format(new Date(f.dueAt)) })}
                    </StatusPill>
                  ) : (
                    f.outcome && <StatusPill tone="neutral">{t(`outcome.${f.outcome}`)}</StatusPill>
                  )}
                </div>
              </div>

              <dl className="mt-4 grid gap-x-6 gap-y-3 text-sm sm:grid-cols-3">
                <div>
                  <dt className="text-xs text-mist">{t("sourceLabel")}</dt>
                  <dd className="mt-0.5 font-medium text-ink">{t(`source.${f.source}`)}</dd>
                </div>
                <div>
                  <dt className="text-xs text-mist">{t("ownerLabel")}</dt>
                  <dd className="mt-0.5 font-medium text-ink">
                    {f.ownerName ? t("ownedBy", { name: f.ownerName }) : t("unclaimed")}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-mist">{t("referenceLabel")}</dt>
                  <dd className="mt-0.5 font-mono text-xs text-ink" dir="ltr">
                    {f.reference}
                  </dd>
                </div>
              </dl>

              {f.status === "open" && res.outcomes && (
                <div className="mt-5 border-t border-line pt-4">
                  <FollowUpActions id={f.id} outcomes={res.outcomes} claimed={f.ownerName !== null} />
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
