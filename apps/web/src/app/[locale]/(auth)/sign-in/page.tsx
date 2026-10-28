"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { setChallengeToken } from "@/lib/two-factor-challenge";
import { Link, useRouter } from "@/i18n/navigation";

export default function SignInPage() {
  const t = useTranslations("Auth");
  const router = useRouter();
  // Sign-in itself is role-agnostic — the toggle only tailors the copy and the
  // "no account yet" route, since the two audiences join through different doors.
  const [role, setRole] = useState<"client" | "therapist">("client");
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(null);
    setPending(true);
    const form = new FormData(e.currentTarget);
    const res = await apiFetch<
      | { twoFactorRequired: true; challengeToken: string }
      | { twoFactorRequired?: undefined; accessToken: string }
    >("/api/v1/auth/sign-in", {
      method: "POST",
      json: { email: String(form.get("email")), password: String(form.get("password")) },
    });
    setPending(false);
    if (!res.ok) {
      setError(t(res.error === "unauthorized" ? "invalidCredentials" : "genericError"));
      return;
    }
    // Accounts with 2FA enabled must verify a TOTP code before the session
    // is fully signed in.
    if (res.twoFactorRequired) {
      setChallengeToken(res.challengeToken);
      router.push("/two-factor");
      return;
    }
    router.push("/dashboard");
    router.refresh();
  }

  return (
    <div className="w-full max-w-sm">
      <h1 className="display text-3xl font-bold">{t("signIn")}</h1>

      <p id="signin-role-label" className="mt-6 text-sm font-medium text-mist">
        {t("signingInAs")}
      </p>
      <div
        className="mt-2 grid grid-cols-2 gap-2"
        role="radiogroup"
        aria-labelledby="signin-role-label"
      >
        {(["client", "therapist"] as const).map((r) => (
          <button
            key={r}
            type="button"
            role="radio"
            aria-checked={role === r}
            onClick={() => setRole(r)}
            className={`rounded-xl border px-3 py-2.5 text-sm font-medium transition active:scale-[0.98] ${
              role === r
                ? "border-brand bg-brand-soft"
                : "border-line text-mist hover:bg-surface"
            }`}
          >
            {r === "client" ? t("iAmClient") : t("iAmTherapist")}
          </button>
        ))}
      </div>

      <p className="mt-3 text-sm text-mist">
        {role === "client" ? t("clientSignInHint") : t("therapistSignInHint")}
      </p>

      <form onSubmit={handleSubmit} className="mt-6 space-y-4">
        <label className="block text-sm">
          <span className="font-medium">{t("email")}</span>
          <input
            name="email"
            type="email"
            required
            dir="ltr"
            className="mt-1.5 w-full rounded-xl border border-line bg-surface px-3.5 py-2.5"
          />
        </label>
        <label className="block text-sm">
          <span className="font-medium">{t("password")}</span>
          <input
            name="password"
            type="password"
            required
            dir="ltr"
            className="mt-1.5 w-full rounded-xl border border-line bg-surface px-3.5 py-2.5"
          />
        </label>

        {error && (
          <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
            {error}
          </p>
        )}

        <button
          type="submit"
          disabled={pending}
          className="w-full rounded-full bg-brand py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("signIn")}
        </button>
      </form>

      <p className="mt-6 text-center text-sm text-mist">
        {role === "client" ? t("noAccount") : t("therapistNoAccount")}{" "}
        <Link
          href={role === "client" ? "/onboarding" : "/onboarding/therapist"}
          className="font-semibold text-brand hover:underline"
        >
          {role === "client" ? t("startIntake") : t("applyAsTherapist")}
        </Link>
      </p>
    </div>
  );
}
