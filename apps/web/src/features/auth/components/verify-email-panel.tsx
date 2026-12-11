"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { Link } from "@/i18n/navigation";
import { clearLinkToken, readLinkToken } from "./account-link-token";

/**
 * Confirms an address from a mailed link. It waits for a click rather than
 * posting on load, so a mail scanner that opens the link confirms nothing.
 */
export function VerifyEmailPanel() {
  const t = useTranslations("Auth");
  const [state, setState] = useState<"idle" | "pending" | "done" | "expired" | "error">("idle");

  async function confirm() {
    const token = readLinkToken();
    if (!token) {
      setState("expired");
      return;
    }
    setState("pending");
    const res = await apiFetch("/api/v1/auth/email/verify", { method: "POST", json: { token } });
    if (res.ok) {
      clearLinkToken();
      setState("done");
      return;
    }
    setState(res.error === "invalid" ? "expired" : "error");
  }

  return (
    <div className="w-full max-w-sm">
      <h1 className="display text-3xl font-bold">{t(state === "done" ? "verifyDoneTitle" : "verifyTitle")}</h1>
      {state === "done" ? (
        <>
          <p role="status" className="mt-3 text-sm text-mist">
            {t("verifyDoneBody")}
          </p>
          <Link href="/sign-in" className="btn btn-primary mt-8 w-full py-3">
            {t("continue")}
          </Link>
        </>
      ) : (
        <>
          <p className="mt-3 text-sm text-mist">{t("verifyLede")}</p>
          {(state === "expired" || state === "error") && (
            <p role="alert" className="mt-6 text-sm font-medium text-danger-ink">
              {t(state === "expired" ? "verifyExpired" : "genericError")}
            </p>
          )}
          <button
            type="button"
            onClick={confirm}
            disabled={state === "pending"}
            className="btn btn-primary mt-8 w-full py-3 disabled:opacity-50"
          >
            {t("verifySubmit")}
          </button>
        </>
      )}
    </div>
  );
}
