"use client";

import { useId, useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { useRouter } from "@/i18n/navigation";

/**
 * The client's own data controls (audit F-07, F-08): health-data consent,
 * a download of everything held, and account deletion.
 */
export function DataControls({ healthConsent }: Readonly<{ healthConsent: boolean }>) {
  const t = useTranslations("Legal.data");
  const router = useRouter();
  const passwordId = useId();
  const [pending, startTransition] = useTransition();
  const [consentError, setConsentError] = useState(false);
  const [exportError, setExportError] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  function setConsent(granted: boolean) {
    setConsentError(false);
    startTransition(async () => {
      const res = await apiFetch("/api/v1/me/consents", { method: "POST", json: { kind: "health_data", granted } });
      if (!res.ok) {
        setConsentError(true);
        return;
      }
      router.refresh();
    });
  }

  function download() {
    setExportError(null);
    startTransition(async () => {
      const res = await apiFetch<{ export: unknown }>("/api/v1/me/export");
      if (!res.ok) {
        setExportError(t(res.error === "too_many" ? "exportTooMany" : "error"));
        return;
      }
      const blob = new Blob([JSON.stringify(res.export, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = "ronas-data-export.json";
      a.click();
      URL.revokeObjectURL(url);
    });
  }

  function erase(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const password = String(new FormData(e.currentTarget).get("password"));
    setDeleteError(null);
    startTransition(async () => {
      const res = await apiFetch("/api/v1/me/delete", { method: "POST", json: { password } });
      if (!res.ok) {
        const key =
          res.error === "wrong_password"
            ? "deleteWrongPassword"
            : res.error === "has_upcoming_sessions"
              ? "deleteUpcoming"
              : res.error === "too_many"
                ? "deleteTooMany"
                : "error";
        setDeleteError(t(key));
        return;
      }
      router.push("/");
      router.refresh();
    });
  }

  return (
    <div className="space-y-8">
      <div>
        <h3 className="font-semibold">{t("consentHeading")}</h3>
        <p className="mt-2 max-w-prose text-sm text-mist">
          {t(healthConsent ? "consentGiven" : "consentNotGiven")}
        </p>
        <button
          type="button"
          disabled={pending}
          onClick={() => setConsent(!healthConsent)}
          className="btn btn-outline mt-4 px-5 py-2 text-sm disabled:opacity-50"
        >
          {t(healthConsent ? "withdraw" : "give")}
        </button>
        {consentError && (
          <p role="alert" className="mt-2 text-sm font-medium text-danger-ink">
            {t("error")}
          </p>
        )}
      </div>

      <div>
        <h3 className="font-semibold">{t("exportHeading")}</h3>
        <p className="mt-2 max-w-prose text-sm text-mist">{t("exportBody")}</p>
        <button
          type="button"
          disabled={pending}
          onClick={download}
          className="btn btn-outline mt-4 px-5 py-2 text-sm disabled:opacity-50"
        >
          {t("exportButton")}
        </button>
        {exportError && (
          <p role="alert" className="mt-2 text-sm font-medium text-danger-ink">
            {exportError}
          </p>
        )}
      </div>

      <div>
        <h3 className="font-semibold text-danger-ink">{t("deleteHeading")}</h3>
        <p className="mt-2 max-w-prose text-sm text-mist">{t("deleteBody")}</p>
        {!confirming ? (
          <button
            type="button"
            onClick={() => setConfirming(true)}
            className="btn btn-outline mt-4 border-danger px-5 py-2 text-sm text-danger-ink"
          >
            {t("deleteButton")}
          </button>
        ) : (
          <form onSubmit={erase} className="mt-4 max-w-sm space-y-3">
            <label htmlFor={passwordId} className="block text-sm font-medium">
              {t("deletePassword")}
            </label>
            <input
              id={passwordId}
              name="password"
              type="password"
              required
              dir="ltr"
              autoComplete="current-password"
              className="w-full rounded-card border border-line bg-surface px-3.5 py-2.5"
            />
            <div className="flex flex-wrap gap-3">
              <button
                type="submit"
                disabled={pending}
                className="btn mt-1 bg-danger px-5 py-2 text-sm text-white disabled:opacity-50"
              >
                {t("deleteConfirm")}
              </button>
              <button type="button" onClick={() => setConfirming(false)} className="btn btn-outline mt-1 px-5 py-2 text-sm">
                {t("cancel")}
              </button>
            </div>
          </form>
        )}
        {deleteError && (
          <p role="alert" className="mt-2 text-sm font-medium text-danger-ink">
            {deleteError}
          </p>
        )}
      </div>
    </div>
  );
}
