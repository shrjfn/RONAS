import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch, withQuery } from "@/lib/api";
import { getAccountContext } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import type { Goal, MoodPoint } from "@/features/progress/types";
import type { HistoryBooking } from "@/features/booking/types";
import { MoodCheckIn } from "@/features/progress/components/mood-check-in";
import { MoodTrend } from "@/features/progress/components/mood-trend";
import { GoalsList } from "@/features/progress/components/goals-list";
import { SharingToggle } from "@/features/progress/components/sharing-toggle";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";

export default async function ProgressPage() {
  const locale = await getLocale();
  const account = await getAccountContext();
  if (!account || account.user.role !== "client") {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  if (account.role !== "client") {
    redirect({ href: "/onboarding", locale });
    return null;
  }
  const profile = account.profile;

  const [progress, historyRes] = await Promise.all([
    apiFetch<{ moods: MoodPoint[]; goals: Goal[] }>("/api/v1/progress"),
    apiFetch<{ bookings: HistoryBooking[] }>(withQuery("/api/v1/bookings", { scope: "history" })),
  ]);
  const moods = progress.ok ? progress.moods : [];
  const goals = progress.ok ? progress.goals : [];
  const history = historyRes.ok ? historyRes.bookings : [];
  const t = await getTranslations("Progress");
  const fmt = dateFormatter(locale, {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: profile.timezone,
  });

  return (
    <main className="min-h-dvh bg-canvas text-ink">
      <section className="mx-auto w-full max-w-3xl px-5 py-10 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-2xl font-semibold">{t("heading")}</h1>
          <Link href="/dashboard" className="text-sm font-medium text-brand hover:underline">
            {t("backToDashboard")}
          </Link>
        </div>

        <div className="mt-8 space-y-6">
          <MoodCheckIn />

          <div className="rounded-2xl border border-line bg-surface p-5">
            <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
              {t("trendHeading")}
            </h2>
            <div className="mt-4">
              <MoodTrend moods={moods} />
            </div>
          </div>

          <div className="rounded-2xl border border-line bg-surface p-5">
            <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
              {t("goalsHeading")}
            </h2>
            <div className="mt-4">
              <GoalsList goals={goals} />
            </div>
          </div>

          <div className="rounded-2xl border border-line bg-surface p-5">
            <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
              {t("historyHeading")}
            </h2>
            {history.length === 0 ? (
              <p className="mt-3 text-sm text-mist">{t("noHistory")}</p>
            ) : (
              <ul className="mt-3 space-y-2">
                {history.map((b) => (
                  <li key={b.id} className="flex flex-wrap justify-between gap-2 text-sm">
                    <span>{b.therapistName}</span>
                    <span className="text-mist">{fmt.format(b.startsAtMs)}</span>
                  </li>
                ))}
              </ul>
            )}
          </div>

          <div className="rounded-2xl border border-line bg-surface p-5">
            <SharingToggle sharing={profile.shareProgressWithTherapist} />
          </div>
        </div>

        <CrisisNotice className="mt-10" />
      </section>
    </main>
  );
}
