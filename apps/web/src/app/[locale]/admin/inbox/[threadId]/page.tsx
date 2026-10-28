import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { redirect } from "@/i18n/navigation";
import type { ThreadMessage } from "@/features/messaging/types";
import { MessageThread } from "@/features/messaging/components/message-thread";
import { AdminPageHeader, ArrowLink } from "@/features/admin/components/admin-ui";

/** Care-team view of one client thread; the read is audit-logged by the API. */
export default async function AdminThreadPage({
  params,
}: {
  params: Promise<{ threadId: string }>;
}) {
  const { threadId } = await params;
  const locale = await getLocale();

  // The API audit-logs this read and marks the client's messages read. A
  // thread the caller cannot see is `not_found`, which just returns to the list.
  const data = await apiFetch<{ clientName: string; messages: ThreadMessage[] }>(
    `/api/v1/admin/threads/${encodeURIComponent(threadId)}`
  );
  if (!data.ok) {
    redirect({ href: "/admin/inbox", locale });
    return null;
  }

  const t = await getTranslations("Messaging");

  return (
    <div className="max-w-2xl space-y-8">
      <AdminPageHeader
        title={t("threadWith", { name: data.clientName })}
        actions={<ArrowLink href="/admin/inbox" back>{t("backToInbox")}</ArrowLink>}
      />
      <MessageThread messages={data.messages} viewer="care_team" threadId={threadId} />
    </div>
  );
}
