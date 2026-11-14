import { getTranslations } from "next-intl/server";
import { AdminPageHeader } from "@/features/admin/components/admin-ui";
import { AssignmentsManager } from "@/features/admin/components/assignments-manager";

export default async function AdminAssignmentsPage() {
  const t = await getTranslations("Admin.assignments");

  return (
    <div className="space-y-8">
      <AdminPageHeader
        eyebrow={t("eyebrow")}
        title={t("title")}
        description={t("description")}
      />
      <AssignmentsManager />
    </div>
  );
}
