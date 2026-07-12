"use client";

import { useLocale, useTranslations } from "next-intl";
import { Link, usePathname } from "@/i18n/navigation";
import { routing } from "@/i18n/routing";

type LocaleSwitcherProps = {
  tone?: "default" | "onDark";
};

export function LocaleSwitcher({ tone = "default" }: LocaleSwitcherProps) {
  const locale = useLocale();
  const pathname = usePathname();
  const t = useTranslations("LocaleSwitcher");
  const onDark = tone === "onDark";

  return (
    <nav
      aria-label={t("label")}
      className={`flex items-center gap-0.5 rounded-full border p-0.5 text-sm ${
        onDark ? "border-on-band/35" : "border-line"
      }`}
    >
      {routing.locales.map((l) => (
        <Link
          key={l}
          href={pathname}
          locale={l}
          className={`rounded-full px-3 py-1.5 font-medium transition ${
            l === locale
              ? onDark
                ? "bg-on-band text-band"
                : "bg-ink text-canvas"
              : onDark
                ? "text-on-band/75 hover:text-on-band"
                : "text-mist hover:text-ink"
          }`}
        >
          {t(l)}
        </Link>
      ))}
    </nav>
  );
}
