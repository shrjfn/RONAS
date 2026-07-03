"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { authClient } from "@/lib/auth-client";
import { Link, useRouter } from "@/i18n/navigation";

export default function SignInPage() {
  const t = useTranslations("Auth");
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(null);
    setPending(true);
    const form = new FormData(e.currentTarget);
    const { data, error } = await authClient.signIn.email({
      email: String(form.get("email")),
      password: String(form.get("password")),
    });
    setPending(false);
    if (error) {
      setError(error.message ?? t("genericError"));
      return;
    }
    // Accounts with 2FA enabled must verify a TOTP code before the session
    // is fully signed in.
    if (data && "twoFactorRedirect" in data && data.twoFactorRedirect) {
      router.push("/two-factor");
      return;
    }
    router.push("/dashboard");
  }

  return (
    <div className="w-full max-w-sm">
      <h1 className="display text-3xl font-bold">{t("signIn")}</h1>

      <form onSubmit={handleSubmit} className="mt-8 space-y-4">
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
        {t("noAccount")}{" "}
        <Link href="/onboarding" className="font-semibold text-brand hover:underline">
          {t("startIntake")}
        </Link>
      </p>
    </div>
  );
}
