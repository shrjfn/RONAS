import { getTranslations } from "next-intl/server";
import { AdminPageHeader } from "@/features/admin/components/admin-ui";
import { SessionsManager } from "@/features/admin/components/sessions-manager";

export default async function AdminSessionsPage() {
  const t = await getTranslations("Admin.sessions");

  return (
    <div className="space-y-8">
      <AdminPageHeader
        eyebrow={t("eyebrow")}
        title={t("title")}
        description={t("description")}
      />
      <SessionsManager />
    </div>
  );
}
