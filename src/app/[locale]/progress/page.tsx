import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { getClientProfile } from "@/features/onboarding/queries";
import { getGoals, getMoodEntries } from "@/features/progress/queries";
import { getBookingHistory } from "@/features/booking/queries";
import { MoodCheckIn } from "@/features/progress/components/mood-check-in";
import { MoodTrend } from "@/features/progress/components/mood-trend";
import { GoalsList } from "@/features/progress/components/goals-list";
import { SharingToggle } from "@/features/progress/components/sharing-toggle";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";

export default async function ProgressPage() {
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  const profile = await getClientProfile(session.user.id);
  if (!profile) {
    redirect({ href: "/onboarding", locale });
    return null;
  }

  const [moods, goals, history] = await Promise.all([
    getMoodEntries(profile.id),
    getGoals(profile.id),
    getBookingHistory(profile.id),
  ]);
  const t = await getTranslations("Progress");
  const fmt = new Intl.DateTimeFormat(locale, {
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
                    <span className="text-mist">{fmt.format(b.startsAt)}</span>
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
