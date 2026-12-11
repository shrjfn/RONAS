"use client";

import { useId, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { Link } from "@/i18n/navigation";

/**
 * Asks for a reset link. The API answers the same way whether or not the
 * address has an account, so the confirmation never says which it was.
 */
export function ForgotPasswordForm() {
  const t = useTranslations("Auth");
  const locale = useLocale();
  const errorId = useId();
  const [state, setState] = useState<"idle" | "pending" | "sent" | "error">("idle");

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setState("pending");
    const form = new FormData(e.currentTarget);
    const res = await apiFetch("/api/v1/auth/password/forgot", {
      method: "POST",
      json: { email: String(form.get("email")).trim(), locale },
    });
    setState(res.ok ? "sent" : "error");
  }

  return (
    <div className="w-full max-w-sm">
      <h1 className="display text-3xl font-bold">{t("forgotTitle")}</h1>
      {state === "sent" ? (
        <div role="status" className="mt-6 rounded-card border border-line bg-surface p-5 text-sm">
          <p className="font-medium text-ink">{t("forgotSentTitle")}</p>
          <p className="mt-2 text-mist">{t("forgotSentBody")}</p>
        </div>
      ) : (
        <>
          <p className="mt-3 text-sm text-mist">{t("forgotLede")}</p>
          <form onSubmit={handleSubmit} className="mt-8 space-y-4">
            <label className="block text-sm">
              <span className="font-medium">{t("email")}</span>
              <input
                name="email"
                type="email"
                required
                dir="ltr"
                autoComplete="username"
                aria-invalid={state === "error" ? true : undefined}
                aria-describedby={state === "error" ? errorId : undefined}
                className="mt-1.5 w-full rounded-card border border-line bg-surface px-3.5 py-2.5 outline-none transition focus:border-brand"
              />
            </label>
            {state === "error" && (
              <p id={errorId} role="alert" className="text-sm font-medium text-danger-ink">
                {t("genericError")}
              </p>
            )}
            <button
              type="submit"
              disabled={state === "pending"}
              className="btn btn-primary w-full py-3 disabled:opacity-50"
            >
              {t("forgotSubmit")}
            </button>
          </form>
        </>
      )}
      <p className="mt-8 text-center text-sm">
        <Link href="/sign-in" className="font-semibold text-brand-deep underline-offset-4 hover:underline">
          {t("backToSignIn")}
        </Link>
      </p>
    </div>
  );
}
