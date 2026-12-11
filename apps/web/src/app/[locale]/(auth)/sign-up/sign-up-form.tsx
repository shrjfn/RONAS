"use client";

import { useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { Link, useRouter } from "@/i18n/navigation";
import { ConsentChecks, allGiven, type ConsentKind } from "@/features/legal/components/consent-checks";

export function SignUpForm({
  initialRole,
}: Readonly<{ initialRole: "client" | "therapist" }>) {
  const t = useTranslations("Auth");
  const locale = useLocale();
  const router = useRouter();
  const [role, setRole] = useState<"client" | "therapist">(initialRole);
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [consents, setConsents] = useState<ConsentKind[]>([]);
  // A client also gives health-data consent; a therapist does not need it.
  const needed: readonly ConsentKind[] =
    role === "client" ? ["terms", "age_18", "health_data"] : ["terms", "age_18"];

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(null);
    setPending(true);
    const form = new FormData(e.currentTarget);
    const res = await apiFetch("/api/v1/auth/sign-up", {
      method: "POST",
      json: {
        name: String(form.get("name")),
        email: String(form.get("email")),
        password: String(form.get("password")),
        role,
        locale,
        consents: consents.filter((k) => needed.includes(k)),
      },
    });
    setPending(false);
    if (!res.ok) {
      setError(
        t(
          res.error === "email_taken"
            ? "emailTaken"
            : res.error === "weak_password"
              ? "weakPassword"
              : "genericError",
        ),
      );
      return;
    }
    router.push("/dashboard");
    router.refresh();
  }

  return (
    <div className="w-full max-w-sm">
      <h1 className="display text-3xl font-bold">{t("signUp")}</h1>

      <div className="mt-8 grid grid-cols-2 gap-2" role="radiogroup">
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

      <form onSubmit={handleSubmit} className="mt-5 space-y-4">
        <label className="block text-sm">
          <span className="font-medium">{t("name")}</span>
          <input
            name="name"
            required
            className="mt-1.5 w-full rounded-xl border border-line bg-surface px-3.5 py-2.5"
          />
        </label>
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
            minLength={8}
            dir="ltr"
            className="mt-1.5 w-full rounded-xl border border-line bg-surface px-3.5 py-2.5"
          />
        </label>

        <ConsentChecks kinds={needed} value={consents} onChange={setConsents} />

        {error && (
          <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
            {error}
          </p>
        )}

        <button
          type="submit"
          disabled={pending || !allGiven(needed, consents)}
          className="w-full rounded-full bg-brand py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("signUp")}
        </button>
      </form>

      <p className="mt-6 text-center text-sm text-mist">
        {t("haveAccount")}{" "}
        <Link href="/sign-in" className="font-semibold text-brand hover:underline">
          {t("signIn")}
        </Link>
      </p>
    </div>
  );
}
