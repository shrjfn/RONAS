import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { getSessionUser } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import type { BookingDetail } from "@/features/booking/types";
import { VideoCall } from "@/features/booking/components/video-call";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";

export default async function SessionPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const locale = await getLocale();
  const user = await getSessionUser();
  if (!user) {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  // Only the two participants may enter the room: the API answers `not_found`
  // to anyone else.
  const bookingRes = await apiFetch<{ booking: BookingDetail }>(
    `/api/v1/bookings/${encodeURIComponent(id)}`
  );
  const t = await getTranslations("Sessions");
  if (!bookingRes.ok || bookingRes.booking.status !== "confirmed") {
    redirect({ href: "/dashboard", locale });
    return null;
  }
  const booking = bookingRes.booking;

  // The API owns the join window (15 minutes either side) and mints the
  // meeting token; outside the window it says so.
  const tokenRes = await apiFetch<{ token: string | null; roomUrl: string | null }>(
    `/api/v1/sessions/${encodeURIComponent(id)}/token`,
    { method: "POST" }
  );
  if (!tokenRes.ok && tokenRes.error === "not_found") {
    redirect({ href: "/dashboard", locale });
    return null;
  }
  const inWindow = !(!tokenRes.ok && tokenRes.error === "outside_window");
  // Confirmed but not paid (a bank transfer on its way, or money that went back).
  const needsPayment = !tokenRes.ok && tokenRes.error === "payment_required";
  const token = tokenRes.ok ? tokenRes.token : null;
  const roomUrl = (tokenRes.ok ? tokenRes.roomUrl : null) ?? booking.videoRoomUrl;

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
          ) : needsPayment ? (
            <div className="max-w-prose">
              <p role="alert" className="text-mist">
                {t("paymentRequired")}
              </p>
              {user.role === "client" && (
                <Link
                  href={{ pathname: "/pay", query: { booking: booking.id } }}
                  className="mt-3 inline-block text-sm font-medium text-brand hover:underline"
                >
                  {t("paymentDetails")}
                </Link>
              )}
            </div>
          ) : roomUrl && token ? (
            <VideoCall roomUrl={roomUrl} token={token} />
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
