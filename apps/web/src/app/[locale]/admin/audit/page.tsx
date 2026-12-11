import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch, withQuery } from "@/lib/api";
import { Link } from "@/i18n/navigation";
import { AdminPageHeader, StatePanel } from "@/features/admin/components/admin-ui";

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
};

/**
 * The admin audit log (audit G-17): every admin change, every vetting document
 * opened, every read of a client's records by someone else. Newest first; the
 * log names records by id and never holds what was submitted.
 */
export default async function AdminAuditPage({
  searchParams,
}: Readonly<{ searchParams: Promise<{ before?: string }> }>) {
  const { before } = await searchParams;
  const locale = await getLocale();
  const t = await getTranslations("Admin.audit");
  const res = await apiFetch<{ entries: Entry[]; pageSize: number }>(withQuery("/api/v1/admin/audit", { before }));
  const fmt = dateFormatter(locale, { dateStyle: "medium", timeStyle: "medium" });

  if (!res.ok) {
    return (
      <div className="max-w-5xl space-y-8">
        <AdminPageHeader title={t("title")} description={t("description")} />
        <StatePanel title={t(res.error === "forbidden" ? "forbidden" : "error")} />
      </div>
    );
  }
  const last = res.entries.at(-1);

  return (
    <div className="max-w-5xl space-y-8">
      <AdminPageHeader title={t("title")} description={t("description")} />
      {res.entries.length === 0 ? (
        <StatePanel title={t("empty")} />
      ) : (
        <div className="card overflow-x-auto">
          <table className="w-full text-start text-sm">
            <thead className="bg-surface text-xs text-mist">
              <tr>
                <th scope="col" className="px-4 py-2 text-start font-semibold">{t("when")}</th>
                <th scope="col" className="px-4 py-2 text-start font-semibold">{t("who")}</th>
                <th scope="col" className="px-4 py-2 text-start font-semibold">{t("what")}</th>
                <th scope="col" className="px-4 py-2 text-start font-semibold">{t("record")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {res.entries.map((e) => (
                <tr key={e.id} className="align-top">
                  <td className="whitespace-nowrap px-4 py-2.5 text-mist">{fmt.format(new Date(e.createdAt))}</td>
                  <td className="px-4 py-2.5">
                    <div className="font-medium">{e.actorName}</div>
                    <div className="text-xs text-mist" dir="ltr">{e.actorEmail}</div>
                  </td>
                  <td className="px-4 py-2.5">
                    {e.action === "admin.mutation" && e.detail ? (
                      <code className="text-xs" dir="ltr">{e.detail}</code>
                    ) : (
                      t(`action.${LABELS[e.action] ?? "other"}`)
                    )}
                  </td>
                  <td className="px-4 py-2.5">
                    <code className="text-xs text-mist" dir="ltr">
                      {e.subjectId ?? e.subjectClientId ?? "—"}
                    </code>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {last && res.entries.length >= res.pageSize && (
        <Link href={`/admin/audit?before=${encodeURIComponent(last.createdAt)}`} className="btn btn-outline px-5 py-2 text-sm">
          {t("older")}
        </Link>
      )}
    </div>
  );
}
