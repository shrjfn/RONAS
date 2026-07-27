import { getTranslations } from "next-intl/server";
import { Link } from "@/i18n/navigation";

export default async function AdminDocsPage() {
  const t = await getTranslations("Admin.docs");

  return (
    <section>
      <h1 className="display text-3xl font-semibold">{t("heading")}</h1>
      <p className="mt-3 max-w-prose text-sm text-mist">{t("note")}</p>
      <ul className="mt-8 grid gap-4 sm:grid-cols-2">
        {[
          { href: "/admin/docs/emails", title: t("emails"), desc: t("emailsDesc") },
          { href: "/admin/docs/user-journeys", title: t("userJourneys"), desc: t("userJourneysDesc") },
          { href: "/admin/docs/product-diagram", title: t("productDiagram"), desc: t("productDiagramDesc") },
          { href: "/admin/docs/implementation-report", title: t("implementationReport"), desc: t("implementationReportDesc") },
        ].map((doc) => (
          <li key={doc.href}>
            <Link
              href={doc.href}
              className="block rounded-2xl bg-surface p-5 ring-1 ring-line transition-colors hover:ring-brand"
            >
              <p className="font-semibold text-brand">{doc.title}</p>
              <p className="mt-1 text-sm text-mist">{doc.desc}</p>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
