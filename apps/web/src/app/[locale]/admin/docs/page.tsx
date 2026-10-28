import { getLocale } from "next-intl/server";
import { redirect } from "@/i18n/navigation";

/** Every document has its own sidebar entry, so the docs root is a
 *  passthrough to the one that leads: the implementation report. */
export default async function AdminDocsPage() {
  redirect({ href: "/admin/docs/implementation-report", locale: await getLocale() });
  return null;
}
