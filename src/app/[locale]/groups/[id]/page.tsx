import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { getClientProfile, getTherapistProfile } from "@/features/onboarding/queries";
import { getGroup, getUpcomingGroupSessions, isGroupMember } from "@/features/groups/queries";
import { ScheduleSessionForm } from "@/features/groups/components/schedule-session-form";

export default async function GroupDetailPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) {
    redirect({ href: "/sign-in", locale });
    return null;
  }

  const group = await getGroup(id);
  if (!group) {
    redirect({ href: "/groups", locale });
    return null;
  }

  const isTherapist = session.user.role === "therapist";
  const clientProfile = isTherapist ? null : await getClientProfile(session.user.id);
  const therapistProfile = isTherapist ? await getTherapistProfile(session.user.id) : null;
  const isFacilitator = therapistProfile?.id === group.facilitatorId;
  const member = clientProfile ? await isGroupMember(group.id, clientProfile.id) : false;

  // Session times (and join links) are for members and the facilitator only.
  if (!member && !isFacilitator) {
    redirect({ href: "/groups", locale });
    return null;
  }

  const sessions = await getUpcomingGroupSessions(group.id);
  const t = await getTranslations("Groups");
  const isFa = locale === "fa";
  const tz = (clientProfile ?? therapistProfile)!.timezone;
  const fmt = new Intl.DateTimeFormat(locale, {
    dateStyle: "full",
    timeStyle: "short",
    timeZone: tz,
  });

  return (
    <main className="min-h-dvh bg-canvas text-ink">
      <section className="mx-auto w-full max-w-3xl px-5 py-10 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-2xl font-semibold">
            {isFa && group.titleFa ? group.titleFa : group.title}
          </h1>
          <Link href="/groups" className="text-sm font-medium text-brand hover:underline">
            {t("backToGroups")}
          </Link>
        </div>
        <p className="mt-1 text-xs font-semibold uppercase tracking-wide text-brand">
          {t(`track_${group.track}`)}
        </p>
        {(isFa && group.descriptionFa ? group.descriptionFa : group.description) && (
          <p className="mt-3 max-w-prose text-sm text-mist">
            {isFa && group.descriptionFa ? group.descriptionFa : group.description}
          </p>
        )}

        {isFacilitator && (
          <div className="mt-8 rounded-2xl border border-line bg-surface p-5">
            <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
              {t("scheduleHeading")}
            </h2>
            <div className="mt-4">
              <ScheduleSessionForm groupId={group.id} />
            </div>
          </div>
        )}

        {group.curriculum.length > 0 && (
          <div className="mt-8">
            <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
              {t("curriculumHeading")}
            </h2>
            <ol className="mt-3 space-y-2">
              {group.curriculum.map((week, i) => (
                <li
                  key={i}
                  className="flex items-baseline gap-3 rounded-xl border border-line bg-surface px-4 py-2.5 text-sm"
                >
                  <span className="shrink-0 font-semibold text-brand">
                    {t("weekLabel", { number: new Intl.NumberFormat(locale).format(i + 1) })}
                  </span>
                  <span>{isFa && week.titleFa ? week.titleFa : week.title}</span>
                </li>
              ))}
            </ol>
          </div>
        )}

        <div className="mt-8">
          <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
            {t("upcomingHeading")}
          </h2>
          {sessions.length === 0 ? (
            <p className="mt-3 text-sm text-mist">{t("noSessions")}</p>
          ) : (
            <ul className="mt-3 space-y-3">
              {sessions.map((s) => (
                <li
                  key={s.id}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-line bg-surface p-4"
                >
                  <div className="text-sm">
                    <p className="font-medium">{fmt.format(s.startsAt)}</p>
                    <p className="text-mist">{t("durationMinutes", { min: s.durationMin })}</p>
                  </div>
                  <Link
                    href={`/groups/sessions/${s.id}`}
                    className="rounded-full bg-brand px-6 py-2 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
                  >
                    {t("joinSession")}
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>
    </main>
  );
}
