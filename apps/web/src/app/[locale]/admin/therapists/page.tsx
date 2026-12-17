import { getTranslations } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import { IconChart } from "@/components/icons";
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
        actions={
          <Link href="/admin/therapists/status" className="btn btn-secondary inline-flex min-h-11 items-center justify-center gap-2 px-4 text-sm">
            <IconChart size={16} />
            {t("statusPipeline")}
          </Link>
        }
      />
      <TherapistsManager />
    </div>
  );
}
