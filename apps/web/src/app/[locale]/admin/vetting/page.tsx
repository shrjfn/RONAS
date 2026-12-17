import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { Link } from "@/i18n/navigation";
import type { AdminTherapist } from "@/features/vetting/types";
import { VettingControls } from "@/features/vetting/components/vetting-controls";
import { AdminPageHeader, ArrowLink, StatePanel, StatusPill, type Tone } from "@/features/admin/components/admin-ui";

const VIEWS = ["all", "awaiting", "approved", "rejected"] as const;
type View = (typeof VIEWS)[number];

const STATUS_TONE: Record<AdminTherapist["vettingStatus"], Tone> = {
  pending: "warning",
  in_review: "info",
  approved: "success",
  rejected: "danger",
};

function inView(view: View, status: AdminTherapist["vettingStatus"]): boolean {
  switch (view) {
    case "awaiting":
      return status === "pending" || status === "in_review";
    case "approved":
    case "rejected":
      return status === view;
    default:
      return true;
  }
}

/**
 * The therapist roster and the vetting queue. Approval is deterministic code
 * in the API (three ordered steps); this page only records each outcome.
 * `?view=` narrows the list so the open decisions are one click away.
 */
export default async function AdminVettingPage({
  searchParams,
}: {
  searchParams: Promise<{ view?: string }>;
}) {
  const { view: rawView } = await searchParams;
  const view: View = VIEWS.find((v) => v === rawView) ?? "all";

  const locale = await getLocale();
  const t = await getTranslations("Admin");
  const num = new Intl.NumberFormat(locale);
  // The queue is the whole roster, oldest first, with only the vetting fields.
  // The paginated /admin/therapists list stops at 25 and carries more fields.
  const res = await apiFetch<{ therapists: AdminTherapist[] }>("/api/v1/admin/therapists/queue");

  const header = (
    <AdminPageHeader
      eyebrow={t("vettingViews.eyebrow")}
      title={t("heading")}
      description={t("vettingNote")}
      actions={<ArrowLink href="/admin/therapists/status">{t("therapists.statusPipeline")}</ArrowLink>}
    />
  );

  if (!res.ok) {
    return (
      <div className="space-y-8">
        {header}
        <StatePanel tone="error" title={t("vettingErrorTitle")} body={t("vettingErrorBody")}>
          <Link href="/admin/vetting" className="btn btn-secondary inline-flex min-h-11 items-center px-5 text-sm">
            {t("retry")}
          </Link>
        </StatePanel>
      </div>
    );
  }

  const all = res.therapists;
  const shown = all.filter((th) => inView(view, th.vettingStatus));

  return (
    <div className="space-y-8">
      {header}

      <nav aria-label={t("vettingViews.label")}>
        <ul className="flex flex-wrap gap-2">
          {VIEWS.map((v) => {
            const count = all.filter((th) => inView(v, th.vettingStatus)).length;
            const active = v === view;
            return (
              <li key={v}>
                <Link
                  href={v === "all" ? "/admin/vetting" : `/admin/vetting?view=${v}`}
                  aria-current={active ? "page" : undefined}
                  className={`inline-flex min-h-11 items-center gap-2 rounded-full border px-4 text-sm font-semibold transition-colors ${
                    active ? "border-brand bg-brand-tint text-ink" : "border-line bg-surface text-mist hover:text-ink"
                  }`}
                >
                  {t(`vettingViews.${v}`)}
                  <span
                    className={`rounded-full px-2 py-0.5 text-xs tabular-nums ${
                      active ? "bg-surface text-ink" : "bg-canvas text-mist"
                    }`}
                  >
                    {num.format(count)}
                  </span>
                </Link>
              </li>
            );
          })}
        </ul>
      </nav>

      {shown.length === 0 ? (
        <StatePanel title={t(all.length === 0 ? "empty" : "vettingViews.emptyView")} />
      ) : (
        <ul className="grid gap-4" aria-label={t(`vettingViews.${view}`)}>
          {shown.map((th) => (
            <li key={th.id} className="card p-5 sm:p-6">
              <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
                <div className="min-w-0">
                  <p className="font-semibold text-ink">{th.name}</p>
                  <p className="text-sm text-mist" dir="ltr">
                    {th.email}
                  </p>
                  {th.headline && <p className="mt-1 text-sm text-ink">{th.headline}</p>}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <StatusPill tone={STATUS_TONE[th.vettingStatus]}>{t(`status.${th.vettingStatus}`)}</StatusPill>
                  <StatusPill tone={th.payoutsEnabled ? "success" : "neutral"} dot={false}>
                    {th.payoutsEnabled ? t("payoutsReady") : t("payoutsNotReady")}
                  </StatusPill>
                </div>
              </div>
              <p className="mt-3 text-sm text-mist">
                <span className="font-semibold text-ink">{t("license")}</span>{" "}
                <span dir="ltr">
                  {th.licenseCountry ?? "—"}
                  {th.licenseRegion ? ` / ${th.licenseRegion}` : ""} · {th.licenseNumber ?? "—"}
                </span>
              </p>
              <div className="mt-5 border-t border-line pt-4">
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
      )}
    </div>
  );
}
