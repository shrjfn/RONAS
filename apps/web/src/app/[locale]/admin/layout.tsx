import { getLocale } from "next-intl/server";
import { getSessionUser } from "@/lib/session";
import { redirect } from "@/i18n/navigation";
import { isStaff } from "@/features/account/roles";
import { AdminSidebar } from "@/features/admin/components/admin-sidebar";

/**
 * The admin shell: sidebar plus the ground every admin route sits on.
 * Access is decided once here from the signed-in role; the admin API
 * endpoints behind each page re-check it on every call.
 */
export default async function AdminLayout({ children }: { children: React.ReactNode }) {
  const locale = await getLocale();
  const user = await getSessionUser();
  if (!isStaff(user?.role)) {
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
