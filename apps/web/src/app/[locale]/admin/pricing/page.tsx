import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { redirect } from "@/i18n/navigation";
import { AdminPageHeader } from "@/features/admin/components/admin-ui";
import { AdminPricingManager } from "@/features/admin/components/pricing-manager";
import type { AdminPricingView } from "@/features/admin/types";

/**
 * Centralized pricing and package management for administrators.
 * Syncs plans and packages with Stripe to maintain Price IDs and items.
 */
export default async function AdminPricingPage() {
  const locale = await getLocale();
  const res = await apiFetch<AdminPricingView>("/api/v1/admin/pricing");
  if (!res.ok) {
    redirect({ href: "/admin", locale });
    return null;
  }
  const t = await getTranslations("Admin");
  return (
    <div className="space-y-8">
      <AdminPageHeader
        eyebrow={t("nav.sections.money")}
        title={t("pricing.heading")}
        description={t("pricing.note")}
      />
      <AdminPricingManager initial={res} />
    </div>
  );
}
