import { getLocale } from "next-intl/server";
import { getSessionUser } from "@/lib/session";
import { redirect } from "@/i18n/navigation";
import { isStaff } from "@/features/account/roles";

/**
 * Care-team threads moved into the admin cockpit, where the sidebar and the
 * rest of the tools are. This route keeps old links and notification URLs
 * working: staff go to the same thread there, everyone else to their panel.
 */
export default async function CareTeamThreadRedirect({
  params,
}: {
  params: Promise<{ threadId: string }>;
}) {
  const { threadId } = await params;
  const locale = await getLocale();
  const user = await getSessionUser();
  if (!user) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  redirect({
    href: isStaff(user.role) ? `/admin/inbox/${encodeURIComponent(threadId)}` : "/dashboard",
    locale,
  });
  return null;
}
