"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Link, usePathname, useRouter } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { SignOutButton } from "@/components/sign-out-button";
import { IconClose, IconKey, IconMenu } from "@/components/icons";
import { ADMIN_NAV, type NavBadges, type NavItem } from "../nav";
import { isActive } from "../nav-match";

type ShellUser = { name: string; role: "admin" | "super_admin" };

/**
 * The cockpit frame: a fixed sidebar on desktop that becomes a drawer below
 * `lg`, and a slim top bar with a "jump to" palette (Ctrl/⌘ K), the locale
 * switch, and sign-out. The signed-in person and their role sit at the foot
 * of the sidebar; the super admin is marked everywhere, because what they do
 * skips the workflow rules and is logged. Navigation is data in `../nav`.
 * Logical properties throughout so the frame mirrors in RTL.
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
  const [palette, setPalette] = useState(false);
  const menuButton = useRef<HTMLButtonElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);
  const superAdmin = user.role === "super_admin";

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

  // Ctrl/⌘ K opens the palette from anywhere in the cockpit.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setPalette(true);
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  const logo = (
    <Link href="/admin" aria-label={t("panelTitle")} className="inline-flex items-center gap-3">
      <BrandLogo locale={locale} alt={tBrand("brand")} className="h-8 w-auto" />
      <span className="rounded-full border border-line px-2 py-0.5 text-xs font-semibold text-mist">
        {t("shell.adminTag")}
      </span>
    </Link>
  );

  const initials = user.name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0])
    .join("")
    .toUpperCase();

  const account = (
    <div className="rounded-card border border-line bg-canvas p-3">
      <div className="flex items-center gap-3">
        <span
          aria-hidden
          className={`flex size-9 shrink-0 items-center justify-center rounded-full text-sm font-semibold ${
            superAdmin ? "bg-band text-on-band" : "bg-brand-tint text-ink"
          }`}
        >
          {initials || "·"}
        </span>
        <div className="min-w-0 flex-1 leading-tight">
          <p className="truncate text-sm font-semibold text-ink">{user.name}</p>
          <p className="mt-0.5 text-xs text-mist">
            {t(superAdmin ? "shell.role.superAdmin" : "shell.role.admin")}
          </p>
        </div>
      </div>
      {superAdmin && (
        <p className="mt-3 flex items-start gap-2 text-xs leading-relaxed text-mist">
          <IconKey size={14} className="mt-0.5 shrink-0 text-brand-deep" />
          {t("shell.superAdminHint")}
        </p>
      )}
      <div className="mt-3 flex items-center justify-between gap-2 border-t border-line pt-3">
        <LocaleSwitcher />
        <SignOutButton />
      </div>
    </div>
  );

  return (
    <div className="min-h-dvh bg-canvas text-ink lg:grid lg:grid-cols-[17rem_minmax(0,1fr)]">
      <a
        href="#admin-main"
        className="sr-only rounded-btn bg-surface px-4 py-2 text-sm font-semibold focus:not-sr-only focus:fixed focus:start-4 focus:top-4 focus:z-50"
      >
        {t("shell.skip")}
      </a>

      <aside className="hidden border-e border-line bg-surface lg:block">
        <div className="sticky top-0 flex h-dvh flex-col gap-5 px-4 py-5">
          <div className="px-2">{logo}</div>
          <div className="-mx-2 min-h-0 flex-1 overflow-y-auto px-2">
            <SidebarNav badges={badges} />
          </div>
          {account}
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
            className="absolute inset-y-0 start-0 flex w-80 max-w-[88vw] flex-col gap-5 border-e border-line bg-surface px-4 py-5"
          >
            <div className="flex items-center justify-between gap-3 px-2">
              {logo}
              <button
                ref={closeButton}
                type="button"
                onClick={() => setOpen(false)}
                aria-label={t("shell.closeMenu")}
                className="inline-flex size-11 items-center justify-center rounded-btn text-mist transition hover:bg-canvas hover:text-ink"
              >
                <IconClose size={20} />
              </button>
            </div>
            <div className="min-h-0 flex-1 overflow-y-auto">
              <SidebarNav badges={badges} onNavigate={() => setOpen(false)} />
            </div>
            {account}
          </aside>
        </div>
      )}

      <div className="flex min-w-0 flex-col">
        <header className="sticky top-0 z-30 flex h-16 items-center gap-3 border-b border-line bg-canvas/95 px-4 backdrop-blur sm:px-8">
          <button
            ref={menuButton}
            type="button"
            onClick={() => setOpen(true)}
            aria-expanded={open}
            aria-label={t("shell.openMenu")}
            className="inline-flex size-11 items-center justify-center rounded-btn text-ink transition hover:bg-surface lg:hidden"
          >
            <IconMenu size={22} />
          </button>
          <div className="hidden sm:block lg:hidden">{logo}</div>

          <button
            type="button"
            onClick={() => setPalette(true)}
            className="ms-auto inline-flex h-11 min-w-0 items-center gap-3 rounded-btn border border-line bg-surface px-3 text-sm text-mist transition hover:border-line-strong hover:text-ink sm:w-72 lg:ms-0"
          >
            <SearchGlyph />
            <span className="truncate">{t("shell.jumpTo")}</span>
            <kbd className="ms-auto hidden rounded border border-line bg-canvas px-1.5 py-0.5 font-sans text-xs text-mist sm:inline" dir="ltr">
              {t("shell.jumpShortcut")}
            </kbd>
          </button>

          <div className="flex items-center gap-3 lg:ms-auto">
            {superAdmin && (
              <span className="pill pill-brand hidden md:inline-flex" title={t("shell.superAdminHint")}>
                <IconKey size={14} />
                {t("shell.superAdminChip")}
              </span>
            )}
            <div className="hidden text-end leading-tight sm:block lg:hidden">
              <p className="max-w-40 truncate text-sm font-semibold">{user.name}</p>
              <p className="text-xs text-mist">
                {t(superAdmin ? "shell.role.superAdmin" : "shell.role.admin")}
              </p>
            </div>
          </div>
        </header>

        <main id="admin-main" className="mx-auto w-full max-w-7xl flex-1 px-5 py-8 sm:px-8 lg:py-10">
          {children}
        </main>
      </div>

      {palette && <JumpPalette onClose={() => setPalette(false)} />}
    </div>
  );
}

function SearchGlyph() {
  return (
    <svg aria-hidden viewBox="0 0 20 20" className="size-4 shrink-0" fill="none" stroke="currentColor" strokeWidth="1.8">
      <circle cx="9" cy="9" r="5.5" />
      <path d="m13.2 13.2 3.3 3.3" strokeLinecap="round" />
    </svg>
  );
}

function SidebarNav({ badges, onNavigate }: { badges: NavBadges; onNavigate?: () => void }) {
  const t = useTranslations("Admin");
  const locale = useLocale();
  const pathname = usePathname();
  const num = new Intl.NumberFormat(locale);

  return (
    <nav aria-label={t("nav.label")} className="flex flex-col gap-5">
      {ADMIN_NAV.map((section) => (
        <div key={section.title}>
          <p className="px-3 text-xs font-semibold text-mist">{t(section.title)}</p>
          <ul className="mt-1.5 flex flex-col gap-0.5">
            {section.items.map((item) => {
              const active = isActive(item, pathname);
              const Icon = item.icon;
              const count = item.badge ? badges[item.badge] : 0;
              const urgent = item.badge === "safety";
              return (
                <li key={item.href}>
                  <Link
                    href={item.href}
                    onClick={onNavigate}
                    aria-current={active ? "page" : undefined}
                    target={item.external ? "_blank" : undefined}
                    className={`relative flex min-h-10 items-center gap-3 rounded-btn px-3 py-2 text-sm transition-colors ${
                      active
                        ? "bg-brand-tint font-semibold text-ink"
                        : "font-medium text-mist hover:bg-canvas hover:text-ink"
                    }`}
                  >
                    {active && <span aria-hidden className="absolute inset-y-2 start-0 w-0.5 rounded-full bg-brand" />}
                    <Icon size={18} className={active ? "text-brand-deep" : ""} />
                    <span className="min-w-0 flex-1 truncate">{t(item.label)}</span>
                    {item.external && <span className="sr-only">{t("openInNewTab")}</span>}
                    {count > 0 && (
                      <span className={`pill ${urgent ? "pill-danger" : "pill-warning"} px-2`}>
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

/**
 * Jump to any module by typing its name. A combobox over the navigation list:
 * arrows move, Enter opens, Escape closes; focus returns to the opener.
 */
