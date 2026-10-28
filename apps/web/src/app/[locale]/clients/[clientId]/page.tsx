import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { getAccountContext } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import type { Goal, MoodPoint } from "@/features/progress/types";
import { MoodTrend } from "@/features/progress/components/mood-trend";

/**
 * Therapist view of a client's shared progress (PRD 4.6). Access requires
 * the client to have selected this therapist AND enabled sharing; every
 * successful view is audit-logged by the API.
 */
export default async function ClientProgressPage({
  params,
}: {
  params: Promise<{ clientId: string }>;
}) {
  const { clientId } = await params;
  const locale = await getLocale();
  const account = await getAccountContext();
  if (!account || account.user.role !== "therapist") {
    redirect({ href: "/dashboard", locale });
    return null;
  }
  // 2FA is mandatory for therapist accounts (CLAUDE.md).
  if (!account.user.twoFactorEnabled) {
    redirect({ href: "/security", locale });
    return null;
  }
  if (account.role !== "therapist") {
    redirect({ href: "/onboarding/therapist", locale });
    return null;
  }

  // The API checks that this client chose this therapist and turned sharing
  // on, and writes the audit row for the read.
  const shared = await apiFetch<{ clientName: string; moods: MoodPoint[]; goals: Goal[] }>(
    `/api/v1/therapist/clients/${encodeURIComponent(clientId)}/progress`
  );
  if (!shared.ok) {
    redirect({ href: "/clients", locale });
    return null;
  }

  const t = await getTranslations("Progress");

  return (
    <main className="min-h-dvh bg-canvas text-ink">
      <section className="mx-auto w-full max-w-3xl px-5 py-10 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-2xl font-semibold">
            {t("sharedHeading", { name: shared.clientName })}
          </h1>
          <Link href="/clients" className="text-sm font-medium text-brand hover:underline">
            {t("backToClients")}
          </Link>
        </div>

        <div className="mt-8 space-y-6">
          <div className="rounded-2xl border border-line bg-surface p-5">
            <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
              {t("trendHeading")}
            </h2>
            <div className="mt-4">
              <MoodTrend moods={shared.moods} />
            </div>
          </div>

          <div className="rounded-2xl border border-line bg-surface p-5">
            <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
              {t("goalsHeading")}
            </h2>
            {shared.goals.length === 0 ? (
              <p className="mt-3 text-sm text-mist">{t("noGoals")}</p>
            ) : (
              <ul className="mt-3 space-y-2">
                {shared.goals.map((g) => (
                  <li key={g.id} className="flex items-center gap-2 text-sm">
                    <span aria-hidden>{g.status === "done" ? "✓" : "○"}</span>
                    <span className={g.status === "done" ? "text-mist line-through" : ""}>
                      {g.title}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      </section>
    </main>
  );
}
