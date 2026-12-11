import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { Link } from "@/i18n/navigation";
import type { AdminTherapist } from "@/features/vetting/types";
import { VettingControls } from "@/features/vetting/components/vetting-controls";
import { AdminPageHeader, StatePanel } from "@/features/admin/components/admin-ui";

const VIEWS = ["all", "awaiting", "approved", "rejected"] as const;
type View = (typeof VIEWS)[number];

const STATUS_INK: Record<AdminTherapist["vettingStatus"], string> = {
  pending: "text-warning-ink",
  in_review: "text-warning-ink",
  approved: "text-success-ink",
  rejected: "text-danger-ink",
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

  const header = <AdminPageHeader title={t("heading")} description={t("vettingNote")} />;

  if (!res.ok) {
    return (
      <div className="space-y-8">
        {header}
        <StatePanel tone="error" title={t("vettingErrorTitle")} body={t("vettingErrorBody")}>
          <Link href="/admin/vetting" className="btn btn-outline px-5 py-2 text-sm">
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
                  className={`inline-flex items-center gap-2 rounded-full border px-4 py-1.5 text-sm transition-colors ${
                    active
                      ? "border-brand bg-brand-tint font-semibold text-ink"
                      : "border-line font-medium text-mist hover:border-line-strong hover:text-ink"
                  }`}
                >
                  {t(`vettingViews.${v}`)}
                  <span className="tabular-nums text-xs">{num.format(count)}</span>
                </Link>
              </li>
            );
          })}
        </ul>
      </nav>

      {shown.length === 0 ? (
        <StatePanel title={t(all.length === 0 ? "empty" : "vettingViews.emptyView")} />
      ) : (
        <ul className="grid gap-4">
          {shown.map((th) => (
            <li key={th.id} className="card p-5">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0">
                  <p className="font-semibold">{th.name}</p>
                  <p className="text-sm text-mist" dir="ltr">
                    {th.email}
                  </p>
                  {th.headline && <p className="mt-1 text-sm">{th.headline}</p>}
                  <p className="mt-2 text-sm text-mist">
                    {t("license")}:{" "}
                    <span dir="ltr">
                      {th.licenseCountry ?? "—"}
                      {th.licenseRegion ? ` / ${th.licenseRegion}` : ""} · {th.licenseNumber ?? "—"}
                    </span>
                  </p>
                </div>
                <div className="text-end">
                  <span
                    className={`inline-block rounded-full border border-line bg-canvas px-3 py-1 text-xs font-semibold ${STATUS_INK[th.vettingStatus]}`}
                  >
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
      )}
    </div>
  );
}
