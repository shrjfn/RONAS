import { headers } from "next/headers";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { getClientProfile } from "@/features/onboarding/queries";
import {
  getOrCreateThread,
  getThreadMessages,
  listThreadsForCareTeam,
} from "@/features/messaging/queries";
import { MessageThread } from "@/features/messaging/components/message-thread";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";

/**
 * Supportive guidance (PRD 4.8): clients see their own care-team thread;
 * admins (care team) see the inbox of threads. Not therapy, not crisis care —
 * the scope note and emergency resources stay visible.
 */
export default async function MessagesPage() {
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  const t = await getTranslations("Messaging");

  if (session.user.role === "admin") {
    const threads = await listThreadsForCareTeam();
    const fmt = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" });
    return (
      <main className="min-h-dvh bg-canvas text-ink">
        <section className="mx-auto w-full max-w-3xl px-5 py-10 sm:px-8">
          <div className="flex items-center justify-between">
            <h1 className="display text-2xl font-semibold">{t("inboxHeading")}</h1>
            <Link href="/admin" className="text-sm font-medium text-brand hover:underline">
              {t("backToAdmin")}
            </Link>
          </div>
          {threads.length === 0 ? (
            <p className="mt-8 text-mist">{t("noThreads")}</p>
          ) : (
            <ul className="mt-8 space-y-3">
              {threads.map((th) => (
                <li key={th.id}>
                  <Link
                    href={`/messages/${th.id}`}
                    className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-line bg-surface p-4 transition hover:bg-canvas"
                  >
                    <span className="font-medium">{th.clientName}</span>
                    {th.lastMessageAt && (
                      <span className="text-sm text-mist">{fmt.format(th.lastMessageAt)}</span>
                    )}
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>
      </main>
    );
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

  const thread = await getOrCreateThread(profile.id);
  const threadMessages = await getThreadMessages(thread.id);

  return (
    <main className="min-h-dvh bg-canvas text-ink">
      <section className="mx-auto w-full max-w-2xl px-5 py-10 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-2xl font-semibold">{t("heading")}</h1>
          <Link href="/dashboard" className="text-sm font-medium text-brand hover:underline">
            {t("backToDashboard")}
          </Link>
        </div>
        <p className="mt-2 max-w-prose text-sm text-mist">{t("scopeNote")}</p>
        <div className="mt-8">
          <MessageThread messages={threadMessages} viewer="client" />
        </div>
        <CrisisNotice className="mt-10" />
      </section>
    </main>
  );
}
