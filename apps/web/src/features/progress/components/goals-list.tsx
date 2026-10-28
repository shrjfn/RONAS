"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import type { Goal } from "../types";

export function GoalsList({ goals }: { goals: Goal[] }) {
  const t = useTranslations("Progress");
  const router = useRouter();
  const [title, setTitle] = useState("");
  const [pending, startTransition] = useTransition();

  function submit() {
    const value = title.trim();
    if (!value) return;
    startTransition(async () => {
      const res = await apiFetch("/api/v1/progress/goals", { method: "POST", json: { title: value } });
      if (res.ok) {
        setTitle("");
        router.refresh();
      }
    });
  }

  return (
    <div>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
        className="flex gap-2"
      >
        <input
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          maxLength={200}
          placeholder={t("goalPlaceholder")}
          aria-label={t("goalPlaceholder")}
          className="flex-1 rounded-xl border border-line bg-canvas px-3 py-2 text-sm outline-none focus:border-brand"
        />
        <button
          type="submit"
          disabled={pending || !title.trim()}
          className="rounded-full border border-line px-5 py-2 text-sm font-medium transition hover:bg-canvas active:scale-[0.98] disabled:opacity-50"
        >
          {t("addGoal")}
        </button>
      </form>
      {goals.length === 0 ? (
        <p className="mt-4 text-sm text-mist">{t("noGoals")}</p>
      ) : (
        <ul className="mt-4 space-y-2">
          {goals.map((g) => (
            <li key={g.id} className="flex items-center gap-3 text-sm">
              <button
                type="button"
                role="checkbox"
                aria-checked={g.status === "done"}
                aria-label={g.title}
                disabled={pending}
                onClick={() =>
                  startTransition(async () => {
                    await apiFetch(`/api/v1/progress/goals/${encodeURIComponent(g.id)}/toggle`, {
                      method: "POST",
                    });
                    router.refresh();
                  })
                }
                className={`flex h-5 w-5 shrink-0 items-center justify-center rounded-md border transition ${
                  g.status === "done" ? "border-brand bg-brand text-on-brand" : "border-line"
                }`}
              >
                {g.status === "done" ? "✓" : ""}
              </button>
              <span className={g.status === "done" ? "text-mist line-through" : ""}>{g.title}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
