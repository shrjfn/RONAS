"use client";

import { useEffect, useState, useTransition } from "react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useLocale, useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { Link, useRouter } from "@/i18n/navigation";
import { IconCheck } from "@/components/icons";
import { CONCERNS, DIALECTS, BUDGET_TIERS, type Concern, type Dialect, type BudgetTier } from "../constants";
import { CrisisNotice } from "./crisis-notice";
import { ConsentChecks, allGiven, type ConsentKind } from "@/features/legal/components/consent-checks";
import type { PublicPricing } from "@/features/admin/types";

const INTAKE_STEPS = ["concerns", "dialect", "budget", "note"] as const;
type Step = (typeof INTAKE_STEPS)[number] | "account";

/*
  Option tiles share the landing page's card language: a hairline sage border
  that warms on hover, and a filled sage tick once chosen. Selection is never
  colour-only — the tick carries it too.
*/
const OPTION_BASE =
  "group flex w-full items-start gap-3 rounded-card border p-4 text-start transition duration-200 active:scale-[0.99]";
const OPTION_ON = "border-brand bg-brand-wash";
const OPTION_OFF = "border-line hover:border-line-strong hover:bg-canvas";

const FIELD =
  "mt-1.5 w-full rounded-btn border border-line bg-canvas px-3.5 py-2.5 text-ink outline-none transition-colors focus:border-brand";

