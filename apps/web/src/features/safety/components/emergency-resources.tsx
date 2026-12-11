"use client";

import { useId, useState, useSyncExternalStore } from "react";
import { useLocale, useTranslations } from "next-intl";
import {
  COUNTRY_RESOURCES,
  HELPLINE_DIRECTORY,
  countryForZone,
  resourcesFor,
} from "../crisis-resources";

const noop = () => () => {};
const browserZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

/**
 * The emergency number and crisis lines for the visitor's country, picked
 * from their time zone and changeable by hand. The server render shows the
 * fallback, so nothing depends on a guess that only the browser can make.
 */
export function EmergencyResources({ className = "" }: { className?: string }) {
  const t = useTranslations("Safety.resources");
  const locale = useLocale();
  const selectId = useId();
  const detected = useSyncExternalStore(noop, () => countryForZone(browserZone()) ?? "", () => "");
  const [chosen, setChosen] = useState<string | null>(null);
  const code = chosen ?? detected;
  const resources = resourcesFor(code);
  const names = new Intl.DisplayNames([locale], { type: "region" });

  return (
    <section aria-labelledby={`${selectId}-heading`} className={`rounded-card border border-line bg-surface p-4 text-sm ${className}`}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 id={`${selectId}-heading`} className="font-semibold text-ink">
          {t("heading")}
        </h2>
        <label className="flex items-center gap-2 text-mist">
          <span>{t("countryLabel")}</span>
          <select
            value={code}
            onChange={(e) => setChosen(e.target.value)}
            className="rounded-card border border-line bg-canvas px-2.5 py-1.5 text-ink"
          >
            <option value="">{t("otherCountry")}</option>
            {COUNTRY_RESOURCES.map((c) => (
              <option key={c.code} value={c.code}>
                {names.of(c.code) ?? c.code}
              </option>
            ))}
          </select>
        </label>
      </div>

      {resources ? (
        <ul className="mt-3 space-y-2">
          <li className="flex flex-wrap items-baseline justify-between gap-2">
            <span className="font-medium text-ink">{t("emergency")}</span>
            <a href={`tel:${resources.emergency}`} dir="ltr" className="text-lg font-bold text-danger-ink underline-offset-4 hover:underline">
              {resources.emergency}
            </a>
          </li>
          {resources.lines.map((line) => (
            <li key={line.tel} className="flex flex-wrap items-baseline justify-between gap-2">
              <span>
                <span className="font-medium text-ink" dir="ltr">
                  {line.name}
                </span>
                <span className="block text-xs text-mist">{t(`notes.${line.note}`)}</span>
              </span>
              <a href={`tel:${line.tel}`} dir="ltr" className="font-semibold text-brand-deep underline-offset-4 hover:underline">
                {line.display}
              </a>
            </li>
          ))}
        </ul>
      ) : (
        <p className="mt-3 text-mist">
          {t("fallback")}{" "}
          <a
            href={HELPLINE_DIRECTORY}
            target="_blank"
            rel="noopener noreferrer"
            className="font-semibold text-brand-deep underline underline-offset-4"
          >
            {t("directory")}
          </a>
        </p>
      )}
    </section>
  );
}
