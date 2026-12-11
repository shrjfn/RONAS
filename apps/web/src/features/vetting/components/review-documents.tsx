"use client";

import { dateFormatter } from "@/lib/dates";
import { useEffect, useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { apiBlob, apiFetch } from "@/lib/api";
import type { VettingDocument } from "../types";
import { formatSize } from "./document-size";

/**
 * A reviewer's view of a therapist's vetting documents. Opening one downloads
 * it; the API records every open in the audit log.
 */
export function ReviewDocuments({ therapistId }: Readonly<{ therapistId: string }>) {
  const t = useTranslations("Vetting.documents");
  const locale = useLocale();
  const [docs, setDocs] = useState<VettingDocument[] | null>(null);
  const [error, setError] = useState(false);
  const [pending, startTransition] = useTransition();
  const fmt = dateFormatter(locale, { dateStyle: "medium" });
  const base = `/api/v1/admin/therapists/${encodeURIComponent(therapistId)}/documents`;

  useEffect(() => {
    let live = true;
    void apiFetch<{ documents: VettingDocument[] }>(base).then((res) => {
      if (live) setDocs(res.ok ? res.documents : []);
    });
    return () => {
      live = false;
    };
  }, [base]);

  function open(doc: VettingDocument) {
    setError(false);
    startTransition(async () => {
      const res = await apiBlob(`${base}/${encodeURIComponent(doc.id)}`);
      if (!res.ok) {
        setError(true);
        return;
      }
      const url = URL.createObjectURL(res.blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = res.fileName ?? doc.fileName;
      a.click();
      URL.revokeObjectURL(url);
    });
  }

  if (docs === null) return null;
  return (
    <div className="space-y-2">
      {docs.length === 0 ? (
        <p className="text-sm text-mist">{t("reviewEmpty")}</p>
      ) : (
        <ul className="divide-y divide-line rounded-card border border-line">
          {docs.map((d) => (
            <li key={d.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5 text-sm">
              <div className="min-w-0">
                <p className="truncate font-medium" dir="auto">
                  {d.fileName}
                </p>
                <p className="text-xs text-mist">
                  {t(`kind.${d.kind}`)} · {formatSize(d.sizeBytes, locale)} · {fmt.format(new Date(d.createdAt))}
                </p>
              </div>
              <button
                type="button"
                disabled={pending}
                onClick={() => open(d)}
                className="rounded-full bg-surface px-4 py-1 text-xs font-medium ring-1 ring-line transition hover:bg-canvas disabled:opacity-50"
              >
                {t("open")}
              </button>
            </li>
          ))}
        </ul>
      )}
      <p className="text-xs text-mist">{t("auditedNote")}</p>
      {error && (
        <p role="alert" className="text-sm font-medium text-danger-ink">
          {t("error")}
        </p>
      )}
    </div>
  );
}
