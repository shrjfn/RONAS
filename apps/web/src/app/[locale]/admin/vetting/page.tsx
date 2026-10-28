import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { redirect } from "@/i18n/navigation";
import type { AdminTherapist } from "@/features/vetting/types";
import { VettingControls } from "@/features/vetting/components/vetting-controls";

export default async function AdminVettingPage() {
  const locale = await getLocale();
  const res = await apiFetch<{ therapists: AdminTherapist[] }>("/api/v1/admin/therapists");
  if (!res.ok) {
    redirect({ href: "/dashboard", locale });
    return null;
  }
  const therapists = res.therapists;

  const t = await getTranslations("Admin");

  return (
    <section>
      <h1 className="display text-3xl font-semibold">{t("heading")}</h1>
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
  );
}
