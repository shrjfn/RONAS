"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { saveTherapistProfile } from "../actions";
import { CONCERNS, DIALECTS, type Concern, type Dialect } from "../constants";

export function TherapistProfileForm() {
  const t = useTranslations("Onboarding");
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [specialties, setSpecialties] = useState<Concern[]>([]);
  const [dialects, setDialects] = useState<Dialect[]>(["farsi"]);
  const [error, setError] = useState(false);

  function toggle<T>(list: T[], setList: (v: T[]) => void, item: T) {
    setList(list.includes(item) ? list.filter((x) => x !== item) : [...list, item]);
  }

  function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(false);
    const form = new FormData(e.currentTarget);
    startTransition(async () => {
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
        setError(true);
      }
    });
  }

  const inputClass = "mt-1.5 w-full rounded-xl border border-line bg-surface px-3.5 py-2.5";

  return (
    <form onSubmit={handleSubmit} className="w-full max-w-xl space-y-5">
      <div>
        <h1 className="display text-3xl font-semibold">{t("therapist.title")}</h1>
        <p className="mt-3 text-mist">{t("therapist.body")}</p>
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
                  ? "border-brand bg-brand-soft font-medium"
                  : "border-line text-mist hover:bg-surface"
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
                  ? "border-brand bg-brand-soft font-medium"
                  : "border-line text-mist hover:bg-surface"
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

      {error && (
        <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
          {t("genericError")}
        </p>
      )}

      <button
        type="submit"
        disabled={pending || specialties.length === 0 || dialects.length === 0}
        className="w-full rounded-full bg-brand py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
      >
        {t("therapist.submit")}
      </button>
      <p className="text-sm text-mist">{t("therapist.vettingNote")}</p>
    </form>
  );
}
