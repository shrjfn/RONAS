import { getTranslations } from "next-intl/server";
import { AdminPageHeader } from "@/features/admin/components/admin-ui";
import { RolesManager } from "@/features/admin/components/roles-manager";

export default async function AdminRolesPage() {
  const t = await getTranslations("Admin.roles");

  return (
    <div className="space-y-8">
      <AdminPageHeader
        eyebrow={t("eyebrow")}
        title={t("title")}
        description={t("description")}
      />
      <RolesManager />
    </div>
  );
}
