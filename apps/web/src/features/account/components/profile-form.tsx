"use client";

import { useEffect, useId, useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { IconCheck } from "@/components/icons";
import {
  BUDGET_TIERS,
  CONCERNS,
  DIALECTS,
  type BudgetTier,
  type Concern,
  type Dialect,
} from "@/features/onboarding/constants";
import { apiFetch } from "@/lib/api";
import { ConsentNeeded } from "@/features/legal/components/consent-needed";
import type { PublicPricing } from "@/features/admin/types";

export type ProfileFormValues = {
  name: string;
  phone: string;
  concerns: string[];
  preferredDialect: string;
  budgetTier: BudgetTier;
};

/**
 * The client's own record: who they are, and the intake answers that steer
 * matching and pricing. Everything here is sensitive — it is rendered for its
 * owner only and never leaves the form except through the server action.
 */
export function ProfileForm({
  initial,
  initialPricing = null,
}: {
  initial: ProfileFormValues;
  initialPricing?: PublicPricing | null;
}) {
  const t = useTranslations("Account");
  const tOnboarding = useTranslations("Onboarding");
  const locale = useLocale();
  const router = useRouter();
  const fieldId = useId();
  const [pending, startTransition] = useTransition();

  const [name, setName] = useState(initial.name);
  const [phone, setPhone] = useState(initial.phone);
  const [concerns, setConcerns] = useState<Concern[]>(
    CONCERNS.filter((c) => initial.concerns.includes(c))
  );
  const [dialect, setDialect] = useState<Dialect>(
    (DIALECTS.find((d) => d === initial.preferredDialect) ?? "farsi") as Dialect
  );
  const [tier, setTier] = useState<BudgetTier>(initial.budgetTier);
  const [pricing, setPricing] = useState<PublicPricing | null>(initialPricing ?? null);
  const [state, setState] = useState<"idle" | "saved" | "error" | "invalid_phone" | "consent">("idle");

  useEffect(() => {
    if (!initialPricing) {
      apiFetch<PublicPricing>("/api/v1/pricing").then((res) => {
        if (res.ok) setPricing(res);
      });
    }
  }, [initialPricing]);

  const field =
    "mt-1.5 w-full rounded-btn border border-line bg-canvas px-3 py-2.5 text-sm outline-none transition focus:border-brand";

  const toggleConcern = (c: Concern) =>
    setConcerns((prev) => (prev.includes(c) ? prev.filter((x) => x !== c) : [...prev, c]));

  return (
    <form
      className="space-y-8"
      onSubmit={(e) => {
        e.preventDefault();
        if (concerns.length === 0 || name.trim() === "") return;
        startTransition(async () => {
          setState("idle");
          const res = await apiFetch("/api/v1/me/profile", {
            method: "PATCH",
            json: {
              name,
              phone: phone.trim(),
              concerns,
              preferredDialect: dialect,
              budgetTier: tier,
            },
          });
          if (res.ok) {
            setState("saved");
            router.refresh();
          } else {
            // The only field a client can realistically get wrong is the phone;
            // changing concerns needs current health-data consent.
            setState(
              res.error === "invalid" ? "invalid_phone" : res.error === "consent_required" ? "consent" : "error",
            );
          }
        });
      }}
    >
      <div className="grid gap-5 sm:grid-cols-2">
        <div>
          <label className="text-sm font-medium" htmlFor={`${fieldId}-name`}>
            {t("nameLabel")}
          </label>
          <input
            id={`${fieldId}-name`}
            value={name}
            maxLength={80}
            onChange={(e) => setName(e.target.value)}
            className={field}
          />
        </div>
        <div>
          <label className="text-sm font-medium" htmlFor={`${fieldId}-phone`}>
            {t("phoneLabel")}
          </label>
          <input
            id={`${fieldId}-phone`}
            value={phone}
            type="tel"
            dir="ltr"
            inputMode="tel"
            placeholder="+49…"
            onChange={(e) => setPhone(e.target.value)}
            className={`${field} text-start`}
          />
          <p className="mt-1.5 text-xs text-mist">{t("phoneHint")}</p>
        </div>
      </div>

      <fieldset>
        <legend className="text-sm font-medium">{t("concernsLabel")}</legend>
        <p className="mt-1 text-xs text-mist">{t("concernsHint")}</p>
        <div className="mt-3 flex flex-wrap gap-2">
          {CONCERNS.map((c) => {
            const on = concerns.includes(c);
            return (
              <button
                type="button"
                key={c}
                aria-pressed={on}
                onClick={() => toggleConcern(c)}
                className={`flex items-center gap-1.5 rounded-full border px-4 py-2 text-sm transition ${
                  on
                    ? "border-brand bg-brand-tint font-medium text-ink"
                    : "border-line text-mist hover:border-line-strong hover:text-ink"
                }`}
              >
                {on && <IconCheck className="text-brand-deep" />}
                {tOnboarding(`concerns.${c}`)}
              </button>
            );
          })}
        </div>
      </fieldset>

      <div className="grid gap-5 sm:grid-cols-2">
        <div>
          <label className="text-sm font-medium" htmlFor={`${fieldId}-dialect`}>
            {t("dialectLabel")}
          </label>
          <select
            id={`${fieldId}-dialect`}
            value={dialect}
            onChange={(e) => setDialect(e.target.value as Dialect)}
            className={field}
          >
            {DIALECTS.map((d) => (
              <option key={d} value={d}>
                {tOnboarding(`dialects.${d}`)}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label className="text-sm font-medium" htmlFor={`${fieldId}-tier`}>
            {t("budgetLabel")}
          </label>
          <select
            id={`${fieldId}-tier`}
            value={tier}
            onChange={(e) => setTier(e.target.value as BudgetTier)}
            className={field}
          >
            {BUDGET_TIERS.map((b) => {
              let detail = tOnboarding(`budget.${b}.detail`);
              if (pricing && pricing.tierMaxPrices && pricing.tierMaxPrices[b]) {
                const formatted = new Intl.NumberFormat(locale, { style: "currency", currency: pricing.currency || "USD", maximumFractionDigits: 0 }).format(pricing.tierMaxPrices[b] / 100);
                detail = locale === "fa"
                  ? (b === "sliding" ? `بر اساس درآمد، تا ${formatted} برای هر جلسه` : `تا ${formatted} برای هر جلسه`)
                  : (b === "sliding" ? `Income-based, up to ${formatted} per session` : `Up to ${formatted} per session`);
              }
              return (
                <option key={b} value={b}>
                  {tOnboarding(`budget.${b}.label`)} — {detail}
                </option>
              );
            })}
          </select>
          <p className="mt-1.5 text-xs text-mist">{t("budgetHint")}</p>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <button
          type="submit"
          disabled={pending || concerns.length === 0}
          className="btn btn-primary px-7 py-2.5 text-sm disabled:opacity-50"
        >
          {pending ? t("saving") : t("save")}
        </button>
        {state === "saved" && (
          <p role="status" className="text-sm font-medium text-brand-deep">
            {t("saved")}
          </p>
        )}
        {(state === "error" || state === "invalid_phone" || state === "consent") && (
          <p role="alert" className="text-sm text-red-700 dark:text-red-400">
            {state === "consent" ? <ConsentNeeded /> : state === "invalid_phone" ? t("invalidPhone") : t("saveError")}
          </p>
        )}
      </div>
    </form>
  );
}
