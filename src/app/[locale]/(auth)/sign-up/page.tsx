"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { authClient } from "@/lib/auth-client";
import { Link, useRouter } from "@/i18n/navigation";

export default function SignUpPage() {
  const t = useTranslations("Auth");
  const router = useRouter();
  const [role, setRole] = useState<"client" | "therapist">("client");
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(null);
    setPending(true);
    const form = new FormData(e.currentTarget);
    const { error } = await authClient.signUp.email({
      name: String(form.get("name")),
      email: String(form.get("email")),
      password: String(form.get("password")),
      role,
    });
    setPending(false);
    if (error) {
      setError(error.message ?? t("genericError"));
      return;
    }
    router.push("/dashboard");
  }

  return (
    <main className="flex min-h-screen items-center justify-center bg-[#faf7f2] px-6">
      <div className="w-full max-w-sm rounded-2xl bg-white p-8 shadow-sm ring-1 ring-stone-200/60">
        <h1 className="text-2xl font-bold text-stone-900">{t("signUp")}</h1>

        <div className="mt-6 grid grid-cols-2 gap-2" role="radiogroup">
          {(["client", "therapist"] as const).map((r) => (
            <button
              key={r}
              type="button"
              role="radio"
              aria-checked={role === r}
              onClick={() => setRole(r)}
              className={`rounded-xl border px-3 py-2 text-sm transition ${
                role === r
                  ? "border-emerald-700 bg-emerald-50 text-emerald-900"
                  : "border-stone-200 text-stone-600 hover:bg-stone-50"
              }`}
            >
              {r === "client" ? t("iAmClient") : t("iAmTherapist")}
            </button>
          ))}
        </div>

        <form onSubmit={handleSubmit} className="mt-4 space-y-4">
          <label className="block text-sm">
            <span className="text-stone-700">{t("name")}</span>
            <input
              name="name"
              required
              className="mt-1 w-full rounded-lg border border-stone-300 px-3 py-2 outline-none focus:border-emerald-700"
            />
          </label>
          <label className="block text-sm">
            <span className="text-stone-700">{t("email")}</span>
            <input
              name="email"
              type="email"
              required
              dir="ltr"
              className="mt-1 w-full rounded-lg border border-stone-300 px-3 py-2 outline-none focus:border-emerald-700"
            />
          </label>
          <label className="block text-sm">
            <span className="text-stone-700">{t("password")}</span>
            <input
              name="password"
              type="password"
              required
              minLength={8}
              dir="ltr"
              className="mt-1 w-full rounded-lg border border-stone-300 px-3 py-2 outline-none focus:border-emerald-700"
            />
          </label>

          {error && (
            <p role="alert" className="text-sm text-red-600">
              {error}
            </p>
          )}

          <button
            type="submit"
            disabled={pending}
            className="w-full rounded-lg bg-emerald-700 py-2.5 font-semibold text-white transition hover:bg-emerald-800 disabled:opacity-50"
          >
            {t("signUp")}
          </button>
        </form>

        <p className="mt-4 text-center text-sm text-stone-600">
          {t("haveAccount")}{" "}
          <Link href="/sign-in" className="font-medium text-emerald-700 hover:underline">
            {t("signIn")}
          </Link>
        </p>
      </div>
    </main>
  );
}
