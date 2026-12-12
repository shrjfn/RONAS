import { getLocale, getTranslations } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import { SiteHeader } from "@/components/site-header";
import { getSessionUser } from "@/lib/session";

/**
 * The localized 404 (audit F-36). Unknown paths reach it through `[...rest]`.
 *
 * Next embeds this tree in the React payload of every page under the locale
 * layout (it is that layout's not-found boundary), so it stays small: the
 * header for navigation, no footer. A footer here added about 4.5 KB to every
 * page.
 */
export default async function NotFound() {
  const locale = await getLocale();
  const t = await getTranslations("Meta");
  const user = await getSessionUser();

  return (
    <>
      <SiteHeader locale={locale} variant="solid" user={user} />
      <main className="mx-auto min-h-[70vh] w-full max-w-2xl flex-1 px-5 pb-20 pt-28 sm:px-8 lg:pt-32">
        <p className="eyebrow">404</p>
        <h1 className="display mt-3 text-4xl font-bold">{t("notFoundTitle")}</h1>
        <p className="mt-4 text-lg text-mist">{t("notFoundBody")}</p>
        <div className="mt-8 flex flex-wrap items-center gap-4">
          <Link href="/" className="btn btn-primary px-6 py-2.5">
            {t("notFoundHome")}
          </Link>
          <Link href="/urgent-help" className="text-sm font-medium text-brand underline underline-offset-4">
            {t("notFoundHelp")}
          </Link>
        </div>
      </main>
    </>
  );
}
