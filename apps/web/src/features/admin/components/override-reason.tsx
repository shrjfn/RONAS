"use client";

import { useTranslations } from "next-intl";
import { Field, Notice } from "./admin-ui";

/** The API's override limits (audit.OverrideReasonMin/Max). */
export const REASON_MIN = 10;
export const REASON_MAX = 300;

export function reasonValid(reason: string): boolean {
  const n = reason.trim().replace(/\s+/g, " ").length;
  return n >= REASON_MIN && n <= REASON_MAX;
}

/** API refusals of an override, mapped to Admin.override.errors keys. */
export function overrideError(code: string | undefined): string {
  switch (code) {
    case "reason_required":
      return "reason";
    case "no_change":
      return "noChange";
    case "forbidden":
      return "forbidden";
    case "invalid":
      return "invalid";
    case "not_found":
      return "notFound";
    case "too_large":
      return "tooLarge";
    case "unsupported_type":
      return "fileType";
    default:
      return "generic";
  }
}

/**
 * The warning and the required reason every super admin override carries.
 * The reason goes to the audit log, so the help text asks for no client
 * details.
 */
export function OverrideReason({
  id,
  value,
  onChange,
}: {
  id: string;
  value: string;
  onChange: (value: string) => void;
}) {
  const t = useTranslations("Admin.override");
  const n = value.trim().length;
  return (
    <div className="space-y-4">
      <Notice tone="warning" title={t("warningTitle")}>
        {t("warningBody")}
      </Notice>
      <Field id={id} label={t("reason")} help={t("reasonHelp", { min: REASON_MIN, max: REASON_MAX })}>
        <textarea
          id={id}
          required
          rows={3}
          maxLength={REASON_MAX}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          aria-describedby={`${id}-help ${id}-count`}
          className="input"
        />
      </Field>
      <p id={`${id}-count`} className="-mt-2 text-end text-xs text-mist" aria-live="polite">
        {t("reasonCount", { count: n, max: REASON_MAX })}
      </p>
    </div>
  );
}
