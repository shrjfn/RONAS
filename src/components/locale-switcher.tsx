"use client";

import { useLocale, useTranslations } from "next-intl";
import { Link, usePathname } from "@/i18n/navigation";
import { routing } from "@/i18n/routing";

export function LocaleSwitcher() {
  const locale = useLocale();
  const pathname = usePathname();
  const t = useTranslations("LocaleSwitcher");

  return (
    <nav
      aria-label={t("label")}
      className="flex items-center gap-0.5 rounded-full border border-line p-0.5 text-sm"
    >
      {routing.locales.map((l) => (
        <Link
          key={l}
          href={pathname}
          locale={l}
          className={`rounded-full px-3 py-1 font-medium transition ${
            l === locale ? "bg-ink text-canvas" : "text-mist hover:text-ink"
          }`}
        >
          {t(l)}
        </Link>
      ))}
    </nav>
  );
}
