import { getTranslations } from "next-intl/server";
import { Link } from "@/i18n/navigation";

export default async function AdminMarketingPage() {
  const t = await getTranslations("Admin.marketing");

  return (
    <section>
      <h1 className="display text-3xl font-semibold">{t("heading")}</h1>
      <p className="mt-3 max-w-prose text-sm text-mist">{t("note")}</p>
      <ul className="mt-8 grid gap-4 sm:grid-cols-2">
        {[
          { href: "/admin/marketing/post-templates", title: t("postTemplates"), desc: t("postTemplatesDesc") },
          { href: "/admin/marketing/instagram", title: t("instagram"), desc: t("instagramDesc") },
          { href: "/admin/marketing/twitter", title: t("twitter"), desc: t("twitterDesc") },
          { href: "/admin/marketing/linkedin", title: t("linkedin"), desc: t("linkedinDesc") },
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
