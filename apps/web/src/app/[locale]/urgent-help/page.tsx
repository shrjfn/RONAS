import type { Metadata } from "next";
import { getTranslations, setRequestLocale } from "next-intl/server";
import type { Locale } from "@/i18n/routing";
import { routing } from "@/i18n/routing";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { getSessionUser } from "@/lib/session";
import { EmergencyResources } from "@/features/safety/components/emergency-resources";

type Props = { params: Promise<{ locale: Locale }> };

export function generateStaticParams() {
  return routing.locales.map((locale) => ({ locale }));
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { locale } = await params;
  const t = await getTranslations({ locale, namespace: "Safety.urgent" });
  return {
    title: `${t("title")} — RONAS`,
    description: t("lede"),
    alternates: {
      canonical: `/${locale}/urgent-help`,
      languages: Object.fromEntries(routing.locales.map((l) => [l, `/${l}/urgent-help`])),
    },
  };
}

/** One page, linked from the footer, that only lists where to get help now. */
export default async function UrgentHelpPage({ params }: Props) {
  const { locale } = await params;
  setRequestLocale(locale);
  const t = await getTranslations("Safety.urgent");
  const user = await getSessionUser();

  return (
    <>
      <SiteHeader locale={locale} variant="solid" user={user} />
      <main className="mx-auto max-w-2xl px-5 pb-20 pt-28 sm:px-8 lg:pt-32">
        <h1 className="display text-4xl font-bold">{t("title")}</h1>
        <p className="mt-4 text-lg text-mist">{t("lede")}</p>
        <EmergencyResources className="mt-8" />
        <div className="mt-8 space-y-3 text-sm leading-relaxed text-mist">
          <p>{t("notCrisisService")}</p>
          <p>{t("ifUnsafe")}</p>
        </div>
      </main>
      <SiteFooter locale={locale} />
    </>
  );
}
