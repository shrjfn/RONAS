import { getTranslations } from "next-intl/server";
import { AdminPageHeader } from "@/features/admin/components/admin-ui";
import { TherapistsManager } from "@/features/admin/components/therapists-manager";

export default async function AdminTherapistsPage() {
  const t = await getTranslations("Admin.therapists");

  return (
    <div className="space-y-8">
      <AdminPageHeader
        eyebrow={t("eyebrow")}
        title={t("title")}
        description={t("description")}
      />
      <TherapistsManager />
    </div>
  );
}
