import { getTranslations } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";

/*
  The moss band that closes the page.

  The explore column points at the landing page's anchors, so the links are
  written as `/#why` rather than `#why`: from a blog article a bare hash would
  scroll to nothing. next-intl's Link keeps the locale prefix on them.
*/
export async function SiteFooter({ locale }: { locale: string }) {
  const t = await getTranslations("Landing");
  const tAuth = await getTranslations("Auth");
  const tBlog = await getTranslations("Blog");

  const year = new Intl.NumberFormat(locale, { useGrouping: false }).format(
    new Date().getFullYear()
  );

  const explore = [
    { href: "/#why", label: t("featuresEyebrow") },
    { href: "/#how", label: t("ctaExplore") },
    { href: "/#therapists", label: t("therapists.eyebrow") },
    { href: "/#pricing", label: t("pricing.eyebrow") },
    { href: "/blog", label: tBlog("nav") },
  ];

  return (
    <footer className="bg-band py-14 text-white/60">
      <div className="mx-auto w-full max-w-6xl px-5 sm:px-6">
        <div className="mb-10 grid grid-cols-1 gap-10 md:grid-cols-3">
          <div>
            <BrandLogo
              locale={locale}
              alt={t("brand")}
              tone="onDark"
              className="mb-4 h-14 w-auto"
            />
            <p className="text-sm leading-relaxed">{t("footer.mission")}</p>
          </div>

          <nav aria-label={t("footer.explore")}>
            <h2 className="mb-4 text-sm font-semibold uppercase tracking-widest text-white">
              {t("footer.explore")}
            </h2>
            <ul className="space-y-3">
              {explore.map((item) => (
                <li key={item.href}>
                  <Link href={item.href} className="text-sm transition-colors hover:text-white">
                    {item.label}
                  </Link>
                </li>
              ))}
            </ul>
          </nav>

          <nav aria-label={t("footer.account")}>
            <h2 className="mb-4 text-sm font-semibold uppercase tracking-widest text-white">
              {t("footer.account")}
            </h2>
            <ul className="space-y-3">
              <li>
                <Link href="/sign-in" className="text-sm transition-colors hover:text-white">
                  {t("ctaSecondary")}
                </Link>
              </li>
              <li>
                <Link href="/sign-up" className="text-sm transition-colors hover:text-white">
                  {tAuth("signUp")}
                </Link>
              </li>
              <li>
                <Link
                  href="/onboarding/therapist"
                  className="text-sm transition-colors hover:text-white"
                >
                  {t("footer.joinNetwork")}
                </Link>
              </li>
              <li>
                <Link href="/admin" className="text-sm transition-colors hover:text-white">
                  {t("footer.adminPanel")}
                </Link>
              </li>
            </ul>
          </nav>
        </div>

        <div className="flex flex-col items-center justify-between gap-3 border-t border-white/10 pt-6 md:flex-row">
          <p className="text-xs leading-relaxed">
            {t("crisisNotice")}{" "}
            <Link href="/urgent-help" className="font-semibold text-white underline underline-offset-4">
              {t("footer.urgentHelp")}
            </Link>
          </p>
          <nav aria-label={t("footer.legal")} className="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 text-xs">
            <Link href="/contact" className="transition-colors hover:text-white">
              {t("footer.contact")}
            </Link>
            <Link href="/privacy" className="transition-colors hover:text-white">
              {t("footer.privacy")}
            </Link>
            <Link href="/terms" className="transition-colors hover:text-white">
              {t("footer.terms")}
            </Link>
            <Link href="/imprint" className="transition-colors hover:text-white">
              {t("footer.imprint")}
            </Link>
            <span>{t("footer.rights", { year })}</span>
          </nav>
        </div>
      </div>
    </footer>
  );
}
