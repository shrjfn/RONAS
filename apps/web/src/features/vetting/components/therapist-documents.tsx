"use client";

import { dateFormatter } from "@/lib/dates";
import { useCallback, useEffect, useId, useRef, useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { DOCUMENT_KINDS, MAX_DOCUMENT_BYTES, type DocumentKind, type VettingDocument } from "../types";
import { formatSize } from "./document-size";

const ERRORS: Record<string, string> = {
  too_large: "errorTooLarge",
  unsupported_type: "errorType",
  too_many_documents: "errorTooMany",
  locked: "errorLocked",
  no_profile: "errorNoProfile",
};

/**
 * The therapist's vetting documents (audit G-10): upload a licence and the
 * rest, see what is on file, and remove a file until credentials have passed.
 */
export function TherapistDocuments({ locked }: Readonly<{ locked: boolean }>) {
  const t = useTranslations("Vetting.documents");
  const locale = useLocale();
  const kindId = useId();
  const fileId = useId();
  const fileRef = useRef<HTMLInputElement>(null);
  const [docs, setDocs] = useState<VettingDocument[] | null>(null);
  const [kind, setKind] = useState<DocumentKind>("license");
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [pending, startTransition] = useTransition();
  const fmt = dateFormatter(locale, { dateStyle: "medium" });

  const load = useCallback(async () => {
    const res = await apiFetch<{ documents: VettingDocument[] }>("/api/v1/therapist/documents");
    setDocs(res.ok ? res.documents : []);
  }, []);

  useEffect(() => {
    let live = true;
    void apiFetch<{ documents: VettingDocument[] }>("/api/v1/therapist/documents").then((res) => {
      if (live) setDocs(res.ok ? res.documents : []);
    });
    return () => {
      live = false;
    };
  }, []);

  function upload(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const file = fileRef.current?.files?.[0];
    setError(null);
    setDone(false);
    if (!file) return;
    if (file.size > MAX_DOCUMENT_BYTES) {
      setError(t("errorTooLarge"));
      return;
    }
    const form = new FormData();
    form.set("kind", kind);
    form.set("file", file);
    startTransition(async () => {
      const res = await apiFetch("/api/v1/therapist/documents", { method: "POST", form });
      if (!res.ok) {
        setError(t(ERRORS[res.error] ?? "error"));
        return;
      }
      if (fileRef.current) fileRef.current.value = "";
      setDone(true);
      await load();
    });
  }

  function remove(id: string) {
    setError(null);
    startTransition(async () => {
      const res = await apiFetch(`/api/v1/therapist/documents/${encodeURIComponent(id)}`, { method: "DELETE" });
      if (!res.ok) {
        setError(t(ERRORS[res.error] ?? "error"));
        return;
      }
      await load();
    });
  }

  const hasLicense = docs?.some((d) => d.kind === "license") ?? false;

  return (
    <div className="space-y-5">
      <p className="max-w-prose text-sm text-mist">{t(locked ? "lockedIntro" : "intro")}</p>
      {docs !== null && !hasLicense && (
        <p role="status" className="rounded-card border border-line bg-gold-soft p-3 text-sm text-gold-ink">
          {t("needLicense")}
        </p>
      )}

      {docs === null ? null : docs.length === 0 ? (
        <p className="text-sm text-mist">{t("empty")}</p>
      ) : (
        <ul className="divide-y divide-line rounded-card border border-line">
          {docs.map((d) => (
            <li key={d.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm">
              <div className="min-w-0">
                <p className="truncate font-medium" dir="auto">
                  {d.fileName}
                </p>
                <p className="text-xs text-mist">
                  {t(`kind.${d.kind}`)} · {formatSize(d.sizeBytes, locale)} · {fmt.format(new Date(d.createdAt))}
                </p>
              </div>
              {!locked && (
                <button
                  type="button"
                  disabled={pending}
                  onClick={() => remove(d.id)}
                  className="text-xs font-medium text-danger-ink underline-offset-4 hover:underline disabled:opacity-50"
                >
                  {t("remove")}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}

      <form onSubmit={upload} className="grid gap-3 sm:grid-cols-[minmax(0,12rem)_minmax(0,1fr)_auto] sm:items-end">
        <div>
          <label htmlFor={kindId} className="block text-xs font-semibold">
            {t("kindLabel")}
          </label>
          <select
            id={kindId}
            value={kind}
            onChange={(e) => setKind(e.target.value as DocumentKind)}
            className="mt-1 w-full rounded-card border border-line bg-surface px-3 py-2 text-sm"
          >
            {DOCUMENT_KINDS.map((k) => (
              <option key={k} value={k}>
                {t(`kind.${k}`)}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor={fileId} className="block text-xs font-semibold">
            {t("fileLabel")}
          </label>
          <input
            id={fileId}
            ref={fileRef}
            type="file"
            required
            accept="application/pdf,image/jpeg,image/png"
            className="mt-1 block w-full text-sm file:me-3 file:rounded-full file:border-0 file:bg-brand-wash file:px-4 file:py-1.5 file:text-sm file:font-medium"
          />
        </div>
        <button type="submit" disabled={pending} className="btn btn-primary px-5 py-2 text-sm disabled:opacity-50">
          {pending ? t("uploading") : t("upload")}
        </button>
      </form>
      <p className="text-xs text-mist">{t("hint")}</p>
      {error && (
        <p role="alert" className="text-sm font-medium text-danger-ink">
          {error}
        </p>
      )}
      {done && !error && (
        <p role="status" className="text-sm font-medium text-success-ink">
          {t("uploaded")}
        </p>
      )}
    </div>
  );
}
