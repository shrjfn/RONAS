import type { Metadata } from "next";
import { Inter, Vazirmatn, Markazi_Text, Playfair_Display } from "next/font/google";
import { hasLocale } from "next-intl";
import { getTranslations, setRequestLocale } from "next-intl/server";
import { notFound } from "next/navigation";
import { routing } from "@/i18n/routing";
import { ScopedMessages } from "@/i18n/scoped-messages";
import { siteOrigin } from "@/lib/metadata";
import "../globals.css";

// Latin body face: Inter — a neutral grotesque that stays out of the serif's
// way and holds up at the small letterspaced sizes used for labels.
const inter = Inter({
  variable: "--font-body",
  subsets: ["latin"],
});

const vazirmatn = Vazirmatn({
  variable: "--font-vazirmatn",
  subsets: ["arabic", "latin"],
});

// Latin display face: Playfair Display — a high-contrast editorial serif set
// bold for headlines, with a true italic for the emphasised phrase.
const playfair = Playfair_Display({
  variable: "--font-display",
  subsets: ["latin"],
  style: ["normal", "italic"],
});

// Persian display fallback — Playfair has no Arabic script, so fa headlines
// fall through to Markazi Text (Persian letterform heritage, designed by
// Borna Izadpanah), then Vazirmatn.
const markazi = Markazi_Text({
  variable: "--font-markazi",
  subsets: ["arabic", "latin"],
  weight: ["400", "500", "600", "700"],
});

/**
 * Localized defaults (audit F-36). A page sets its own title, which the
 * template suffixes with the brand, and its own canonical and hreflang links
 * (`lib/metadata.ts`).
 */
export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const { locale } = await params;
  const known = hasLocale(routing.locales, locale) ? locale : routing.defaultLocale;
  const t = await getTranslations({ locale: known, namespace: "Meta" });
  const brand = (await getTranslations({ locale: known, namespace: "Landing" }))("brand");
  return {
    metadataBase: new URL(await siteOrigin()),
    title: { default: t("title"), template: t("titleTemplate") },
    description: t("description"),
    applicationName: brand,
    openGraph: {
      siteName: brand,
      type: "website",
      locale: known === "fa" ? "fa_IR" : "en_US",
      title: t("title"),
      description: t("description"),
    },
  };
}

export function generateStaticParams() {
  return routing.locales.map((locale) => ({ locale }));
}

export default async function LocaleLayout({
  children,
  params,
}: Readonly<{
  children: React.ReactNode;
  params: Promise<{ locale: string }>;
}>) {
  const { locale } = await params;
  if (!hasLocale(routing.locales, locale)) {
    notFound();
  }
  setRequestLocale(locale);

  const dir = locale === "fa" ? "rtl" : "ltr";
  const fontClass = locale === "fa" ? "font-[family-name:var(--font-vazirmatn)]" : "font-[family-name:var(--font-body)]";

  return (
    <html
      lang={locale}
      dir={dir}
      className={`${inter.variable} ${playfair.variable} ${vazirmatn.variable} ${markazi.variable} h-full antialiased`}
    >
      <body className={`min-h-full flex flex-col ${fontClass}`}>
        <ScopedMessages route="public">{children}</ScopedMessages>
      </body>
    </html>
  );
}
