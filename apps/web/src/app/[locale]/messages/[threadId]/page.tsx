import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { getSessionUser } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import { isStaff } from "@/features/account/roles";
import type { ThreadMessage } from "@/features/messaging/types";
import { MessageThread } from "@/features/messaging/components/message-thread";

/** Care-team view of one client thread; the read is audit-logged. */
export default async function CareTeamThreadPage({
  params,
}: {
  params: Promise<{ threadId: string }>;
}) {
  const { threadId } = await params;
  const locale = await getLocale();
  const user = await getSessionUser();
  if (!isStaff(user?.role)) {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  // The API audit-logs this read and marks the client's messages read.
  const data = await apiFetch<{ clientName: string; messages: ThreadMessage[] }>(
    `/api/v1/admin/threads/${encodeURIComponent(threadId)}`
  );
  if (!data.ok) {
    redirect({ href: "/messages", locale });
    return null;
  }

  const t = await getTranslations("Messaging");

  return (
    <main className="min-h-dvh bg-canvas text-ink">
      <section className="mx-auto w-full max-w-2xl px-5 py-10 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-2xl font-semibold">
            {t("threadWith", { name: data.clientName })}
          </h1>
          <Link href="/messages" className="text-sm font-medium text-brand hover:underline">
            {t("backToInbox")}
          </Link>
        </div>
        <div className="mt-8">
          <MessageThread messages={data.messages} viewer="care_team" threadId={threadId} />
        </div>
      </section>
    </main>
  );
}
