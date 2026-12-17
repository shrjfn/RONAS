import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { Link } from "@/i18n/navigation";
import { IconArrow } from "@/components/icons";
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
  // Rendered on the server, so the zone is named next to every time (RULES R6.4).
  const fmt = dateFormatter(locale, {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    timeZoneName: "short",
  });
  // IconArrow's directions are physical, so "on" resolves against the reading direction.
  const forward = locale === "fa" ? "start" : "end";

  return (
    <div className="max-w-3xl space-y-8">
      <AdminPageHeader title={t("inboxHeading")} description={t("inboxNote")} />

      {!res.ok ? (
        <StatePanel tone="error" title={t("inboxErrorTitle")} body={t("inboxErrorBody")}>
          <Link href="/admin/inbox" className="btn btn-secondary inline-flex min-h-11 items-center px-5 text-sm">
            {t("retry")}
          </Link>
        </StatePanel>
      ) : res.threads.length === 0 ? (
        <StatePanel title={t("noThreads")} body={t("noThreadsBody")} />
      ) : (
        <ul className="card divide-y divide-line overflow-hidden" aria-label={t("inboxHeading")}>
          {res.threads.map((th) => (
            <li key={th.id}>
              <Link
                href={`/admin/inbox/${th.id}`}
                className="flex min-h-14 flex-wrap items-center gap-x-4 gap-y-1 px-5 py-3 transition-colors hover:bg-brand-wash sm:px-6"
              >
                <span className="min-w-0 flex-1 truncate font-medium text-ink">{th.clientName}</span>
                {th.lastMessageAt && (
                  <time dateTime={th.lastMessageAt} className="text-sm tabular-nums text-mist">
                    {fmt.format(new Date(th.lastMessageAt))}
                  </time>
                )}
                <span aria-hidden className="text-mist">
                  <IconArrow direction={forward} size={16} />
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
