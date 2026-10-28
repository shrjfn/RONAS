"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { getChallengeToken, setChallengeToken } from "@/lib/two-factor-challenge";
import { useRouter } from "@/i18n/navigation";

/** Second sign-in step for accounts with TOTP 2FA enabled. */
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
    const res = await apiFetch("/api/v1/auth/two-factor/verify", {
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
    router.push("/dashboard");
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
            className="mt-1.5 w-full rounded-xl border border-line bg-surface px-3.5 py-2.5 text-center text-lg tracking-widest"
          />
        </label>

        {error && (
          <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
            {t("twoFactorInvalid")}
          </p>
        )}

        <button
          type="submit"
          disabled={pending || code.length < 6}
          className="w-full rounded-full bg-brand py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("twoFactorVerify")}
        </button>
      </form>
    </div>
  );
}
