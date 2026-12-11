import { dateFormatter } from "@/lib/dates";
import { useTranslations, useLocale } from "next-intl";
import type { MoodPoint } from "../types";

/**
 * Simple 30-day mood trend as an accessible bar strip. Server component —
 * pure rendering of already-decrypted points, oldest first.
 */
export function MoodTrend({ moods }: { moods: MoodPoint[] }) {
  const t = useTranslations("Progress");
  const locale = useLocale();

  if (moods.length === 0) {
    return <p className="text-sm text-mist">{t("noMoods")}</p>;
  }

  const points = [...moods].reverse();
  const fmt = dateFormatter(locale, { month: "short", day: "numeric" });

  return (
    <div>
      <div className="flex h-24 items-end gap-1" role="img" aria-label={t("trendAria")}>
        {points.map((p) => (
          <div
            key={p.id}
            title={`${fmt.format(new Date(p.createdAt))} — ${p.score}/5`}
            className="w-3 rounded-t bg-brand"
            style={{ height: `${p.score * 20}%`, opacity: 0.4 + p.score * 0.12 }}
          />
        ))}
      </div>
      <ul className="mt-4 space-y-2">
        {moods.slice(0, 5).map((p) => (
          <li key={p.id} className="flex items-baseline gap-3 text-sm">
            <span className="shrink-0 font-semibold">{p.score}/5</span>
            <span className="shrink-0 text-mist">{fmt.format(new Date(p.createdAt))}</span>
            {p.note && <span className="truncate text-mist">{p.note}</span>}
          </li>
        ))}
      </ul>
    </div>
  );
}
