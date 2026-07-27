import { notFound } from "next/navigation";
import { getTranslations } from "next-intl/server";
import { DocViewer } from "@/features/admin/components/doc-viewer";

const DOCS: Record<string, { file: string; titleKey: "postTemplates" | "instagram" | "twitter" | "linkedin" }> = {
  "post-templates": { file: "/docs/social/post-templates.html", titleKey: "postTemplates" },
  instagram: { file: "/docs/social/instagram-campaign.html", titleKey: "instagram" },
  twitter: { file: "/docs/social/twitter-campaign.html", titleKey: "twitter" },
  linkedin: { file: "/docs/social/linkedin-campaign.html", titleKey: "linkedin" },
};

export default async function AdminMarketingDocPage({
  params,
  searchParams,
}: {
  params: Promise<{ slug: string }>;
  searchParams: Promise<{ s?: string }>;
}) {
  const { slug } = await params;
  const doc = DOCS[slug];
  if (!doc) notFound();

  const { s } = await searchParams;
  const section = s && /^[a-z][a-z-]*$/.test(s) ? s : undefined;

  const t = await getTranslations("Admin.marketing");
  return <DocViewer title={t(doc.titleKey)} src={doc.file} section={section} />;
}
