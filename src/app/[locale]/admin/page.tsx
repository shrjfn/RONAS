import { headers } from "next/headers";
import { eq } from "drizzle-orm";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { db } from "@/db";
import { therapistProfiles, user } from "@/db/schema";
import { VettingControls } from "@/features/vetting/components/vetting-controls";

export default async function AdminPage() {
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "admin") {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  const therapists = await db
    .select({
      id: therapistProfiles.id,
      name: user.name,
      email: user.email,
      headline: therapistProfiles.headline,
      licenseCountry: therapistProfiles.licenseCountry,
      licenseRegion: therapistProfiles.licenseRegion,
      licenseNumber: therapistProfiles.licenseNumber,
      vettingStatus: therapistProfiles.vettingStatus,
      vettingCredentials: therapistProfiles.vettingCredentials,
      vettingCulturalReview: therapistProfiles.vettingCulturalReview,
      vettingTrialSessions: therapistProfiles.vettingTrialSessions,
      payoutsEnabled: therapistProfiles.payoutsEnabled,
    })
    .from(therapistProfiles)
    .innerJoin(user, eq(user.id, therapistProfiles.userId))
    .orderBy(therapistProfiles.createdAt);

  const t = await getTranslations("Admin");

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      <section className="mx-auto w-full max-w-4xl flex-1 px-5 py-14 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-3xl font-semibold">{t("heading")}</h1>
          <div className="flex items-center gap-4">
            <Link href="/messages" className="text-sm font-medium text-brand hover:underline">
              {t("careTeamInbox")}
            </Link>
            <Link href="/dashboard" className="text-sm font-medium text-brand hover:underline">
              {t("backToDashboard")}
            </Link>
          </div>
        </div>
        <p className="mt-3 max-w-prose text-sm text-mist">{t("vettingNote")}</p>
        <ul className="mt-8 grid gap-4">
          {therapists.map((th) => (
            <li key={th.id} className="rounded-2xl bg-surface p-5 ring-1 ring-line">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p className="font-semibold">{th.name}</p>
                  <p className="text-sm text-mist">{th.email}</p>
                  {th.headline && <p className="mt-1 text-sm">{th.headline}</p>}
                  <p className="mt-2 text-sm text-mist" dir="ltr">
                    {t("license")}: {th.licenseCountry ?? "—"}
                    {th.licenseRegion ? ` / ${th.licenseRegion}` : ""} · {th.licenseNumber ?? "—"}
                  </p>
                </div>
                <div className="text-end">
                  <span className="inline-block rounded-full bg-canvas px-3 py-1 text-xs font-semibold">
                    {t(`status.${th.vettingStatus}`)}
                  </span>
                  <p className="mt-2 text-xs text-mist">
                    {th.payoutsEnabled ? t("payoutsReady") : t("payoutsNotReady")}
                  </p>
                </div>
              </div>
              <div className="mt-4">
                <VettingControls
                  therapistId={th.id}
                  steps={{
                    credentials: th.vettingCredentials,
                    culturalReview: th.vettingCulturalReview,
                    trialSessions: th.vettingTrialSessions,
                  }}
                />
              </div>
            </li>
          ))}
        </ul>
        {therapists.length === 0 && <p className="mt-8 text-mist">{t("empty")}</p>}
      </section>
    </main>
  );
}
