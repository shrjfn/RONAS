import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { getClientProfile } from "@/features/onboarding/queries";
import { getBookableTherapist, getOpenSlots } from "@/features/booking/queries";
import { SlotPicker } from "@/features/booking/components/slot-picker";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";

export default async function BookPage() {
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  if (session.user.role !== "client") {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  const profile = await getClientProfile(session.user.id);
  if (!profile) {
    redirect({ href: "/onboarding", locale });
    return null;
  }
  if (!profile.selectedTherapistId) {
    redirect({ href: "/matches", locale });
    return null;
  }

  const therapist = await getBookableTherapist(profile.selectedTherapistId);
  if (!therapist) {
    redirect({ href: "/matches", locale });
    return null;
  }

  const slots = await getOpenSlots(therapist.id, therapist.timezone);
  const t = await getTranslations("Booking");
  const tLanding = await getTranslations("Landing");

  const price = new Intl.NumberFormat(locale, {
    style: "currency",
    currency: therapist.currency,
    maximumFractionDigits: 0,
  }).format(therapist.sessionPriceCents / 100);

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      <header className="border-b border-line">
        <div className="mx-auto flex h-16 w-full max-w-6xl items-center justify-between px-5 sm:px-8">
          <span className="display text-lg font-semibold">{tLanding("brand")}</span>
          <div className="flex items-center gap-3">
            <LocaleSwitcher />
            <Link
              href="/dashboard"
              className="rounded-full border border-line px-4 py-1.5 text-sm font-medium transition hover:bg-surface active:scale-[0.98]"
            >
              {t("dashboard")}
            </Link>
          </div>
        </div>
      </header>

      <section className="mx-auto w-full max-w-3xl flex-1 px-5 py-14 sm:px-8">
        <span className="eyebrow">{t("eyebrow")}</span>
        <h1 className="display mt-3 text-3xl font-semibold sm:text-4xl">
          {t("heading", { name: therapist.name })}
        </h1>
        <p className="mt-3 max-w-prose text-mist">
          {t("subheading", { price })}
        </p>
        <div className="mt-10">
          <SlotPicker
            therapistId={therapist.id}
            slotsMs={slots.map((s) => s.getTime())}
            timezone={profile.timezone}
          />
        </div>
        <CrisisNotice className="mt-10" />
      </section>
    </main>
  );
}
