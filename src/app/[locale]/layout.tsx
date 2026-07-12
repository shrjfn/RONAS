import type { Metadata } from "next";
import { Figtree, Vazirmatn, Markazi_Text, Newsreader } from "next/font/google";
import { NextIntlClientProvider, hasLocale } from "next-intl";
import { setRequestLocale } from "next-intl/server";
import { notFound } from "next/navigation";
import { routing } from "@/i18n/routing";
import "../globals.css";

// Latin body face: Figtree — a warm humanist sans that reads friendly and calm.
const figtree = Figtree({
  variable: "--font-body",
  subsets: ["latin"],
});

const vazirmatn = Vazirmatn({
  variable: "--font-vazirmatn",
  subsets: ["arabic", "latin"],
});

// Latin display face: Newsreader — a warm, low-drama editorial serif with a
// true italic used for the emphasised word in headlines.
const newsreader = Newsreader({
  variable: "--font-display",
  subsets: ["latin"],
  style: ["normal", "italic"],
});

// Persian display fallback — Newsreader has no Arabic script, so fa headlines
// fall through to Markazi Text (Persian letterform heritage, designed by
// Borna Izadpanah), then Vazirmatn.
const markazi = Markazi_Text({
  variable: "--font-markazi",
  subsets: ["arabic", "latin"],
  weight: ["500", "600", "700"],
});

export const metadata: Metadata = {
  title: "RONAS",
  description:
    "Culturally grounded online therapy for the Persian-speaking diaspora. Licensed Persian-speaking therapists, any time zone.",
};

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
      className={`${figtree.variable} ${newsreader.variable} ${vazirmatn.variable} ${markazi.variable} h-full antialiased`}
    >
      <body className={`min-h-full flex flex-col ${fontClass}`}>
        <div className="stains" aria-hidden />
        <NextIntlClientProvider>{children}</NextIntlClientProvider>
      </body>
    </html>
  );
}
