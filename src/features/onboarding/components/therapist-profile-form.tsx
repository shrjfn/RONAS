"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { authClient } from "@/lib/auth-client";
import { Link, useRouter } from "@/i18n/navigation";
import { saveTherapistProfile } from "../actions";
import { CONCERNS, DIALECTS, type Concern, type Dialect } from "../constants";

/**
 * `needsAccount` is the anonymous applicant arriving from "apply as a
 * therapist": they fill in the profile first and the account is created on
 * submit, mirroring how clients answer the intake before signing up.
 */
export function TherapistProfileForm({
  needsAccount = false,
}: Readonly<{ needsAccount?: boolean }>) {
  const t = useTranslations("Onboarding");
  const tAuth = useTranslations("Auth");
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [specialties, setSpecialties] = useState<Concern[]>([]);
  const [dialects, setDialects] = useState<Dialect[]>(["farsi"]);
  const [error, setError] = useState<"generic" | "accountExists" | false>(false);

  function toggle<T>(list: T[], setList: (v: T[]) => void, item: T) {
    setList(list.includes(item) ? list.filter((x) => x !== item) : [...list, item]);
  }

  function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(false);
    const form = new FormData(e.currentTarget);
    startTransition(async () => {
      if (needsAccount) {
        const { error: signUpError } = await authClient.signUp.email({
          name: String(form.get("name")).trim(),
          email: String(form.get("email")).trim(),
          password: String(form.get("password")),
          role: "therapist",
        });
        if (signUpError) {
          setError(signUpError.status === 422 ? "accountExists" : "generic");
          return;
        }
      }
      const result = await saveTherapistProfile({
        headline: String(form.get("headline")),
        bio: String(form.get("bio")),
        nameFa: String(form.get("nameFa") || "") || undefined,
        headlineFa: String(form.get("headlineFa") || "") || undefined,
        bioFa: String(form.get("bioFa") || "") || undefined,
        specialties,
        dialects,
        licenseCountry: String(form.get("licenseCountry")),
        licenseRegion: String(form.get("licenseRegion") || "") || undefined,
        licenseNumber: String(form.get("licenseNumber")),
        sessionPriceCents: Math.round(Number(form.get("price")) * 100),
        timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      });
      if (result.ok) {
        router.push("/dashboard");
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
    <form onSubmit={handleSubmit} className="w-full space-y-5">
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

      <div className="grid gap-4 sm:grid-cols-3">
        <label className="block text-sm">
          <span className="font-medium">{t("therapist.licenseCountry")}</span>
          <input name="licenseCountry" required minLength={2} maxLength={2} dir="ltr" placeholder="DE" className={inputClass} />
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

      <label className="block text-sm">
        <span className="font-medium">{t("therapist.price")}</span>
        <input
          name="price"
          type="number"
          required
          min={10}
          max={500}
          step={1}
          dir="ltr"
          className={inputClass}
        />
      </label>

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
          ) : (
            t("genericError")
          )}
        </p>
      )}

      <button
        type="submit"
        disabled={pending || specialties.length === 0 || dialects.length === 0}
        className="btn btn-primary w-full py-3.5 text-sm disabled:pointer-events-none disabled:opacity-50 disabled:shadow-none"
      >
        {needsAccount ? t("therapist.createAccount") : t("therapist.submit")}
      </button>
      <p className="text-sm leading-relaxed text-mist">{t("therapist.vettingNote")}</p>
    </form>
  );
}
