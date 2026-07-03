import { headers } from "next/headers";
import { eq } from "drizzle-orm";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { db } from "@/db";
import { availability } from "@/db/schema";
import { getTherapistProfile } from "@/features/onboarding/queries";
import { AvailabilityEditor } from "@/features/booking/components/availability-editor";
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
    redirect({ href: "/onboarding", locale });
    return null;
  }

  const rules = await db.query.availability.findMany({
    where: eq(availability.therapistId, profile.id),
  });
  const t = await getTranslations("Availability");

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      <section className="mx-auto w-full max-w-3xl flex-1 px-5 py-14 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-3xl font-semibold">{t("heading")}</h1>
          <Link href="/dashboard" className="text-sm font-medium text-brand hover:underline">
            {t("backToDashboard")}
          </Link>
        </div>
        <div className="mt-8">
          <AvailabilityEditor
            initial={rules.map(({ weekday, startMinute, endMinute }) => ({
              weekday,
              startMinute,
              endMinute,
            }))}
            timezone={profile.timezone}
          />
        </div>
        <div className="mt-8">
          <CancellationPolicyForm initialWindowHours={profile.cancellationWindowHours} />
        </div>
      </section>
    </main>
  );
}
