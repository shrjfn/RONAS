import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { Link } from "@/i18n/navigation";
import { AdminPageHeader, StatePanel } from "@/features/admin/components/admin-ui";
import { FollowUpActions } from "@/features/safety/components/follow-up-actions";
import type { SafetyFollowUp, SafetyOutcome } from "@/features/safety/types";

type ListBody = { followUps: SafetyFollowUp[]; outcomes: SafetyOutcome[] };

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
  const fmt = dateFormatter(locale, { dateStyle: "medium", timeStyle: "short" });

  const tab = (key: "open" | "closed") =>
    `rounded-full px-4 py-1.5 text-sm font-medium transition ${
      status === key ? "bg-ink text-canvas" : "text-mist hover:bg-surface hover:text-ink"
    }`;

  return (
    <div className="max-w-4xl space-y-8">
      <AdminPageHeader title={t("title")} description={t("description")} />

      <nav aria-label={t("viewsLabel")} className="flex gap-2">
        <Link href="/admin/safety" className={tab("open")} aria-current={status === "open" ? "page" : undefined}>
          {t("viewOpen")}
        </Link>
        <Link
          href="/admin/safety?view=closed"
          className={tab("closed")}
          aria-current={status === "closed" ? "page" : undefined}
        >
          {t("viewClosed")}
        </Link>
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
        <ul className="space-y-3">
          {res.followUps.map((f) => (
            <li key={f.id} className="card space-y-4 p-5">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0">
                  <p className="font-mono text-xs text-mist" dir="ltr">
                    {f.reference}
                  </p>
                  <p className="mt-1 font-medium">{f.clientName}</p>
                  <p className="text-sm text-mist" dir="ltr">
                    {f.clientEmail}
                  </p>
                </div>
                <div className="text-end text-sm">
                  <p className="font-medium">{t(`source.${f.source}`)}</p>
                  {f.status === "open" ? (
                    <p className={f.overdue ? "font-semibold text-danger-ink" : "text-mist"}>
                      {t(f.overdue ? "overdueSince" : "dueBy", { when: fmt.format(new Date(f.dueAt)) })}
                    </p>
                  ) : (
                    f.outcome && <p className="text-mist">{t(`outcome.${f.outcome}`)}</p>
                  )}
                  <p className="text-mist">
                    {f.ownerName ? t("ownedBy", { name: f.ownerName }) : t("unclaimed")}
                  </p>
                </div>
              </div>
              {f.status === "open" && res.outcomes && (
                <FollowUpActions id={f.id} outcomes={res.outcomes} claimed={f.ownerName !== null} />
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
