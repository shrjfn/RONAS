import { notFound } from "next/navigation";
import { getTranslations } from "next-intl/server";
import { DocViewer } from "@/features/admin/components/doc-viewer";
import { ArrowLink } from "@/features/admin/components/admin-ui";

const DOCS: Record<
  string,
  {
    file: string;
    titleKey: "emails" | "userJourneys" | "productDiagram" | "implementationReport";
    /** The template browser is a two-pane app, so it takes the viewport;
     *  the prose documents flow into the page instead. */
    fill?: boolean;
  }
> = {
  emails: { file: "/docs/emails/index.html", titleKey: "emails", fill: true },
  "user-journeys": { file: "/docs/user-journeys.html", titleKey: "userJourneys" },
  "product-diagram": { file: "/docs/product-diagram.html", titleKey: "productDiagram" },
  "implementation-report": { file: "/docs/implementation-report.html", titleKey: "implementationReport" },
};

export default async function AdminDocPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const doc = DOCS[slug];
  if (!doc) notFound();

  const t = await getTranslations("Admin.docs");
  return (
    <DocViewer
      eyebrow={t("hubEyebrow")}
      title={t(doc.titleKey)}
      src={doc.file}
      fill={doc.fill}
      back={
        <ArrowLink href="/admin/docs" back>
          {t("backToHub")}
        </ArrowLink>
      }
    />
  );
}
