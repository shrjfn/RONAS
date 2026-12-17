import { getTranslations } from "next-intl/server";
import { DocViewer } from "@/features/admin/components/doc-viewer";

/** The social template library, the whole of Marketing — no sub-documents. */
export default async function AdminMarketingPage({
  searchParams,
}: {
  searchParams: Promise<{ s?: string }>;
}) {
  const { s } = await searchParams;
  const section = s && /^[a-z][a-z-]*$/.test(s) ? s : undefined;

  const t = await getTranslations("Admin.marketing");
  return (
    <DocViewer
      eyebrow={t("eyebrow")}
      title={t("heading")}
      description={t("description")}
      src="/docs/social/post-templates.html"
      section={section}
    />
  );
}
