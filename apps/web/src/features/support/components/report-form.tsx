"use client";

import { useId, useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";
import { REPORT_CATEGORIES, type ReportCategory } from "../constants";
import { ConsentNeeded } from "@/features/legal/components/consent-needed";
import { apiFetch } from "@/lib/api";

export type ReportableSession = { id: string; label: string };

/**
 * Files a report from the client panel. Free-text goes through the crisis
 * screen server-side; when it flags, the emergency resources appear right here
 * — the report is still filed either way.
 */
export function ReportForm({ sessions }: { sessions: ReportableSession[] }) {
  const t = useTranslations("Support");
  const tOnboarding = useTranslations("Onboarding");
  const router = useRouter();
  const fieldId = useId();
  const [pending, startTransition] = useTransition();

  const [category, setCategory] = useState<ReportCategory>("technical");
  const [bookingId, setBookingId] = useState("");
  const [subject, setSubject] = useState("");
  const [body, setBody] = useState("");
  const [state, setState] = useState<
    { kind: "idle" } | { kind: "sent"; crisisFlagged: boolean } | { kind: "error"; code: string }
  >({ kind: "idle" });

  const valid = subject.trim().length >= 3 && body.trim().length >= 10;

  const field =
    "mt-1.5 w-full rounded-btn border border-line bg-canvas px-3 py-2.5 text-sm outline-none transition focus:border-brand";
  const label = "text-sm font-medium";

  return (
    <form
      className="space-y-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (!valid) return;
        startTransition(async () => {
          const res = await apiFetch<{ crisisFlagged: boolean }>("/api/v1/reports", {
            method: "POST",
            json: { category, subject, body, bookingId: bookingId || undefined },
          });
          if (res.ok) {
            setState({ kind: "sent", crisisFlagged: res.crisisFlagged });
            setSubject("");
            setBody("");
            setBookingId("");
            router.refresh();
          } else {
            setState({ kind: "error", code: res.error });
          }
        });
      }}
    >
      <div>
        <label className={label} htmlFor={`${fieldId}-category`}>
          {t("categoryLabel")}
        </label>
        <select
          id={`${fieldId}-category`}
          value={category}
          onChange={(e) => setCategory(e.target.value as ReportCategory)}
          className={field}
        >
          {REPORT_CATEGORIES.map((c) => (
            <option key={c} value={c}>
              {t(`categories.${c}`)}
            </option>
          ))}
        </select>
      </div>

      {sessions.length > 0 && (
        <div>
          <label className={label} htmlFor={`${fieldId}-session`}>
            {t("sessionLabel")}
          </label>
          <select
            id={`${fieldId}-session`}
            value={bookingId}
            onChange={(e) => setBookingId(e.target.value)}
            className={field}
          >
            <option value="">{t("sessionNone")}</option>
            {sessions.map((s) => (
              <option key={s.id} value={s.id}>
                {s.label}
              </option>
            ))}
          </select>
        </div>
      )}

      <div>
        <label className={label} htmlFor={`${fieldId}-subject`}>
          {t("subjectLabel")}
        </label>
        <input
          id={`${fieldId}-subject`}
          value={subject}
          maxLength={120}
          onChange={(e) => setSubject(e.target.value)}
          placeholder={t("subjectPlaceholder")}
          className={field}
        />
      </div>

      <div>
        <label className={label} htmlFor={`${fieldId}-body`}>
          {t("bodyLabel")}
        </label>
        <textarea
          id={`${fieldId}-body`}
          value={body}
          rows={6}
          maxLength={4000}
          onChange={(e) => setBody(e.target.value)}
          placeholder={t("bodyPlaceholder")}
          className={`${field} resize-y`}
        />
        <p className="mt-1.5 text-xs text-mist">{t("privacyHint")}</p>
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <button type="submit" disabled={pending || !valid} className="btn btn-primary px-7 py-2.5 text-sm disabled:opacity-50">
          {pending ? t("submitting") : t("submit")}
        </button>
        {state.kind === "sent" && (
          <p role="status" className="text-sm font-medium text-brand-deep">
            {t("sent")}
          </p>
        )}
        {state.kind === "error" && (
          <p role="alert" className="text-sm text-red-700 dark:text-red-400">
            {state.code === "too_many" ? t("errorTooMany") : state.code === "consent_required" ? <ConsentNeeded /> : t("error")}
          </p>
        )}
      </div>

      {state.kind === "sent" && state.crisisFlagged && (
        <div className="rounded-card border border-line bg-brand-wash p-5">
          <h3 className="display text-lg font-semibold">{tOnboarding("crisisDetectedTitle")}</h3>
          <p className="mt-2 text-sm text-mist">{tOnboarding("crisisDetectedBody")}</p>
          <CrisisNotice className="mt-4" />
        </div>
      )}
    </form>
  );
}