function Marker({ on, round }: Readonly<{ on: boolean; round?: boolean }>) {
  return (
    <span
      aria-hidden
      className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center border transition-colors ${
        round ? "rounded-full" : "rounded-[6px]"
      } ${on ? "border-brand bg-brand text-on-brand" : "border-line-strong bg-surface text-transparent"}`}
    >
      <IconCheck size={11} />
    </span>
  );
}

export function ClientIntakeWizard({
  needsAccount = false,
  initialPricing = null,
}: Readonly<{ needsAccount?: boolean; initialPricing?: PublicPricing | null }>) {
  const t = useTranslations("Onboarding");
  const tAuth = useTranslations("Auth");
  const locale = useLocale() as "fa" | "en";
  const router = useRouter();
  const reduce = useReducedMotion();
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
  const [pricing, setPricing] = useState<PublicPricing | null>(initialPricing ?? null);
  const [note, setNote] = useState("");
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [consents, setConsents] = useState<ConsentKind[]>([]);
  // A new account gives every consent with sign-up; a signed-in client gives
  // health-data consent before the intake is stored.
  const neededConsents: readonly ConsentKind[] = needsAccount ? ["terms", "age_18", "health_data"] : ["health_data"];
  const consentsGiven = allGiven(neededConsents, consents);
  const [error, setError] = useState<"generic" | "accountExists" | "weakPassword" | false>(false);
  const [crisisFlagged, setCrisisFlagged] = useState(false);

  useEffect(() => {
    if (!initialPricing) {
      apiFetch<PublicPricing>("/api/v1/pricing").then((res) => {
        if (res.ok) setPricing(res);
      });
    }
  }, [initialPricing]);

  const stepIndex = steps.indexOf(step);
  const stepNumber = new Intl.NumberFormat(locale);

  function toggleConcern(c: Concern) {
    setConcerns((prev) => (prev.includes(c) ? prev.filter((x) => x !== c) : [...prev, c]));
  }

  function submit() {
    setError(false);
    startTransition(async () => {
      if (needsAccount) {
        const signUp = await apiFetch("/api/v1/auth/sign-up", {
          method: "POST",
          json: { name: name.trim(), email: email.trim(), password, role: "client", locale, consents },
        });
        if (!signUp.ok) {
          setError(
            signUp.error === "email_taken"
              ? "accountExists"
              : signUp.error === "weak_password"
                ? "weakPassword"
                : "generic",
          );
          return;
        }
      }
      if (!needsAccount) {
        const given = await apiFetch("/api/v1/me/consents", {
          method: "POST",
          json: { kind: "health_data", granted: true },
        });
        if (!given.ok) {
          setError("generic");
          return;
        }
      }
      const result = await apiFetch<{ crisisFlagged: boolean }>("/api/v1/me/intake", {
        method: "PUT",
        json: {
          concerns,
          preferredDialect: dialect,
          budgetTier: budget,
          timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
          preferredLocale: locale,
          note: note.trim() || undefined,
        },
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
      // Next step of the funnel: the free intro session, which they claim or
      // skip before seeing their matches.
      router.push("/onboarding/intro");
    });
  }

  if (crisisFlagged) {
    return (
      <div className="w-full">
        <div
          role="alert"
          className="rounded-card border border-red-300 bg-red-50 p-5 text-sm text-red-900"
        >
          <p className="font-semibold">{t("crisisDetectedTitle")}</p>
          <p className="mt-2">{t("crisisDetectedBody")}</p>
        </div>
        <CrisisNotice className="mt-6" />
        <button
          type="button"
          onClick={() => router.push("/onboarding/intro")}
          className="btn btn-outline mt-8 px-8 py-3 text-sm"
        >
          {t("crisisContinue")}
        </button>
      </div>
    );
  }

  return (
    <div className="w-full">
      <div className="flex items-center justify-between gap-4">
        <span className="eyebrow">
          {t("stepLabel", {
            current: stepNumber.format(stepIndex + 1),
            total: stepNumber.format(steps.length),
          })}
        </span>
      </div>

      {/* Segmented rule, one segment per step — the landing page's hairlines
          in a progress indicator rather than a filled bar */}
      <div
        className="mt-4 flex gap-1.5"
        role="progressbar"
        aria-valuemin={1}
        aria-valuemax={steps.length}
        aria-valuenow={stepIndex + 1}
        aria-label={t("progressLabel")}
      >
        {steps.map((s, i) => (
          <span
            key={s}
            className={`h-1 flex-1 rounded-full transition-colors duration-500 ${
              i <= stepIndex ? "bg-brand" : "bg-brand-tint"
            }`}
          />
        ))}
      </div>

      <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={step}
          initial={reduce ? false : { opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          exit={reduce ? { opacity: 1 } : { opacity: 0, y: -6 }}
          transition={{ duration: 0.28, ease: [0.16, 1, 0.3, 1] }}
        >
          <h2 className="display mt-8 text-3xl text-balance">{t(`steps.${step}.title`)}</h2>
          <p className="mt-3 leading-relaxed text-mist">{t(`steps.${step}.body`)}</p>

          <div className="mt-8">
            {step === "concerns" && (
              <div
                className="grid gap-2.5 sm:grid-cols-2"
                role="group"
                aria-label={t("steps.concerns.title")}
              >
                {CONCERNS.map((c) => {
                  const on = concerns.includes(c);
                  return (
                    <button
                      key={c}
                      type="button"
                      aria-pressed={on}
                      onClick={() => toggleConcern(c)}
                      className={`${OPTION_BASE} items-center ${on ? OPTION_ON : OPTION_OFF}`}
                    >
                      <Marker on={on} />
                      <span className={`text-sm font-medium ${on ? "text-ink" : "text-mist"}`}>
                        {t(`concerns.${c}`)}
                      </span>
                    </button>
                  );
                })}
              </div>
            )}

            {step === "dialect" && (
              <div className="grid gap-2.5" role="radiogroup" aria-label={t("steps.dialect.title")}>
                {DIALECTS.map((d) => {
                  const on = dialect === d;
                  return (
                    <button
                      key={d}
                      type="button"
                      role="radio"
                      aria-checked={on}
                      onClick={() => setDialect(d)}
                      className={`${OPTION_BASE} items-center ${on ? OPTION_ON : OPTION_OFF}`}
                    >
                      <Marker on={on} round />
                      <span className={`text-sm font-medium ${on ? "text-ink" : "text-mist"}`}>
                        {t(`dialects.${d}`)}
                      </span>
                    </button>
                  );
                })}
              </div>
            )}

            {step === "budget" && (
              <div className="grid gap-2.5" role="radiogroup" aria-label={t("steps.budget.title")}>
                {BUDGET_TIERS.map((b) => {
                  const on = budget === b;
                  let detail = t(`budget.${b}.detail`);
                  if (pricing && pricing.tierMaxPrices && pricing.tierMaxPrices[b]) {
                    const formatted = new Intl.NumberFormat(locale, {
                      style: "currency",
                      currency: pricing.currency || "USD",
                      maximumFractionDigits: 0,
                    }).format(pricing.tierMaxPrices[b] / 100);
                    detail =
                      locale === "fa"
                        ? b === "sliding"
                          ? `بر اساس درآمد، تا ${formatted} برای هر جلسه`
                          : `تا ${formatted} برای هر جلسه`
                        : b === "sliding"
                        ? `Income-based, up to ${formatted} per session`
                        : `Up to ${formatted} per session`;
                  }
                  return (
                    <button
                      key={b}
                      type="button"
                      role="radio"
                      aria-checked={on}
                      onClick={() => setBudget(b)}
                      className={`${OPTION_BASE} ${on ? OPTION_ON : OPTION_OFF}`}
                    >
                      <Marker on={on} round />
                      <span>
                        <span className="block text-sm font-semibold text-ink">
                          {t(`budget.${b}.label`)}
                        </span>
                        <span className="mt-1 block text-sm text-mist">
                          {detail}
                        </span>
                      </span>
                    </button>
                  );
                })}
              </div>
            )}

            {step === "note" && (
              <div className="space-y-5">
                <textarea
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                  rows={6}
                  maxLength={2000}
                  placeholder={t("steps.note.placeholder")}
                  aria-label={t("steps.note.title")}
                  className="w-full rounded-card border border-line bg-canvas p-4 text-sm leading-relaxed outline-none transition-colors focus:border-brand"
                />
                {!needsAccount && <ConsentChecks kinds={neededConsents} value={consents} onChange={setConsents} />}
              </div>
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
                    className={FIELD}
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
                    className={FIELD}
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
                    className={FIELD}
                  />
                </label>
                <ConsentChecks kinds={neededConsents} value={consents} onChange={setConsents} />
              </form>
            )}
          </div>
        </motion.div>
      </AnimatePresence>

      {error && (
        <p role="alert" className="mt-4 text-sm font-medium text-red-700 dark:text-red-400">
          {error === "accountExists" ? (
            <>
              {t("accountExists")}{" "}
              <Link href="/sign-in" className="font-semibold underline">
                {t("signInInstead")}
              </Link>
            </>
          ) : error === "weakPassword" ? (
            tAuth("weakPassword")
          ) : (
            t("genericError")
          )}
        </p>
      )}

      <div className="mt-10 flex items-center justify-between gap-3 border-t border-line pt-6">
        <button
          type="button"
          onClick={() => setStep(steps[stepIndex - 1])}
          disabled={stepIndex === 0 || pending}
          className="btn btn-outline px-6 py-3 text-sm disabled:invisible"
        >
          {t("back")}
        </button>
        {stepIndex < steps.length - 1 ? (
          <button
            type="button"
            onClick={() => setStep(steps[stepIndex + 1])}
            disabled={step === "concerns" && concerns.length === 0}
            className="btn btn-primary px-8 py-3 text-sm disabled:pointer-events-none disabled:opacity-50 disabled:shadow-none"
          >
            {t("next")}
          </button>
        ) : (
          <button
            type="button"
            onClick={submit}
            disabled={
              pending ||
              !consentsGiven ||
              (step === "account" && (!name.trim() || !email.trim() || password.length < 8))
            }
            className="btn btn-primary px-8 py-3 text-sm disabled:pointer-events-none disabled:opacity-50 disabled:shadow-none"
          >
            {step === "account" ? t("createAccount") : t("findMatches")}
          </button>
        )}
      </div>

      <CrisisNotice className="mt-8" />
    </div>
  );
}
