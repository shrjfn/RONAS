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
      className={`flex items-center gap-0.5 rounded-btn border p-0.5 text-xs ${
        onDark ? "border-white/30" : "border-line"
      }`}
    >
      {routing.locales.map((l) => (
        <Link
          key={l}
          href={pathname}
          locale={l}
          className={`rounded-btn px-2.5 py-1.5 font-medium uppercase tracking-wider transition ${
            l === locale
              ? onDark
                ? "bg-white text-band"
                : "bg-ink text-canvas"
              : onDark
                ? "text-white/70 hover:text-white"
                : "text-mist hover:text-ink"
          }`}
        >
          <span aria-hidden>{l}</span>
          <span className="sr-only">{t(l)}</span>
        </Link>
      ))}
    </nav>
  );
}
