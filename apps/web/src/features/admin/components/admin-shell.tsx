"use client";

import { useEffect, useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Link, usePathname } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { SignOutButton } from "@/components/sign-out-button";
import { IconClose, IconMenu } from "@/components/icons";
import { ADMIN_NAV, type NavBadges } from "../nav";
import { isActive } from "../nav-match";

type ShellUser = { name: string; role: "admin" | "super_admin" };

/**
 * The cockpit frame: a fixed sidebar on desktop that becomes a drawer below
 * `lg`, and a slim top bar carrying the locale switch, who is signed in, and
 * sign-out. Pages render into `children`; the navigation itself is data in
 * `../nav`. Logical properties throughout so the whole frame mirrors in RTL.
 */
export function AdminShell({
  user,
  badges,
  children,
}: {
  user: ShellUser;
  badges: NavBadges;
  children: React.ReactNode;
}) {
  const t = useTranslations("Admin");
  const tBrand = useTranslations("Landing");
  const locale = useLocale();
  const [open, setOpen] = useState(false);
  const menuButton = useRef<HTMLButtonElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);

  // The drawer is a dialog: Escape closes it, focus moves in and returns.
  useEffect(() => {
    if (!open) return;
    const trigger = menuButton.current;
    closeButton.current?.focus();
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("keydown", onKey);
      trigger?.focus();
    };
  }, [open]);

  const logo = (
    <Link href="/admin" aria-label={t("panelTitle")} className="inline-flex items-center">
      <BrandLogo locale={locale} alt={tBrand("brand")} className="h-9 w-auto" />
    </Link>
  );

  return (
    <div className="min-h-dvh bg-canvas text-ink lg:grid lg:grid-cols-[16rem_minmax(0,1fr)]">
      <a
        href="#admin-main"
        className="sr-only rounded-btn bg-surface px-4 py-2 text-sm font-semibold focus:not-sr-only focus:fixed focus:start-4 focus:top-4 focus:z-50"
      >
        {t("shell.skip")}
      </a>

      <aside className="hidden border-e border-line bg-surface lg:block">
        <div className="sticky top-0 flex h-dvh flex-col gap-6 overflow-y-auto px-4 py-5">
          <div className="px-2">{logo}</div>
          <SidebarNav badges={badges} />
        </div>
      </aside>

      {open && (
        <div className="fixed inset-0 z-40 lg:hidden">
          <button
            type="button"
            tabIndex={-1}
            aria-hidden
            onClick={() => setOpen(false)}
            className="absolute inset-0 bg-band/60"
          />
          <aside
            role="dialog"
            aria-modal="true"
            aria-label={t("nav.label")}
            className="absolute inset-y-0 start-0 flex w-72 max-w-[85vw] flex-col gap-6 overflow-y-auto border-e border-line bg-surface px-4 py-5"
          >
            <div className="flex items-center justify-between gap-3 px-2">
              {logo}
              <button
                ref={closeButton}
                type="button"
                onClick={() => setOpen(false)}
                aria-label={t("shell.closeMenu")}
                className="rounded-btn p-2 text-mist transition hover:bg-canvas hover:text-ink"
              >
                <IconClose size={20} />
              </button>
            </div>
            <SidebarNav badges={badges} onNavigate={() => setOpen(false)} />
          </aside>
        </div>
      )}

      <div className="flex min-w-0 flex-col">
        <header className="sticky top-0 z-30 flex h-16 items-center gap-3 border-b border-line bg-canvas px-4 sm:px-8">
          <button
            ref={menuButton}
            type="button"
            onClick={() => setOpen(true)}
            aria-expanded={open}
            aria-label={t("shell.openMenu")}
            className="rounded-btn p-2 text-ink transition hover:bg-surface lg:hidden"
          >
            <IconMenu size={22} />
          </button>
          <div className="lg:hidden">{logo}</div>

          <div className="ms-auto flex items-center gap-3">
            <div className="hidden text-end leading-tight sm:block">
              <p className="max-w-48 truncate text-sm font-semibold">{user.name}</p>
              <p className="text-xs text-mist">
                {t(user.role === "super_admin" ? "shell.role.superAdmin" : "shell.role.admin")}
              </p>
            </div>
            <LocaleSwitcher />
            <SignOutButton />
          </div>
        </header>

        <main id="admin-main" className="mx-auto w-full max-w-6xl flex-1 px-5 py-8 sm:px-8 lg:py-10">
          {children}
        </main>
      </div>
    </div>
  );
}

function SidebarNav({ badges, onNavigate }: { badges: NavBadges; onNavigate?: () => void }) {
  const t = useTranslations("Admin");
  const locale = useLocale();
  const pathname = usePathname();
  const num = new Intl.NumberFormat(locale);

  return (
    <nav aria-label={t("nav.label")} className="flex flex-col gap-6">
      {ADMIN_NAV.map((section) => (
        <div key={section.title}>
          <p className="eyebrow px-3">{t(section.title)}</p>
          <ul className="mt-2 flex flex-col gap-0.5">
            {section.items.map((item) => {
              const active = isActive(item, pathname);
              const Icon = item.icon;
              const count = item.badge ? badges[item.badge] : 0;
              return (
                <li key={item.href}>
                  <Link
                    href={item.href}
                    onClick={onNavigate}
                    aria-current={active ? "page" : undefined}
                    className={`flex items-center gap-3 rounded-btn px-3 py-2 text-sm transition-colors ${
                      active
                        ? "bg-brand-tint font-semibold text-ink"
                        : "font-medium text-mist hover:bg-canvas hover:text-ink"
                    }`}
                  >
                    <Icon size={18} className={active ? "text-brand-deep" : ""} />
                    <span className="min-w-0 flex-1 truncate">{t(item.label)}</span>
                    {count > 0 && (
                      <span className="rounded-full bg-brand-tint-deep px-2 py-0.5 text-xs font-semibold text-ink">
                        {num.format(count)}
                      </span>
                    )}
                  </Link>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </nav>
  );
}
