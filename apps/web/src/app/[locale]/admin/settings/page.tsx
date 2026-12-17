import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { redirect } from "@/i18n/navigation";
import { AdminPageHeader } from "@/features/admin/components/admin-ui";
import { AdminSettingsForm } from "@/features/admin/components/settings-form";
import type { AdminSettingsView } from "@/features/admin/types";

/**
 * Payment gateways and manual-payment details (roadmap section 8.1). The API
 * decides who may read it; the admin layout has already sent everyone else away.
 */
export default async function AdminSettingsPage() {
  const locale = await getLocale();
  const res = await apiFetch<AdminSettingsView>("/api/v1/admin/settings");
  if (!res.ok) {
    redirect({ href: "/admin", locale });
    return null;
  }
  const t = await getTranslations("Admin");
  return (
    <div className="space-y-8">
      <AdminPageHeader
        eyebrow={t("nav.sections.money")}
        title={t("settings.heading")}
        description={t("settings.note")}
      />
      <AdminSettingsForm initial={res} />
    </div>
  );
}
