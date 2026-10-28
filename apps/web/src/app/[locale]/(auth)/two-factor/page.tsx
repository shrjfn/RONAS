"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { getChallengeToken, setChallengeToken } from "@/lib/two-factor-challenge";
import { useRouter } from "@/i18n/navigation";
import { landingFor } from "@/features/account/roles";
import type { SessionUser } from "@/features/account/types";

/**
 * Second sign-in step for accounts with TOTP 2FA enabled. The verified session
 * is where the role first becomes known, so the landing is decided here.
 */
export default function TwoFactorPage() {
  const t = useTranslations("Auth");
  const router = useRouter();
  const [code, setCode] = useState("");
  const [error, setError] = useState(false);
  const [pending, setPending] = useState(false);

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(false);
    setPending(true);
    const challenge = getChallengeToken();
    if (!challenge) {
      // a reload dropped the five-minute challenge: sign in again
      setPending(false);
      router.push("/sign-in");
      return;
    }
    const res = await apiFetch<{ user: Pick<SessionUser, "role"> }>("/api/v1/auth/two-factor/verify", {
      method: "POST",
      token: challenge,
      json: { code },
    });
    setPending(false);
    if (!res.ok) {
      setError(true);
      return;
    }
    setChallengeToken(null);
    router.push(landingFor(res.user.role));
    router.refresh();
  }

  return (
    <div className="w-full max-w-sm">
      <h1 className="display text-3xl font-bold">{t("twoFactorTitle")}</h1>
      <p className="mt-3 text-sm text-mist">{t("twoFactorBody")}</p>

      <form onSubmit={handleSubmit} className="mt-8 space-y-4">
        <label className="block text-sm">
          <span className="font-medium">{t("twoFactorCode")}</span>
          <input
            value={code}
            onChange={(e) => setCode(e.target.value)}
            inputMode="numeric"
            autoComplete="one-time-code"
            pattern="[0-9]{6}"
            required
            dir="ltr"
            aria-invalid={error ? true : undefined}
            className="mt-1.5 w-full rounded-card border border-line bg-surface px-3.5 py-2.5 text-center text-lg tracking-widest outline-none transition focus:border-brand"
          />
        </label>

        {error && (
          <p role="alert" className="text-sm font-medium text-danger-ink">
            {t("twoFactorInvalid")}
          </p>
        )}

        <button
          type="submit"
          disabled={pending || code.length < 6}
          className="btn btn-primary w-full py-3 disabled:opacity-50"
        >
          {t("twoFactorVerify")}
        </button>
      </form>
    </div>
  );
}
