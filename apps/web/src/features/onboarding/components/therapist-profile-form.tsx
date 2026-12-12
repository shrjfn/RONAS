"use client";

import { useEffect, useRef, useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { Link, useRouter } from "@/i18n/navigation";
import { ConsentChecks, allGiven, type ConsentKind } from "@/features/legal/components/consent-checks";

const THERAPIST_CONSENTS: readonly ConsentKind[] = ["terms", "age_18"];
import {
  APPROACHES,
  CONCERNS,
  DIALECTS,
  MAX_APPROACHES,
  type Approach,
  type Concern,
  type Dialect,
} from "../constants";
import { CountrySelect } from "./country-select";

/**
 * Therapist routes need two-step verification, so a brand-new applicant can
 * only save the practice profile once TOTP is on. When the save is refused for
 * that reason the answers wait here, in this tab's sessionStorage, while the
 * applicant is sent to set up verification, and are put back on return. This
 * is the profile draft only: no password, no token.
 */
const DRAFT_KEY = "ronas.therapistProfileDraft";

type ProfileDraft = {
  headline: string;
  bio: string;
  nameFa?: string;
  headlineFa?: string;
  bioFa?: string;
  specialties: Concern[];
  dialects: Dialect[];
  approaches?: Approach[];
  licenseCountry: string;
  licenseRegion?: string;
  licenseNumber: string;
  timezone: string;
};

/**
 * `needsAccount` is the anonymous applicant arriving from "apply as a
 * therapist": they fill in the profile first and the account is created on
 * submit, mirroring how clients answer the intake before signing up.
 */
export function TherapistProfileForm({
  needsAccount = false,
  sessionPrice = null,
}: Readonly<{
  needsAccount?: boolean;
  /** The platform's session price, shown instead of asking for one (F-40). */
  sessionPrice?: { cents: number; currency: string } | null;
}>) {
  const t = useTranslations("Onboarding");
  const tAuth = useTranslations("Auth");
  const locale = useLocale();
  const [consents, setConsents] = useState<ConsentKind[]>([]);
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [specialties, setSpecialties] = useState<Concern[]>([]);
  const [dialects, setDialects] = useState<Dialect[]>(["farsi"]);
  const [approaches, setApproaches] = useState<Approach[]>([]);
  const [error, setError] = useState<"generic" | "accountExists" | "weakPassword" | false>(false);
  const formRef = useRef<HTMLFormElement>(null);

  // Put back answers saved while the applicant set up two-step verification.
  useEffect(() => {
    const raw = sessionStorage.getItem(DRAFT_KEY);
    if (!raw || !formRef.current) return;
    sessionStorage.removeItem(DRAFT_KEY);
    try {
      const draft = JSON.parse(raw) as ProfileDraft;
      const fields: Record<string, string | undefined> = {
        headline: draft.headline,
        bio: draft.bio,
        nameFa: draft.nameFa,
        headlineFa: draft.headlineFa,
        bioFa: draft.bioFa,
        licenseCountry: draft.licenseCountry,
        licenseRegion: draft.licenseRegion,
        licenseNumber: draft.licenseNumber,
      };
      for (const [name, value] of Object.entries(fields)) {
        const el = formRef.current.elements.namedItem(name);
        if (el && "value" in el && value !== undefined) el.value = value;
      }
      // eslint-disable-next-line react-hooks/set-state-in-effect -- restoring a saved draft once on mount
      setSpecialties(draft.specialties);
      setDialects(draft.dialects);
      setApproaches((draft.approaches ?? []).filter((a) => APPROACHES.includes(a)));
    } catch {
      // an unreadable draft is dropped; the form starts empty
    }
  }, []);

  function toggle<T>(list: T[], setList: (v: T[]) => void, item: T) {
    setList(list.includes(item) ? list.filter((x) => x !== item) : [...list, item]);
  }

  function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(false);
    const form = new FormData(e.currentTarget);
    const profile: ProfileDraft = {
      headline: String(form.get("headline")),
      bio: String(form.get("bio")),
      nameFa: String(form.get("nameFa") || "") || undefined,
      headlineFa: String(form.get("headlineFa") || "") || undefined,
      bioFa: String(form.get("bioFa") || "") || undefined,
      specialties,
      dialects,
      approaches,
      licenseCountry: String(form.get("licenseCountry")),
      licenseRegion: String(form.get("licenseRegion") || "") || undefined,
      licenseNumber: String(form.get("licenseNumber")),
      timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    };
    startTransition(async () => {
      if (needsAccount) {
        const signUp = await apiFetch("/api/v1/auth/sign-up", {
          method: "POST",
          json: {
            name: String(form.get("name")).trim(),
            email: String(form.get("email")).trim(),
            password: String(form.get("password")),
            role: "therapist",
            locale,
            consents,
          },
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
      const result = await apiFetch("/api/v1/me/therapist-profile", {
        method: "PUT",
        json: profile,
      });
      if (result.ok) {
        router.push("/dashboard");
        router.refresh();
      } else if (result.error === "unauthorized") {
        // Signed in, but two-step verification is not on yet: set it up first,
        // then this form comes back with the answers filled in.
        sessionStorage.setItem(DRAFT_KEY, JSON.stringify(profile));
        router.push("/security");
        router.refresh();
      } else {
        setError("generic");
      }
    });
  }

  // Same field and chip language as the client intake, so a therapist and a
  // client are demonstrably filling in forms on the same site.
  const inputClass =
    "mt-1.5 w-full rounded-btn border border-line bg-canvas px-3.5 py-2.5 text-ink outline-none transition-colors focus:border-brand";

  return (
    <form ref={formRef} onSubmit={handleSubmit} className="w-full space-y-5">
      <div>
        {/* The rail beside this card already carries "join our network" as its
            eyebrow — repeating it here reads as a stutter, so the card opens on
            its own title. */}
        <h2 className="display text-3xl text-balance">{t("therapist.title")}</h2>
        <p className="mt-3 leading-relaxed text-mist">{t("therapist.body")}</p>
      </div>

      <label className="block text-sm">
        <span className="font-medium">{t("therapist.headline")}</span>
        <input name="headline" required maxLength={120} className={inputClass} />
      </label>

      <label className="block text-sm">
        <span className="font-medium">{t("therapist.bio")}</span>
        <textarea name="bio" required maxLength={2000} rows={5} className={inputClass} />
      </label>

      <label className="block text-sm">
        <span className="font-medium">{t("therapist.nameFa")}</span>
        <input name="nameFa" maxLength={120} dir="rtl" lang="fa" className={inputClass} />
      </label>

      <label className="block text-sm">
        <span className="font-medium">{t("therapist.headlineFa")}</span>
        <input name="headlineFa" maxLength={120} dir="rtl" lang="fa" className={inputClass} />
      </label>

      <label className="block text-sm">
        <span className="font-medium">{t("therapist.bioFa")}</span>
        <textarea name="bioFa" maxLength={2000} rows={5} dir="rtl" lang="fa" className={inputClass} />
      </label>

      <fieldset>
        <legend className="text-sm font-medium">{t("therapist.specialties")}</legend>
        <div className="mt-2 flex flex-wrap gap-2">
          {CONCERNS.map((c) => (
            <button
              key={c}
              type="button"
              aria-pressed={specialties.includes(c)}
              onClick={() => toggle(specialties, setSpecialties, c)}
              className={`rounded-full border px-4 py-1.5 text-sm transition active:scale-[0.98] ${
                specialties.includes(c)
                  ? "border-brand bg-brand-wash font-medium text-ink"
                  : "border-line text-mist hover:border-line-strong hover:bg-canvas"
              }`}
            >
              {t(`concerns.${c}`)}
            </button>
          ))}
        </div>
      </fieldset>

      <fieldset>
        <legend className="text-sm font-medium">{t("therapist.dialects")}</legend>
        <div className="mt-2 flex flex-wrap gap-2">
          {DIALECTS.map((d) => (
            <button
              key={d}
              type="button"
              aria-pressed={dialects.includes(d)}
              onClick={() => toggle(dialects, setDialects, d)}
              className={`rounded-full border px-4 py-1.5 text-sm transition active:scale-[0.98] ${
                dialects.includes(d)
                  ? "border-brand bg-brand-wash font-medium text-ink"
                  : "border-line text-mist hover:border-line-strong hover:bg-canvas"
              }`}
            >
              {t(`dialects.${d}`)}
            </button>
          ))}
        </div>
      </fieldset>

      <fieldset>
        <legend className="text-sm font-medium">{t("therapist.approaches")}</legend>
        <p className="mt-1 text-xs text-mist">
          {t("therapist.approachesHint", { max: MAX_APPROACHES })}
        </p>
        <div className="mt-2 flex flex-wrap gap-2">
          {APPROACHES.map((a) => {
            const on = approaches.includes(a);
            const full = !on && approaches.length >= MAX_APPROACHES;
            return (
              <button
                key={a}
                type="button"
                aria-pressed={on}
                disabled={full}
                title={t(`approaches.${a}.detail`)}
                onClick={() => toggle(approaches, setApproaches, a)}
                className={`rounded-full border px-4 py-1.5 text-sm transition active:scale-[0.98] disabled:opacity-40 ${
                  on
                    ? "border-brand bg-brand-wash font-medium text-ink"
                    : "border-line text-mist hover:border-line-strong hover:bg-canvas"
                }`}
              >
                {t(`approaches.${a}.label`)}
              </button>
            );
          })}
        </div>
      </fieldset>

      <div className="grid gap-4 sm:grid-cols-3">
        <label className="block text-sm">
          <span className="font-medium">{t("therapist.licenseCountry")}</span>
          <CountrySelect name="licenseCountry" required placeholder={t("therapist.chooseCountry")} className={inputClass} />
        </label>
        <label className="block text-sm">
          <span className="font-medium">{t("therapist.licenseRegion")}</span>
          <input name="licenseRegion" dir="ltr" className={inputClass} />
        </label>
        <label className="block text-sm">
          <span className="font-medium">{t("therapist.licenseNumber")}</span>
          <input name="licenseNumber" required dir="ltr" className={inputClass} />
        </label>
      </div>

      <div className="rounded-card border border-line bg-brand-wash/40 p-4 text-sm">
        <p className="font-medium">{t("therapist.price")}</p>
        <p className="mt-1 text-mist">
          {sessionPrice
            ? t("therapist.priceSet", {
                price: new Intl.NumberFormat(locale, {
                  style: "currency",
                  currency: sessionPrice.currency,
                  maximumFractionDigits: sessionPrice.cents % 100 === 0 ? 0 : 2,
                }).format(sessionPrice.cents / 100),
              })
            : t("therapist.priceSetNoAmount")}
        </p>
      </div>

      {needsAccount && (
        <fieldset className="space-y-4 border-t border-line pt-6">
          <legend className="sr-only">{t("therapist.accountHeading")}</legend>
          <div>
            <h3 className="text-sm font-semibold text-ink">{t("therapist.accountHeading")}</h3>
            <p className="mt-1.5 text-sm leading-relaxed text-mist">
              {t("therapist.accountBody")}
            </p>
          </div>
          <label className="block text-sm">
            <span className="font-medium">{tAuth("name")}</span>
            <input name="name" required autoComplete="name" className={inputClass} />
          </label>
          <label className="block text-sm">
            <span className="font-medium">{tAuth("email")}</span>
            <input
              name="email"
              type="email"
              required
              dir="ltr"
              autoComplete="email"
              className={inputClass}
            />
          </label>
          <label className="block text-sm">
            <span className="font-medium">{tAuth("password")}</span>
            <input
              name="password"
              type="password"
              required
              minLength={8}
              dir="ltr"
              autoComplete="new-password"
              className={inputClass}
            />
          </label>
          <ConsentChecks kinds={THERAPIST_CONSENTS} value={consents} onChange={setConsents} />
        </fieldset>
      )}

      {error && (
        <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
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

      <button
        type="submit"
        disabled={
          pending ||
          specialties.length === 0 ||
          dialects.length === 0 ||
          (needsAccount && !allGiven(THERAPIST_CONSENTS, consents))
        }
        className="btn btn-primary w-full py-3.5 text-sm disabled:pointer-events-none disabled:opacity-50 disabled:shadow-none"
      >
        {needsAccount ? t("therapist.createAccount") : t("therapist.submit")}
      </button>
      <p className="text-sm leading-relaxed text-mist">{t("therapist.vettingNote")}</p>
    </form>
  );
}
