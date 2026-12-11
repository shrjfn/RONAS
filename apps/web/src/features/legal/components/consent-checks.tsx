"use client";

import { useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";

export type ConsentKind = "terms" | "age_18" | "health_data";

/**
 * The consent boxes a form must collect before it may submit (audit F-07).
 * Each is unticked by default and each is its own decision: the terms with the
 * privacy notice, the 18+ confirmation, and, for clients, explicit consent to
 * the processing of health information.
 */
export function ConsentChecks({
  kinds,
  value,
  onChange,
}: Readonly<{
  kinds: readonly ConsentKind[];
  value: readonly ConsentKind[];
  onChange: (next: ConsentKind[]) => void;
}>) {
  const t = useTranslations("Legal.consent");
  const link = (href: string) =>
    function ConsentLink(chunks: React.ReactNode) {
      return (
        <Link href={href} target="_blank" className="font-semibold text-brand-deep underline underline-offset-4">
          {chunks}
        </Link>
      );
    };

  function toggle(kind: ConsentKind, checked: boolean) {
    onChange(checked ? [...value.filter((k) => k !== kind), kind] : value.filter((k) => k !== kind));
  }

  return (
    <fieldset className="space-y-3 text-sm">
      <legend className="sr-only">{t("legend")}</legend>
      {kinds.map((kind) => (
        <label key={kind} className="flex items-start gap-3 leading-relaxed">
          <input
            type="checkbox"
            required
            checked={value.includes(kind)}
            onChange={(e) => toggle(kind, e.target.checked)}
            className="mt-1 h-4 w-4 shrink-0 accent-brand"
          />
          <span>
            {kind === "terms"
              ? t.rich("terms", { terms: link("/terms"), privacy: link("/privacy") })
              : kind === "age_18"
                ? t("age")
                : t.rich("healthData", { privacy: link("/privacy") })}
          </span>
        </label>
      ))}
    </fieldset>
  );
}

/** Whether every kind the form needs is ticked. */
export function allGiven(kinds: readonly ConsentKind[], value: readonly ConsentKind[]): boolean {
  return kinds.every((k) => value.includes(k));
}
