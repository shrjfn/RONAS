import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { getAccountContext } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import { isStaff } from "@/features/account/roles";
import type { ThreadMessage } from "@/features/messaging/types";
import { MessageThread } from "@/features/messaging/components/message-thread";
import { CrisisNotice } from "@/features/onboarding/components/crisis-notice";

/**
 * Supportive guidance (PRD 4.8): clients see their own care-team thread.
 * The care team's inbox lives in the admin cockpit, so staff are sent there.
 * Not therapy, not crisis care — the scope note and emergency resources stay
 * visible.
 */
export default async function MessagesPage() {
  const locale = await getLocale();
  const account = await getAccountContext();
  if (!account) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  if (isStaff(account.user.role)) {
    redirect({ href: "/admin/inbox", locale });
    return null;
  }
  const t = await getTranslations("Messaging");

  if (account.user.role !== "client") {
    redirect({ href: "/dashboard", locale });
    return null;
  }
  if (account.role !== "client") {
    redirect({ href: "/onboarding", locale });
    return null;
  }

  // The first read creates the thread.
  const threadRes = await apiFetch<{ threadId: string; messages: ThreadMessage[] }>(
    "/api/v1/messages"
  );
  const threadMessages = threadRes.ok ? threadRes.messages : [];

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
