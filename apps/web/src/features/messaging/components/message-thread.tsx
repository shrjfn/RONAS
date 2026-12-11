"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { ConsentNeeded } from "@/features/legal/components/consent-needed";
import type { ThreadMessage } from "../types";

/**
 * Shared thread UI for the supportive-guidance channel (PRD 4.8).
 * viewer="client" sends as the client (with crisis detection); viewer
 * "care_team" replies into the given thread.
 */
export function MessageThread({
  messages,
  viewer,
  threadId,
}: {
  messages: ThreadMessage[];
  viewer: "client" | "care_team";
  threadId?: string;
}) {
  const t = useTranslations("Messaging");
  const locale = useLocale();
  const router = useRouter();
  const [body, setBody] = useState("");
  const [crisis, setCrisis] = useState(messages.some((m) => m.crisisFlagged));
  const [error, setError] = useState<false | "consent" | "other">(false);
  const [pending, startTransition] = useTransition();
  const fmt = dateFormatter(locale, { dateStyle: "medium", timeStyle: "short" });

  function submit() {
    const value = body.trim();
    if (!value) return;
    startTransition(async () => {
      setError(false);
      const res =
        viewer === "client"
          ? await apiFetch<{ crisisFlagged: boolean }>("/api/v1/messages", {
              method: "POST",
              json: { body: value },
            })
          : await apiFetch<{ crisisFlagged?: boolean }>(
              `/api/v1/admin/threads/${encodeURIComponent(threadId!)}/replies`,
              { method: "POST", json: { body: value } }
            );
      if (res.ok) {
        setBody("");
        if (res.crisisFlagged) setCrisis(true);
        router.refresh();
      } else {
        setError(res.error === "consent_required" ? "consent" : "other");
      }
    });
  }

  return (
    <div>
      {crisis && (
        <div
          role="alert"
          className="mb-4 rounded-card border border-danger bg-danger-wash p-4 text-sm text-danger-ink"
        >
          {t("crisisBanner")}
        </div>
      )}

      <div className="space-y-3">
        {messages.length === 0 && <p className="text-sm text-mist">{t("noMessages")}</p>}
        {messages.map((m) => {
          const mine =
            (viewer === "client") === (m.senderRole === "client");
          return (
            <div key={m.id} className={`flex ${mine ? "justify-end" : "justify-start"}`}>
              <div
                className={`max-w-[80%] rounded-card px-4 py-2.5 text-sm ${
                  mine ? "bg-brand text-on-brand" : "border border-line bg-surface"
                }`}
              >
                <p className="whitespace-pre-wrap break-words">{m.body}</p>
                <p className={`mt-1 text-xs ${mine ? "text-on-brand/70" : "text-mist"}`}>
                  {m.senderRole === "care_team" ? t("careTeamLabel") : ""} {fmt.format(new Date(m.createdAt))}
                </p>
              </div>
            </div>
          );
        })}
      </div>

      <form
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
        className="mt-6 flex gap-2"
      >
        <textarea
          value={body}
          onChange={(e) => setBody(e.target.value)}
          rows={2}
          maxLength={4000}
          placeholder={t("composerPlaceholder")}
          aria-label={t("composerPlaceholder")}
          className="flex-1 rounded-card border border-line bg-canvas p-3 text-sm outline-none focus:border-brand"
        />
        <button
          type="submit"
          disabled={pending || !body.trim()}
          className="self-end rounded-full bg-brand px-6 py-2 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("send")}
        </button>
      </form>
      {error && (
        <p role="alert" className="mt-2 text-sm font-medium text-danger-ink">
          {error === "consent" ? <ConsentNeeded /> : t("sendError")}
        </p>
      )}
    </div>
  );
}