function JumpPalette({ onClose }: { onClose: () => void }) {
  const t = useTranslations("Admin");
  const router = useRouter();
  const [query, setQuery] = useState("");
  const [cursor, setCursor] = useState(0);
  const input = useRef<HTMLInputElement>(null);

  const items = useMemo(() => {
    const all: { item: NavItem; section: string; label: string }[] = [];
    for (const section of ADMIN_NAV) {
      for (const item of section.items) {
        if (!item.external) all.push({ item, section: t(section.title), label: t(item.label) });
      }
    }
    const q = query.trim().toLowerCase();
    return q ? all.filter((x) => x.label.toLowerCase().includes(q) || x.section.toLowerCase().includes(q)) : all;
  }, [query, t]);

  useEffect(() => {
    const opener = document.activeElement as HTMLElement | null;
    input.current?.focus();
    return () => opener?.focus?.();
  }, []);

  const go = (href: string) => {
    onClose();
    router.push(href);
  };

  const active = Math.min(cursor, Math.max(items.length - 1, 0));

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center p-4 pt-24">
      <button
        type="button"
        tabIndex={-1}
        aria-label={t("shell.closeDialog")}
        onClick={onClose}
        className="absolute inset-0 cursor-default bg-band/60"
      />
      <div
        role="dialog"
        aria-modal="true"
        aria-label={t("shell.jumpTo")}
        className="relative w-full max-w-lg overflow-hidden rounded-card border border-line bg-surface shadow-2xl"
      >
        <div className="flex items-center gap-3 border-b border-line px-4">
          <SearchGlyph />
          <input
            ref={input}
            role="combobox"
            aria-expanded="true"
            aria-controls="jump-list"
            aria-activedescendant={items[active] ? `jump-${active}` : undefined}
            aria-label={t("shell.jumpTo")}
            placeholder={t("shell.jumpPlaceholder")}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setCursor(0);
            }}
            onKeyDown={(e) => {
              if (e.key === "Escape") onClose();
              else if (e.key === "ArrowDown") {
                e.preventDefault();
                setCursor((c) => Math.min(c + 1, items.length - 1));
              } else if (e.key === "ArrowUp") {
                e.preventDefault();
                setCursor((c) => Math.max(c - 1, 0));
              } else if (e.key === "Enter" && items[active]) {
                e.preventDefault();
                go(items[active].item.href);
              }
            }}
            className="h-14 min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-mist"
          />
        </div>
        <ul id="jump-list" role="listbox" aria-label={t("nav.label")} className="max-h-80 overflow-y-auto p-2">
          {items.length === 0 ? (
            <li className="px-3 py-6 text-center text-sm text-mist">{t("shell.jumpEmpty")}</li>
          ) : (
            items.map(({ item, section, label }, i) => {
              const Icon = item.icon;
              return (
                <li
                  key={item.href}
                  id={`jump-${i}`}
                  role="option"
                  aria-selected={i === active}
                  onMouseEnter={() => setCursor(i)}
                  onClick={() => go(item.href)}
                  className={`flex cursor-pointer items-center gap-3 rounded-btn px-3 py-2.5 text-sm ${
                    i === active ? "bg-brand-tint text-ink" : "text-mist"
                  }`}
                >
                  <Icon size={18} className={i === active ? "text-brand-deep" : ""} />
                  <span className="min-w-0 flex-1 truncate font-medium text-ink">{label}</span>
                  <span className="text-xs text-mist">{section}</span>
                </li>
              );
            })
          )}
        </ul>
      </div>
    </div>
  );
}
