import { getTranslations } from "next-intl/server";
import { AdminPageHeader, ArrowLink } from "@/features/admin/components/admin-ui";
import { CalendarManager } from "@/features/admin/components/calendar-manager";

export default async function AdminCalendarPage() {
  const t = await getTranslations("Admin.calendar");

  return (
    <div className="space-y-8">
      <AdminPageHeader
        eyebrow={t("eyebrow")}
        title={t("title")}
        description={t("description")}
        actions={<ArrowLink href="/admin/calendar/assignments">{t("manageAssignments")}</ArrowLink>}
      />
      <CalendarManager />
    </div>
  );
}
