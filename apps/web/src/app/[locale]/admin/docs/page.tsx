import { getTranslations } from "next-intl/server";
import { AdminPageHeader } from "@/features/admin/components/admin-ui";
import { DocsHub } from "@/features/admin/components/docs-hub";

export default async function AdminDocsPage() {
  const t = await getTranslations("Admin.docs");

  return (
    <div className="space-y-8">
      <AdminPageHeader
        eyebrow={t("hubEyebrow")}
        title={t("hubTitle")}
        description={t("hubDescription")}
      />
      <DocsHub />
    </div>
  );
}
