import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { getClientProfile, getTherapistProfile } from "@/features/onboarding/queries";
import { getGroup, getGroupSessionById, isGroupMember } from "@/features/groups/queries";
import { VideoCall } from "@/features/booking/components/video-call";
import { createMeetingToken, roomNameFromUrl } from "@/lib/daily";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";

const JOIN_WINDOW_BEFORE_MS = 15 * 60 * 1000;
const JOIN_WINDOW_AFTER_MS = 15 * 60 * 1000;

// Server-side clock read; this page is dynamic (auth headers) so it renders per-request.
function joinWindow(startsAt: Date, durationMin: number) {
  const start = startsAt.getTime();
  const end = start + durationMin * 60_000;
  const now = Date.now();
  return { end, inWindow: now >= start - JOIN_WINDOW_BEFORE_MS && now <= end + JOIN_WINDOW_AFTER_MS };
}

/** Multi-party group session room (PRD 4.7). Members + facilitator only. */
export default async function GroupSessionPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  const groupSession = await getGroupSessionById(id);
  const group = groupSession ? await getGroup(groupSession.groupId) : null;

  let isFacilitator = false;
  let isMember = false;
  if (group) {
    if (session.user.role === "therapist") {
      const profile = await getTherapistProfile(session.user.id);
      isFacilitator = !!profile && profile.id === group.facilitatorId;
    } else {
      const profile = await getClientProfile(session.user.id);
      isMember = !!profile && (await isGroupMember(group.id, profile.id));
    }
  }
  if (!groupSession || !group || groupSession.status !== "scheduled" || (!isFacilitator && !isMember)) {
    redirect({ href: "/groups", locale });
    return null;
  }

  const { end, inWindow } = joinWindow(groupSession.startsAt, groupSession.durationMin);

  let token: string | null = null;
  if (groupSession.videoRoomUrl && inWindow) {
    try {
      token = await createMeetingToken({
        roomName: roomNameFromUrl(groupSession.videoRoomUrl),
        userName: session.user.name,
        isTherapist: isFacilitator,
        expiresAt: new Date(end + JOIN_WINDOW_AFTER_MS),
      });
    } catch {
      token = null; // fall through to the unavailable message; never log details
    }
  }

  const t = await getTranslations("Groups");
  const tSessions = await getTranslations("Sessions");
  const isFa = locale === "fa";

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      <section className="mx-auto w-full max-w-4xl flex-1 px-5 py-10 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-2xl font-semibold">
            {isFa && group.titleFa ? group.titleFa : group.title}
          </h1>
          <Link href={`/groups/${group.id}`} className="text-sm font-medium text-brand hover:underline">
            {t("backToGroup")}
          </Link>
        </div>
        <div className="mt-6">
          {!inWindow ? (
            <p className="max-w-prose text-mist">{tSessions("notYet")}</p>
          ) : groupSession.videoRoomUrl && token ? (
            <VideoCall roomUrl={groupSession.videoRoomUrl} token={token} />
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
