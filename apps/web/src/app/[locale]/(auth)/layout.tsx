import { ScopedMessages } from "@/i18n/scoped-messages";
import { getLocale, getTranslations } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { IconArrow } from "@/components/icons";

export default async function AuthLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const locale = await getLocale();
  const t = await getTranslations("Auth");
  const tLanding = await getTranslations("Landing");
  const isRtl = locale === "fa";

  return (
    <ScopedMessages route="(auth)">
      <main className="grid min-h-dvh bg-canvas text-ink lg:grid-cols-2">
        <div className="flex flex-col px-5 py-6 sm:px-8">
          {/* The brand panel (and its logo link home) is hidden below lg, so the
              way out of the auth flow lives here — reachable at every size. */}
          <div className="flex items-center justify-between gap-4">
            <Link href="/" className="lg:hidden" aria-label={tLanding("brand")}>
              <BrandLogo locale={locale} alt={tLanding("brand")} className="h-8 w-auto" />
            </Link>
            <Link
              href="/"
              className="ms-auto inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-sm font-medium text-mist transition hover:bg-surface hover:text-ink"
            >
              <IconArrow direction={isRtl ? "end" : "start"} size={16} />
              {t("backToHome")}
            </Link>
          </div>
          <div className="flex flex-1 items-center justify-center py-10">{children}</div>
        </div>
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
          {/* Kept to a single line: the notice reads as one uninterrupted sentence,
              shrinking rather than wrapping as the panel narrows. */}
          <p className="whitespace-nowrap text-[clamp(0.5rem,0.82vw,0.8125rem)] opacity-70">
            {tLanding("crisisNotice")}
          </p>
        </aside>
      </main>
    </ScopedMessages>
  );
}
