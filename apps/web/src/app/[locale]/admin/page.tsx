import { getLocale } from "next-intl/server";
import { redirect } from "@/i18n/navigation";

/**
 * The panel opens on the implementation report — the document the admin
 * reads most. Vetting keeps its own route at /admin/vetting; access is
 * already decided by the admin layout above this page.
 */
export default async function AdminHomePage() {
  redirect({ href: "/admin/docs/implementation-report", locale: await getLocale() });
  return null;
}
