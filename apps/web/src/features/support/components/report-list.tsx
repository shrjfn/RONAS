import { dateFormatter } from "@/lib/dates";
import { getTranslations } from "next-intl/server";
import type { ClientReport } from "../types";

const STATUS_TONE: Record<ClientReport["status"], string> = {
  open: "bg-brand-tint text-brand-deep",
  in_review: "bg-brand-wash text-brand-deep",
  resolved: "bg-canvas text-mist",
};

/**
 * The client's own filed reports. Bodies are the client's words, so they stay
 * folded away behind a disclosure rather than sitting open on the page.
 */
export async function ReportList({
  reports,
  locale,
  timezone,
}: {
  reports: ClientReport[];
  locale: string;
  timezone: string;
}) {
  const t = await getTranslations("Support");

  if (reports.length === 0) {
    return <p className="text-sm text-mist">{t("noReports")}</p>;
  }

  const fmt = dateFormatter(locale, {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: timezone,
  });

  return (
    <ul className="space-y-3">
      {reports.map((r) => (
        <li key={r.id} className="card p-4">
          <details>
            <summary className="flex cursor-pointer flex-wrap items-center gap-x-3 gap-y-2 marker:content-none [&::-webkit-details-marker]:hidden">
              <span className="flex-1 text-sm font-semibold">{r.subject}</span>
              <span className={`rounded-full px-2.5 py-0.5 text-xs font-medium ${STATUS_TONE[r.status]}`}>
                {t(`statuses.${r.status}`)}
              </span>
            </summary>
            <p className="mt-3 whitespace-pre-wrap text-sm text-mist">{r.body}</p>
          </details>
          <p className="mt-3 text-xs text-mist">
            {t(`categories.${r.category}`)} · {fmt.format(r.createdAt)}
          </p>
        </li>
      ))}
    </ul>
  );
}
