import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { getAccountContext } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import type { GroupView, OpenGroup } from "@/features/groups/types";
import type { Gateways } from "@/features/payments/types";
import { GroupMembershipButton } from "@/features/groups/components/group-membership-button";
import { CreateGroupForm } from "@/features/groups/components/create-group-form";

export default async function GroupsPage() {
  const locale = await getLocale();
  const account = await getAccountContext();
  if (!account) {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  const isTherapist = account.user.role === "therapist";
  const clientProfile = account.role === "client" ? account.profile : null;
  const therapistProfile = account.role === "therapist" ? account.profile : null;
  if (!clientProfile && !therapistProfile) {
    redirect({ href: isTherapist ? "/onboarding/therapist" : "/onboarding", locale });
    return null;
  }

  const listing = await apiFetch<{ open: OpenGroup[]; facilitated?: GroupView[] }>("/api/v1/groups");
  const groups = listing.ok ? listing.open : [];
  const facilitated = listing.ok ? (listing.facilitated ?? []) : [];
  // A client joining a paid group picks how to pay from the enabled gateways.
  const gatewaysRes = clientProfile ? await apiFetch<Gateways>("/api/v1/billing/gateways") : null;
  const gateways = gatewaysRes?.ok ? gatewaysRes : undefined;
  const t = await getTranslations("Groups");
  const isFa = locale === "fa";
  const tz = (clientProfile ?? therapistProfile)!.timezone;
  const fmt = dateFormatter(locale, {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: tz,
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
        <p className="mt-2 max-w-prose text-sm text-mist">{t("intro")}</p>

        {isTherapist && therapistProfile?.vettingStatus === "approved" && (
          <div className="mt-6">
            <CreateGroupForm />
          </div>
        )}

        {isTherapist && facilitated.length > 0 && (
          <div className="mt-8">
            <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
              {t("facilitatedHeading")}
            </h2>
            <ul className="mt-3 space-y-2">
              {facilitated.map((g) => (
                <li key={g.id}>
                  <Link
                    href={`/groups/${g.id}`}
                    className="text-sm font-medium text-brand hover:underline"
                  >
                    {isFa && g.titleFa ? g.titleFa : g.title}
                  </Link>
                </li>
              ))}
            </ul>
          </div>
        )}

        {groups.length === 0 ? (
          <p className="mt-10 text-mist">{t("noGroups")}</p>
        ) : (
          <ul className="mt-8 space-y-4">
            {groups.map((g) => (
              <li key={g.id} className="rounded-2xl border border-line bg-surface p-5">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <p className="text-xs font-semibold uppercase tracking-wide text-brand">
                      {t(`track_${g.track}`)}
                    </p>
                    <Link href={`/groups/${g.id}`} className="mt-1 block font-semibold hover:underline">
                      {isFa && g.titleFa ? g.titleFa : g.title}
                    </Link>
                    <p className="mt-1 text-sm text-mist">
                      {t("facilitatedBy", {
                        name: isFa && g.facilitatorNameFa ? g.facilitatorNameFa : g.facilitatorName,
                      })}
                    </p>
                    {(isFa && g.descriptionFa ? g.descriptionFa : g.description) && (
                      <p className="mt-2 max-w-prose text-sm">
                        {isFa && g.descriptionFa ? g.descriptionFa : g.description}
                      </p>
                    )}
                    <p className="mt-2 text-xs text-mist">
                      {t("members", { count: g.memberCount, capacity: g.capacity })}
                      {" · "}
                      {g.priceCents === 0
                        ? t("free")
                        : t("enrollmentFee", {
                            price: new Intl.NumberFormat(locale, {
                              style: "currency",
                              currency: g.currency,
                              maximumFractionDigits: g.priceCents % 100 === 0 ? 0 : 2,
                            }).format(g.priceCents / 100),
                          })}
                      {g.curriculum.length > 0 && <> · {t("weeksCount", { count: g.curriculum.length })}</>}
                      {g.nextSessionAt && <> · {t("nextSession", { when: fmt.format(new Date(g.nextSessionAt)) })}</>}
                    </p>
                  </div>
                  {clientProfile && (
                    <GroupMembershipButton
                      groupId={g.id}
                      isMember={g.isMember}
                      isFull={g.memberCount >= g.capacity}
                      priced={g.priceCents > 0}
                      gateways={gateways}
                    />
                  )}
                </div>
              </li>
            ))}
          </ul>
        )}
      </section>
    </main>
  );
}
