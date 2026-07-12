import { getLocale, getTranslations } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";

export default async function AuthLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const locale = await getLocale();
  const t = await getTranslations("Auth");
  const tLanding = await getTranslations("Landing");

  return (
    <main className="grid min-h-dvh bg-canvas text-ink lg:grid-cols-2">
      <div className="flex items-center justify-center px-5 py-16 sm:px-8">{children}</div>
      <aside className="hidden bg-band text-on-band lg:flex lg:flex-col lg:justify-between lg:p-12">
        <Link href="/">
          <BrandLogo
            locale={locale}
            alt={tLanding("brand")}
            tone="onDark"
            className="h-14 w-auto"
          />
        </Link>
        <p className="display max-w-md text-balance text-4xl/[1.15] font-bold">{t("panelLine")}</p>
        <p className="max-w-sm text-sm opacity-70">{tLanding("crisisNotice")}</p>
      </aside>
    </main>
  );
}
