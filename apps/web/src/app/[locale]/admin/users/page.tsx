import { getTranslations } from "next-intl/server";
import { AdminPageHeader } from "@/features/admin/components/admin-ui";
import { UsersManager } from "@/features/admin/components/users-manager";

export default async function AdminUsersPage() {
  const t = await getTranslations("Admin.users");

  return (
    <div className="space-y-8">
      <AdminPageHeader
        eyebrow={t("eyebrow")}
        title={t("title")}
        description={t("description")}
      />
      <UsersManager />
    </div>
  );
}
