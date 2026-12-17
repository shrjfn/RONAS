import { getTranslations } from "next-intl/server";
import { AdminPageHeader, ArrowLink } from "@/features/admin/components/admin-ui";
import { TherapistStatusPipeline } from "@/features/admin/components/therapist-status-pipeline";

export default async function TherapistStatusPage() {
  const t = await getTranslations("Admin.therapists");

  return (
    <div className="space-y-8">
      <AdminPageHeader
        eyebrow={t("statusEyebrow")}
        title={t("statusTitle")}
        description={t("statusDescription")}
        actions={
          <ArrowLink href="/admin/therapists" back>
            {t("statusBackToRoster")}
          </ArrowLink>
        }
      />
      <TherapistStatusPipeline />
    </div>
  );
}
