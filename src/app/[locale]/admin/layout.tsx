import { headers } from "next/headers";
import { getLocale } from "next-intl/server";
import { auth } from "@/lib/auth";
import { hasAdminAccess } from "@/lib/admin-access";
import { redirect } from "@/i18n/navigation";
import { AdminSidebar } from "@/features/admin/components/admin-sidebar";

/**
 * The admin shell: sidebar plus the ground every admin route sits on.
 * Access is decided once here; pages that fetch sensitive data re-check
 * at their own boundary, matching the server actions they pair with.
 */
export default async function AdminLayout({ children }: { children: React.ReactNode }) {
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });
  if (!hasAdminAccess(session)) {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  return (
    <div className="min-h-dvh bg-canvas text-ink">
      <div className="flex w-full flex-col gap-6 px-4 py-10 sm:px-5 lg:flex-row lg:gap-8 lg:py-14">
        <AdminSidebar />
        <main className="min-w-0 flex-1">{children}</main>
      </div>
    </div>
  );
}
