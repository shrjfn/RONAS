import { ScopedMessages } from "@/i18n/scoped-messages";
import { PRIVATE_METADATA } from "@/lib/metadata";
import { getLocale } from "next-intl/server";
import { getSessionUser } from "@/lib/session";
import { redirect } from "@/i18n/navigation";
import { getAdminOverview } from "@/features/admin/server";
import { AdminShell } from "@/features/admin/components/admin-shell";

export const metadata = PRIVATE_METADATA;

/**
 * The admin cockpit's frame. Access is decided once here from the signed-in
 * role; the admin API endpoints behind each page re-check it on every call.
 * Every admin API route needs two-factor, so staff without it are sent to
 * /security to enrol first.
 * Staff have no profile to finish, so nothing here ever sends them to an
 * onboarding screen.
 */
export default async function AdminLayout({ children }: { children: React.ReactNode }) {
  const locale = await getLocale();
  const user = await getSessionUser();
  if (!user) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  if (user.role !== "admin" && user.role !== "super_admin") {
    redirect({ href: "/dashboard", locale });
    return null;
  }
  if (!user.twoFactorEnabled) {
    redirect({ href: "/security", locale });
    return null;
  }

  // The sidebar counts come from the same call the overview page makes, so
  // the request is shared. A failure just hides the counts.
  const overview = await getAdminOverview();
  const badges = {
    vetting: overview?.therapists.awaiting ?? 0,
    inbox: overview?.care.awaitingReply ?? 0,
    safety: overview?.care.openSafety ?? 0,
  };

  return (
    <ScopedMessages route="admin">
      <AdminShell user={{ name: user.name, role: user.role }} badges={badges}>
        {children}
      </AdminShell>
    </ScopedMessages>
  );
}
