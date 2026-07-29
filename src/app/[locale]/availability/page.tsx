import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { getTherapistProfile } from "@/features/onboarding/queries";
import { getTherapistAvailability } from "@/features/booking/queries";
import { todayInZone } from "@/features/booking/slots";
import { AvailabilityEditor } from "@/features/booking/components/availability-editor";
import { TimeOffManager } from "@/features/booking/components/time-off-manager";
import { BusyBlockManager } from "@/features/booking/components/busy-block-manager";
import { TimezoneForm } from "@/features/booking/components/timezone-form";
import { CancellationPolicyForm } from "@/features/booking/components/cancellation-policy-form";

export default async function AvailabilityPage() {
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  // 2FA is mandatory for therapist accounts (CLAUDE.md).
  if (!session.user.twoFactorEnabled) {
    redirect({ href: "/security", locale });
    return null;
  }
  const profile = await getTherapistProfile(session.user.id);
  if (!profile) {
    redirect({ href: "/onboarding/therapist", locale });
    return null;
  }

  const { windows, timeOff, busyBlocks } = await getTherapistAvailability(
    profile.id,
    profile.timezone
  );
  const today = todayInZone(profile.timezone);
  const t = await getTranslations("Availability");

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      <section className="mx-auto w-full max-w-3xl flex-1 px-5 py-14 sm:px-8">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="display text-3xl font-semibold">{t("heading")}</h1>
            <p className="mt-2 max-w-prose text-sm text-mist">{t("intro")}</p>
          </div>
          <Link href="/dashboard" className="text-sm font-medium text-brand hover:underline">
            {t("backToDashboard")}
          </Link>
        </div>
        <div className="mt-8 grid gap-6">
          <TimezoneForm current={profile.timezone} />
          <AvailabilityEditor initial={windows} timezone={profile.timezone} />
          <BusyBlockManager blocks={busyBlocks} today={today} timezone={profile.timezone} />
          <TimeOffManager ranges={timeOff} today={today} />
          <CancellationPolicyForm initialWindowHours={profile.cancellationWindowHours} />
        </div>
      </section>
    </main>
  );
}
