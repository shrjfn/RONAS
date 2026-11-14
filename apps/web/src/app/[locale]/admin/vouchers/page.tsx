import { getTranslations } from "next-intl/server";
import { AdminPageHeader } from "@/features/admin/components/admin-ui";
import { VouchersManager } from "@/features/admin/components/vouchers-manager";

export default async function AdminVouchersPage() {
  const t = await getTranslations("Admin.vouchers");

  return (
    <div className="space-y-8">
      <AdminPageHeader
        eyebrow={t("eyebrow")}
        title={t("title")}
        description={t("description")}
      />
      <VouchersManager />
    </div>
  );
}
