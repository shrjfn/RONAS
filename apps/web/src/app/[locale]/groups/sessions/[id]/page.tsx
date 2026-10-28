import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { getSessionUser } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import type { GroupSession, GroupView } from "@/features/groups/types";
import { VideoCall } from "@/features/booking/components/video-call";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";

/** Multi-party group session room (PRD 4.7). Members + facilitator only. */
export default async function GroupSessionPage({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ group?: string }>;
}) {
  const { id } = await params;
  const { group: groupId } = await searchParams;
  const locale = await getLocale();
  const user = await getSessionUser();
  if (!user) {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  // Members and the facilitator only: the API answers `not_found` to anyone
  // else, and owns the join window (15 minutes either side).
  const tokenRes = await apiFetch<{ token: string | null; roomUrl: string | null }>(
    `/api/v1/group-sessions/${encodeURIComponent(id)}/token`,
    { method: "POST" }
  );
  if (!tokenRes.ok && tokenRes.error !== "outside_window") {
    redirect({ href: "/groups", locale });
    return null;
  }
  const inWindow = tokenRes.ok;
  const token = tokenRes.ok ? tokenRes.token : null;
  const roomUrl = tokenRes.ok ? tokenRes.roomUrl : null;

  // The group the link came from names the page and the way back.
  const detail = groupId
    ? await apiFetch<{ group: GroupView; sessions: GroupSession[] }>(
        `/api/v1/groups/${encodeURIComponent(groupId)}`
      )
    : null;
  const group = detail?.ok ? detail.group : null;

  const t = await getTranslations("Groups");
  const tSessions = await getTranslations("Sessions");
  const isFa = locale === "fa";

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      <section className="mx-auto w-full max-w-4xl flex-1 px-5 py-10 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-2xl font-semibold">
            {group ? (isFa && group.titleFa ? group.titleFa : group.title) : t("heading")}
          </h1>
          <Link
            href={group ? `/groups/${group.id}` : "/groups"}
            className="text-sm font-medium text-brand hover:underline"
          >
            {group ? t("backToGroup") : t("backToGroups")}
          </Link>
        </div>
        <div className="mt-6">
          {!inWindow ? (
            <p className="max-w-prose text-mist">{tSessions("notYet")}</p>
          ) : roomUrl && token ? (
            <VideoCall roomUrl={roomUrl} token={token} />
          ) : (
            <p role="alert" className="max-w-prose text-mist">
              {tSessions("videoUnavailable")}
            </p>
          )}
        </div>
        <CrisisNotice className="mt-10" />
      </section>
    </main>
  );
}
