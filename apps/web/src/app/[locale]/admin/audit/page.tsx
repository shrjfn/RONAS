import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch, withQuery } from "@/lib/api";
import { Link } from "@/i18n/navigation";
import { AdminPageHeader, StatePanel, StatusPill, TableShell } from "@/features/admin/components/admin-ui";

type Entry = {
  id: string;
  actorName: string;
  actorEmail: string;
  action: string;
  detail: string | null;
  subjectId: string | null;
  subjectClientId: string | null;
  createdAt: string;
};

/** Actions with their own label; an admin change shows its route instead. */
const LABELS: Record<string, string> = {
  "messages.read": "messagesRead",
  "progress.view": "progressView",
  "settings.update": "settingsUpdate",
  "admin.document_read": "documentRead",
  "admin.override": "override",
};

const VIEWS = [
  { key: "all", action: undefined },
  { key: "overrides", action: "admin.override" },
  { key: "changes", action: "admin.mutation" },
  { key: "reads", action: "admin.document_read" },
] as const;

/** An override's detail is "<what changed>; reason: <reason>". */
function splitOverride(detail: string): { change: string; reason: string | null } {
  const at = detail.indexOf("; reason: ");
  return at < 0 ? { change: detail, reason: null } : { change: detail.slice(0, at), reason: detail.slice(at + 10) };
}

/**
 * The admin audit log (audit G-17): every admin change, every super admin
 * override with its reason, every vetting document opened, and every read of
 * a client's records by someone else. Newest first; records are named by id
 * and nothing that was submitted is kept, except an override's stated reason.
 */
export default async function AdminAuditPage({
  searchParams,
}: Readonly<{ searchParams: Promise<{ before?: string; view?: string }> }>) {
  const { before, view: rawView } = await searchParams;
  const locale = await getLocale();
  const t = await getTranslations("Admin.audit");
  const view = VIEWS.find((v) => v.key === rawView) ?? VIEWS[0];
  const res = await apiFetch<{ entries: Entry[]; pageSize: number }>(
    withQuery("/api/v1/admin/audit", { before, action: view.action }),
  );
  const fmt = dateFormatter(locale, { dateStyle: "medium", timeStyle: "medium" });
  const header = <AdminPageHeader eyebrow={t("eyebrow")} title={t("title")} description={t("description")} />;

  if (!res.ok) {
    return (
      <div className="space-y-8">
        {header}
        <StatePanel tone="error" title={t(res.error === "forbidden" ? "forbidden" : "error")} />
      </div>
    );
  }
  const last = res.entries.at(-1);

  return (
    <div className="space-y-8">
      {header}

      <nav aria-label={t("views")} className="flex flex-wrap gap-2">
        {VIEWS.map((v) => {
          const active = v.key === view.key;
          return (
            <Link
              key={v.key}
              href={v.key === "all" ? "/admin/audit" : `/admin/audit?view=${v.key}`}
              aria-current={active ? "page" : undefined}
              className={`inline-flex min-h-11 items-center rounded-full border px-4 text-sm font-semibold transition-colors ${
                active ? "border-brand bg-brand-tint text-ink" : "border-line bg-surface text-mist hover:text-ink"
              }`}
            >
              {t(`view.${v.key}`)}
            </Link>
          );
        })}
      </nav>

      {res.entries.length === 0 ? (
        <StatePanel title={t("empty")} />
      ) : (
        <TableShell caption={t("title")}>
          <thead>
            <tr>
              <th scope="col">{t("when")}</th>
              <th scope="col">{t("who")}</th>
              <th scope="col">{t("what")}</th>
              <th scope="col">{t("record")}</th>
            </tr>
          </thead>
          <tbody>
            {res.entries.map((e) => {
              const override = e.action === "admin.override" && e.detail ? splitOverride(e.detail) : null;
              return (
                <tr key={e.id} className="align-top">
                  <td className="whitespace-nowrap text-mist">
                    <time dateTime={e.createdAt}>{fmt.format(new Date(e.createdAt))}</time>
                  </td>
                  <td>
                    <p className="font-medium text-ink">{e.actorName}</p>
                    <p className="text-xs text-mist" dir="ltr">
                      {e.actorEmail}
                    </p>
                  </td>
                  <td className="max-w-md">
                    {override ? (
                      <div className="space-y-1.5">
                        <StatusPill tone="warning">{t("action.override")}</StatusPill>
                        <code className="block break-words text-xs text-ink" dir="ltr">
                          {override.change}
                        </code>
                        {override.reason && (
                          <p className="text-xs text-mist">
                            <span className="font-semibold text-ink">{t("reason")}</span> <bdi>{override.reason}</bdi>
                          </p>
                        )}
                      </div>
                    ) : e.action === "admin.mutation" && e.detail ? (
                      <code className="text-xs text-ink" dir="ltr">
                        {e.detail}
                      </code>
                    ) : (
                      t(`action.${LABELS[e.action] ?? "other"}`)
                    )}
                  </td>
                  <td>
                    <code className="text-xs text-mist" dir="ltr">
                      {e.subjectId ?? e.subjectClientId ?? "—"}
                    </code>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </TableShell>
      )}
      {last && res.entries.length >= res.pageSize && (
        <Link
          href={withQuery("/admin/audit", { before: last.createdAt, view: view.key === "all" ? undefined : view.key })}
          className="btn btn-secondary inline-block px-5 py-2 text-sm"
        >
          {t("older")}
        </Link>
      )}
    </div>
  );
}
