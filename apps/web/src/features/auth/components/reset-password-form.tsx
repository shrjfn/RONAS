"use client";

import { useId, useState } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { Link } from "@/i18n/navigation";
import { clearLinkToken, readLinkToken } from "./account-link-token";

const MIN_PASSWORD = 8;

type ResetError = "mismatch" | "weak" | "expired" | "generic";

/**
 * Sets a new password from a mailed link. A reset signs the account out
 * everywhere, so success sends the person to sign in again.
 */
export function ResetPasswordForm() {
  const t = useTranslations("Auth");
  const errorId = useId();
  const [error, setError] = useState<ResetError | null>(null);
  const [pending, setPending] = useState(false);
  const [done, setDone] = useState(false);

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const password = String(form.get("password"));
    if (password !== String(form.get("confirm"))) {
      setError("mismatch");
      return;
    }
    const token = readLinkToken();
    if (!token) {
      setError("expired");
      return;
    }
    setError(null);
    setPending(true);
    const res = await apiFetch("/api/v1/auth/password/reset", {
      method: "POST",
      json: { token, password },
    });
    setPending(false);
    if (res.ok) {
      clearLinkToken();
      setDone(true);
      return;
    }
    setError(res.error === "weak_password" ? "weak" : res.error === "invalid" ? "expired" : "generic");
  }

  const field =
    "mt-1.5 w-full rounded-card border border-line bg-surface px-3.5 py-2.5 outline-none transition focus:border-brand";
  const message: Record<ResetError, string> = {
    mismatch: t("resetMismatch"),
    weak: t("weakPassword"),
    expired: t("resetExpired"),
    generic: t("genericError"),
  };

  if (done) {
    return (
      <div className="w-full max-w-sm">
        <h1 className="display text-3xl font-bold">{t("resetDoneTitle")}</h1>
        <p role="status" className="mt-3 text-sm text-mist">
          {t("resetDoneBody")}
        </p>
        <Link href="/sign-in" className="btn btn-primary mt-8 w-full py-3">
          {t("signIn")}
        </Link>
      </div>
    );
  }

  return (
    <div className="w-full max-w-sm">
      <h1 className="display text-3xl font-bold">{t("resetTitle")}</h1>
      <p className="mt-3 text-sm text-mist">{t("resetLede")}</p>
      <form onSubmit={handleSubmit} className="mt-8 space-y-4">
        <label className="block text-sm">
          <span className="font-medium">{t("newPassword")}</span>
          <input
            name="password"
            type="password"
            required
            minLength={MIN_PASSWORD}
            dir="ltr"
            autoComplete="new-password"
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? errorId : undefined}
            className={field}
          />
        </label>
        <label className="block text-sm">
          <span className="font-medium">{t("confirmPassword")}</span>
          <input
            name="confirm"
            type="password"
            required
            minLength={MIN_PASSWORD}
            dir="ltr"
            autoComplete="new-password"
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? errorId : undefined}
            className={field}
          />
        </label>
        {error && (
          <p id={errorId} role="alert" className="text-sm font-medium text-danger-ink">
            {message[error]}{" "}
            {error === "expired" && (
              <Link href="/forgot-password" className="font-semibold underline">
                {t("resetRequestNew")}
              </Link>
            )}
          </p>
        )}
        <button type="submit" disabled={pending} className="btn btn-primary w-full py-3 disabled:opacity-50">
          {t("resetSubmit")}
        </button>
      </form>
    </div>
  );
}
