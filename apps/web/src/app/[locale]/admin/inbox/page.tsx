import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { Link } from "@/i18n/navigation";
import type { CareThread } from "@/features/messaging/types";
import { AdminPageHeader, StatePanel } from "@/features/admin/components/admin-ui";
/**
 * The care-team inbox (PRD 4.8): one thread per client, newest activity first.
 * The list carries names and times only — message bodies are read one thread
 * at a time, and the API audit-logs each read.
 */
export default async function AdminInboxPage() {
  const locale = await getLocale();
  const t = await getTranslations("Messaging");
  const res = await apiFetch<{ threads: CareThread[] }>("/api/v1/admin/threads");
  const fmt = dateFormatter(locale, { dateStyle: "medium", timeStyle: "short" });

  return (
    <div className="max-w-3xl space-y-8">
      <AdminPageHeader title={t("inboxHeading")} description={t("inboxNote")} />

      {!res.ok ? (
        <StatePanel tone="error" title={t("inboxErrorTitle")} body={t("inboxErrorBody")}>
          <Link href="/admin/inbox" className="btn btn-outline px-5 py-2 text-sm">
            {t("retry")}
          </Link>
        </StatePanel>
      ) : res.threads.length === 0 ? (
        <StatePanel title={t("noThreads")} body={t("noThreadsBody")} />
      ) : (
        <ul className="space-y-3">
          {res.threads.map((th) => (
            <li key={th.id}>
              <Link
                href={`/admin/inbox/${th.id}`}
                className="card card-hover flex flex-wrap items-center justify-between gap-3 p-4"
              >
                <span className="font-medium">{th.clientName}</span>
                {th.lastMessageAt && (
                  <span className="text-sm text-mist">{fmt.format(new Date(th.lastMessageAt))}</span>
                )}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
