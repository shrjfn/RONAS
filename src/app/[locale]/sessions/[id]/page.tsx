import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { getClientProfile, getTherapistProfile } from "@/features/onboarding/queries";
import { getBookingById } from "@/features/booking/queries";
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

export default async function SessionPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  const booking = await getBookingById(id);
  const t = await getTranslations("Sessions");

  // Only the two participants may enter the room.
  let isParticipant = false;
  const isTherapist = session.user.role === "therapist";
  if (booking) {
    if (isTherapist) {
      const profile = await getTherapistProfile(session.user.id);
      isParticipant = !!profile && profile.id === booking.therapistId;
    } else {
      const profile = await getClientProfile(session.user.id);
      isParticipant = !!profile && profile.id === booking.clientId;
    }
  }
  if (!booking || !isParticipant || booking.status !== "confirmed") {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  const { end, inWindow } = joinWindow(booking.startsAt, booking.durationMin);

  let token: string | null = null;
  if (booking.videoRoomUrl && inWindow) {
    try {
      token = await createMeetingToken({
        roomName: roomNameFromUrl(booking.videoRoomUrl),
        userName: session.user.name,
        isTherapist,
        expiresAt: new Date(end + JOIN_WINDOW_AFTER_MS),
      });
    } catch {
      token = null; // fall through to the unavailable message; never log details
    }
  }

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      <section className="mx-auto w-full max-w-4xl flex-1 px-5 py-10 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-2xl font-semibold">{t("heading")}</h1>
          <Link href="/dashboard" className="text-sm font-medium text-brand hover:underline">
            {t("backToDashboard")}
          </Link>
        </div>
        <div className="mt-6">
          {!inWindow ? (
            <p className="max-w-prose text-mist">{t("notYet")}</p>
          ) : booking.videoRoomUrl && token ? (
            <VideoCall roomUrl={booking.videoRoomUrl} token={token} />
          ) : (
            <p role="alert" className="max-w-prose text-mist">
              {t("videoUnavailable")}
            </p>
          )}
        </div>
        <CrisisNotice className="mt-10" />
      </section>
    </main>
  );
}
