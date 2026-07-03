"use client";

import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { authClient } from "@/lib/auth-client";
import { Link, useRouter } from "@/i18n/navigation";
import { saveClientIntake } from "../actions";
import { CONCERNS, DIALECTS, BUDGET_TIERS, type Concern, type Dialect, type BudgetTier } from "../constants";
import { CrisisNotice } from "./crisis-notice";

const INTAKE_STEPS = ["concerns", "dialect", "budget", "note"] as const;
type Step = (typeof INTAKE_STEPS)[number] | "account";

export function ClientIntakeWizard({
  needsAccount = false,
}: Readonly<{ needsAccount?: boolean }>) {
  const t = useTranslations("Onboarding");
  const tAuth = useTranslations("Auth");
  const locale = useLocale() as "fa" | "en";
  const router = useRouter();
  const [pending, startTransition] = useTransition();

  // Anonymous visitors answer the intake first; the account step comes last,
  // so answers live only in this component's state until sign-up succeeds.
  const steps: readonly Step[] = needsAccount
    ? [...INTAKE_STEPS, "account"]
    : INTAKE_STEPS;

  const [step, setStep] = useState<Step>("concerns");
  const [concerns, setConcerns] = useState<Concern[]>([]);
  const [dialect, setDialect] = useState<Dialect>("farsi");
  const [budget, setBudget] = useState<BudgetTier>("standard");
  const [note, setNote] = useState("");
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<"generic" | "accountExists" | false>(false);
  const [crisisFlagged, setCrisisFlagged] = useState(false);

  const stepIndex = steps.indexOf(step);
  const stepNumber = new Intl.NumberFormat(locale);

  function toggleConcern(c: Concern) {
    setConcerns((prev) => (prev.includes(c) ? prev.filter((x) => x !== c) : [...prev, c]));
  }

  function submit() {
    setError(false);
    startTransition(async () => {
      if (needsAccount) {
        const { error: signUpError } = await authClient.signUp.email({
          name: name.trim(),
          email: email.trim(),
          password,
          role: "client",
        });
        if (signUpError) {
          setError(signUpError.status === 422 ? "accountExists" : "generic");
          return;
        }
      }
      const result = await saveClientIntake({
        concerns,
        preferredDialect: dialect,
        budgetTier: budget,
        timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
        preferredLocale: locale,
        note: note.trim() || undefined,
      });
      if (!result.ok) {
        setError("generic");
        return;
      }
      // Crisis language detected (fail-open): surface emergency resources
      // immediately; the client continues when ready.
      if (result.crisisFlagged) {
        setCrisisFlagged(true);
        return;
      }
      router.push("/matches");
    });
  }

  if (crisisFlagged) {
    return (
      <div className="w-full max-w-xl">
        <div
          role="alert"
          className="rounded-2xl border border-red-300 bg-red-50 p-5 text-sm text-red-900"
        >
          <p className="font-semibold">{t("crisisDetectedTitle")}</p>
          <p className="mt-2">{t("crisisDetectedBody")}</p>
        </div>
        <CrisisNotice className="mt-6" />
        <button
          type="button"
          onClick={() => router.push("/matches")}
          className="mt-8 rounded-full bg-brand px-8 py-2.5 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
        >
          {t("crisisContinue")}
        </button>
      </div>
    );
  }

  return (
    <div className="w-full max-w-xl">
      <p className="eyebrow">
        {t("stepLabel", {
          current: stepNumber.format(stepIndex + 1),
          total: stepNumber.format(steps.length),
        })}
      </p>
      <h1 className="display mt-3 text-3xl font-semibold">{t(`steps.${step}.title`)}</h1>
      <p className="mt-3 text-mist">{t(`steps.${step}.body`)}</p>

      <div className="mt-8">
        {step === "concerns" && (
          <div className="grid grid-cols-2 gap-2" role="group" aria-label={t("steps.concerns.title")}>
            {CONCERNS.map((c) => (
              <button
                key={c}
                type="button"
                aria-pressed={concerns.includes(c)}
                onClick={() => toggleConcern(c)}
                className={`rounded-xl border px-4 py-3 text-start text-sm font-medium transition active:scale-[0.98] ${
                  concerns.includes(c)
                    ? "border-brand bg-brand-soft"
                    : "border-line text-mist hover:bg-surface"
                }`}
              >
                {t(`concerns.${c}`)}
              </button>
            ))}
          </div>
        )}

        {step === "dialect" && (
          <div className="grid gap-2" role="radiogroup" aria-label={t("steps.dialect.title")}>
            {DIALECTS.map((d) => (
              <button
                key={d}
                type="button"
                role="radio"
                aria-checked={dialect === d}
                onClick={() => setDialect(d)}
                className={`rounded-xl border px-4 py-3 text-start text-sm font-medium transition active:scale-[0.98] ${
                  dialect === d ? "border-brand bg-brand-soft" : "border-line text-mist hover:bg-surface"
                }`}
              >
                {t(`dialects.${d}`)}
              </button>
            ))}
          </div>
        )}

        {step === "note" && (
          <textarea
            value={note}
            onChange={(e) => setNote(e.target.value)}
            rows={5}
            maxLength={2000}
            placeholder={t("steps.note.placeholder")}
            aria-label={t("steps.note.title")}
            className="w-full rounded-xl border border-line bg-surface p-4 text-sm outline-none focus:border-brand"
          />
        )}

        {step === "account" && (
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              submit();
            }}
          >
            <label className="block text-sm">
              <span className="font-medium">{tAuth("name")}</span>
              <input
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
                autoComplete="name"
                className="mt-1.5 w-full rounded-xl border border-line bg-surface px-3.5 py-2.5"
              />
            </label>
            <label className="block text-sm">
              <span className="font-medium">{tAuth("email")}</span>
              <input
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                type="email"
                required
                dir="ltr"
                autoComplete="email"
                className="mt-1.5 w-full rounded-xl border border-line bg-surface px-3.5 py-2.5"
              />
            </label>
            <label className="block text-sm">
              <span className="font-medium">{tAuth("password")}</span>
              <input
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                type="password"
                required
                minLength={8}
                dir="ltr"
                autoComplete="new-password"
                className="mt-1.5 w-full rounded-xl border border-line bg-surface px-3.5 py-2.5"
              />
            </label>
          </form>
        )}

        {step === "budget" && (
          <div className="grid gap-2" role="radiogroup" aria-label={t("steps.budget.title")}>
            {BUDGET_TIERS.map((b) => (
              <button
                key={b}
                type="button"
                role="radio"
                aria-checked={budget === b}
                onClick={() => setBudget(b)}
                className={`rounded-xl border px-4 py-3 text-start transition active:scale-[0.98] ${
                  budget === b ? "border-brand bg-brand-soft" : "border-line hover:bg-surface"
                }`}
              >
                <span className="block text-sm font-semibold">{t(`budget.${b}.label`)}</span>
                <span className="mt-1 block text-sm text-mist">{t(`budget.${b}.detail`)}</span>
              </button>
            ))}
          </div>
        )}
      </div>

      {error && (
        <p role="alert" className="mt-4 text-sm font-medium text-red-700 dark:text-red-400">
          {error === "accountExists" ? (
            <>
              {t("accountExists")}{" "}
              <Link href="/sign-in" className="font-semibold underline">
                {t("signInInstead")}
              </Link>
            </>
          ) : (
            t("genericError")
          )}
        </p>
      )}

      <div className="mt-8 flex items-center justify-between gap-3">
        <button
          type="button"
          onClick={() => setStep(steps[stepIndex - 1])}
          disabled={stepIndex === 0 || pending}
          className="rounded-full border border-line px-6 py-2.5 text-sm font-medium transition hover:bg-surface active:scale-[0.98] disabled:invisible"
        >
          {t("back")}
        </button>
        {stepIndex < steps.length - 1 ? (
          <button
            type="button"
            onClick={() => setStep(steps[stepIndex + 1])}
            disabled={step === "concerns" && concerns.length === 0}
            className="rounded-full bg-brand px-8 py-2.5 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
          >
            {t("next")}
          </button>
        ) : (
          <button
            type="button"
            onClick={submit}
            disabled={
              pending ||
              (step === "account" && (!name.trim() || !email.trim() || password.length < 8))
            }
            className="rounded-full bg-brand px-8 py-2.5 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
          >
            {step === "account" ? t("createAccount") : t("findMatches")}
          </button>
        )}
      </div>

      <CrisisNotice className="mt-10" />
    </div>
  );
}
