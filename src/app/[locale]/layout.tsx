import type { Metadata } from "next";
import { Geist, Vazirmatn, Epilogue } from "next/font/google";
import { NextIntlClientProvider, hasLocale } from "next-intl";
import { setRequestLocale } from "next-intl/server";
import { notFound } from "next/navigation";
import { routing } from "@/i18n/routing";
import "../globals.css";

const geistSans = Geist({
  variable: "--font-geist-sans",
  subsets: ["latin"],
});

const vazirmatn = Vazirmatn({
  variable: "--font-vazirmatn",
  subsets: ["arabic", "latin"],
});

// Humanist sans display (Latin) for headings — the warm, confident voice of the
// "First Light" system. Persian headings stay in Vazirmatn.
const epilogue = Epilogue({
  variable: "--font-display",
  subsets: ["latin"],
  weight: ["500", "600", "700"],
});

export const metadata: Metadata = {
  title: "Roshan Mind",
  description:
    "Culturally grounded online therapy for the Persian-speaking diaspora. Licensed Farsi-speaking therapists, any time zone.",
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
  const fontClass = locale === "fa" ? "font-[family-name:var(--font-vazirmatn)]" : "font-[family-name:var(--font-geist-sans)]";

  return (
    <html
      lang={locale}
      dir={dir}
      className={`${geistSans.variable} ${vazirmatn.variable} ${epilogue.variable} h-full antialiased`}
    >
      <body className={`min-h-full flex flex-col ${fontClass}`}>
        <div className="stains" aria-hidden />
        <NextIntlClientProvider>{children}</NextIntlClientProvider>
      </body>
    </html>
  );
}
