"use client";

import { useEffect, useRef, useState } from "react";
import { AnimatePresence, motion, useReducedMotion, useScroll } from "motion/react";
import { useTranslations } from "next-intl";
import { Link, usePathname } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { UserMenu } from "@/components/user-menu";
import { apiFetch } from "@/lib/api";
import type { SessionUser } from "@/features/account/types";

type SiteHeaderProps = {
  locale: string;
  /**
   * `overlay` floats the bar transparently over the landing hero until you
   * scroll. `solid` is for pages that open on the cream ground — white type on
   * cream would be invisible there.
   */
  variant?: "overlay" | "solid";
  user?: SessionUser | null;
};

/*
  The masthead rides transparently over the hero photograph, then settles into
  a cream bar with a blur and a hairline shadow once the hero is behind you.
  It also retracts while you scroll down and returns the moment you scroll up,
  so long sections read without a bar hanging over them.
*/
export function SiteHeader({ locale, variant = "overlay", user }: SiteHeaderProps) {
  const t = useTranslations("Landing");
  const tBlog = useTranslations("Blog");
  const pathname = usePathname();
  const { scrollY } = useScroll();
  const reduce = useReducedMotion();

  const overlay = variant === "overlay";
  const [open, setOpen] = useState(false);
  const [solid, setSolid] = useState(!overlay);
  const [retracted, setRetracted] = useState(false);
  // Pages that know the session pass `user`; the others (static pages) ask
  // the API once here.
  const [fetchedUser, setFetchedUser] = useState<SessionUser | null | undefined>(undefined);
  const currentUser = user !== undefined ? user : fetchedUser;
  const lastY = useRef(0);

  useEffect(() => {
    if (user !== undefined) return;
    let active = true;
    apiFetch<{ user: SessionUser | null }>("/api/v1/auth/session").then((res) => {
      if (active) {
        setFetchedUser(res.ok ? res.user : null);
      }
    });
    return () => {
      active = false;
    };
  }, [user]);

  useEffect(() => {
    lastY.current = scrollY.get();
    return scrollY.on("change", (y) => {
      setSolid(!overlay || y > 60);
      setRetracted(y > lastY.current && y > 160);
      lastY.current = y;
    });
  }, [scrollY, overlay]);

  // Section links are anchors on the landing page and cross-route links
  // everywhere else — a bare `#why` from an article would scroll to nothing.
  const onLanding = pathname === "/";
  const section = (hash: string) => (onLanding ? hash : `/${hash}`);

  const links = [
    { href: section("#why"), label: t("featuresEyebrow") },
    { href: section("#how"), label: t("ctaExplore") },
    { href: section("#therapists"), label: t("therapists.eyebrow") },
    { href: section("#pricing"), label: t("pricing.eyebrow") },
    { href: "/blog", label: tBlog("nav") },
  ];

  const onCream = solid || open;

  return (
    <motion.header
      className="fixed inset-x-0 top-0 z-50"
      animate={{
        y: retracted && !open ? "-100%" : "0%",
        backgroundColor: onCream ? "var(--canvas)" : "rgba(0,0,0,0)",
        boxShadow: solid ? "0 1px 32px rgba(17,29,18,0.08)" : "0 0 0 rgba(0,0,0,0)",
      }}
      style={{ backdropFilter: solid ? "blur(12px)" : undefined }}
      transition={reduce ? { duration: 0 } : { duration: 0.35, ease: [0.25, 0.46, 0.45, 0.94] }}
    >
      <div className="relative mx-auto flex h-20 w-full max-w-7xl items-center justify-between px-5 sm:px-6 lg:h-24">
        <Link href="/" className="relative z-10 shrink-0">
          <BrandLogo
            locale={locale}
            alt={t("brand")}
            tone={onCream ? "default" : "onDark"}
            priority
            className="h-11 w-auto transition-opacity duration-300 sm:h-14"
          />
        </Link>

        {/* Dead-centred nav: a full-width, non-interactive layer that centres
            its contents, so it lands in the same place under LTR and RTL */}
        <nav
          aria-label={t("mainNavLabel")}
          className="pointer-events-none absolute inset-0 hidden items-center justify-center lg:flex"
        >
          <ul className="pointer-events-auto flex items-center gap-5 lg:gap-7">
            {links.map((link) => {
              const className = `group relative text-sm font-medium tracking-[0.6px] transition-colors duration-300 ${
                onCream ? "text-ink hover:text-brand-deep" : "text-white/90 hover:text-white"
              }`;
              const rule = (
                <span
                  aria-hidden
                  className={`absolute inset-x-0 -bottom-1.5 block h-px origin-center scale-x-0 transition-transform duration-300 group-hover:scale-x-100 ${
                    onCream ? "bg-brand" : "bg-white"
                  }`}
                />
              );

              return (
                <li key={link.href}>
                  {link.href.startsWith("#") ? (
                    <a href={link.href} className={className}>
                      {link.label}
                      {rule}
                    </a>
                  ) : (
                    <Link href={link.href} className={className}>
                      {link.label}
                      {rule}
                    </Link>
                  )}
                </li>
              );
            })}
          </ul>
        </nav>

        <div className="relative z-10 flex shrink-0 items-center gap-2 sm:gap-3">
          <LocaleSwitcher tone={onCream ? "default" : "onDark"} />
          {currentUser ? (
            <UserMenu user={currentUser} tone={onCream ? "default" : "onDark"} />
          ) : (
            <Link
              href="/sign-in"
              className={`hidden rounded-btn border px-4 py-1.5 text-sm font-medium leading-5 transition-colors xl:inline-block ${
                onCream
                  ? "border-line text-mist hover:border-ink/30 hover:text-ink"
                  : "border-white/30 text-white/80 hover:border-white/60 hover:text-white"
              }`}
            >
              {t("ctaSecondary")}
            </Link>
          )}
          <button
            type="button"
            onClick={() => setOpen((v) => !v)}
            aria-expanded={open}
            aria-label={open ? t("menuClose") : t("menuOpen")}
            className={`flex h-6 w-6 flex-col items-center justify-center gap-[5px] transition-colors lg:hidden ${
              onCream ? "text-ink" : "text-white"
            }`}
          >
            <span
              className={`block h-[2px] w-6 rounded-full bg-current transition-transform duration-300 ${
                open ? "translate-y-[7px] rotate-45" : ""
              }`}
            />
            <span
              className={`block h-[2px] w-6 rounded-full bg-current transition-all duration-300 ${
                open ? "scale-x-0 opacity-0" : ""
              }`}
            />
            <span
              className={`block h-[2px] w-6 rounded-full bg-current transition-transform duration-300 ${
                open ? "-translate-y-[7px] -rotate-45" : ""
              }`}
            />
          </button>
        </div>
      </div>

      <AnimatePresence>
        {open ? (
          <motion.div
            initial={{ opacity: 0, height: 0 }}
            animate={{ opacity: 1, height: "auto" }}
            exit={{ opacity: 0, height: 0 }}
            transition={reduce ? { duration: 0 } : { duration: 0.3 }}
            className="overflow-hidden border-t border-line bg-canvas lg:hidden"
          >
            <div className="flex flex-col gap-4 px-5 py-5">
              {links.map((link) =>
                link.href.startsWith("#") ? (
                  <a
                    key={link.href}
                    href={link.href}
                    onClick={() => setOpen(false)}
                    className="text-base font-medium tracking-[0.6px] text-ink"
                  >
                    {link.label}
                  </a>
                ) : (
                  <Link
                    key={link.href}
                    href={link.href}
                    onClick={() => setOpen(false)}
                    className="text-base font-medium tracking-[0.6px] text-ink"
                  >
                    {link.label}
                  </Link>
                )
              )}
              {currentUser ? (
                <div className="flex flex-col gap-2.5 rounded-card border border-line bg-surface p-3 mt-1">
                  <div className="flex items-center gap-2.5">
                    <span className="flex size-7 items-center justify-center rounded-full bg-brand font-semibold text-xs text-on-brand shrink-0">
                      {currentUser.name?.[0]?.toUpperCase() ?? "U"}
                    </span>
                    <div className="min-w-0">
                      <p className="text-sm font-semibold truncate text-ink">{currentUser.name}</p>
                      <p className="text-xs text-mist truncate" dir="ltr">{currentUser.email}</p>
                    </div>
                  </div>
                  <div className="flex flex-col gap-1.5 border-t border-line pt-2 text-sm">
                    <Link
                      href={currentUser.role === "admin" || currentUser.role === "super_admin" ? "/admin" : "/dashboard"}
                      onClick={() => setOpen(false)}
                      className="font-medium text-brand-deep hover:underline"
                    >
                      {currentUser.role === "admin" || currentUser.role === "super_admin" ? t("adminPanel") : t("dashboard")}
                    </Link>
                    <Link
                      href="/dashboard/profile"
                      onClick={() => setOpen(false)}
                      className="font-medium text-mist hover:text-ink"
                    >
                      {t("profile")}
                    </Link>
                  </div>
                </div>
              ) : (
                <Link
                  href="/sign-in"
                  onClick={() => setOpen(false)}
                  className="text-base font-medium tracking-[0.6px] text-mist"
                >
                  {t("ctaSecondary")}
                </Link>
              )}
              <Link
                href="/onboarding"
                onClick={() => setOpen(false)}
                className="btn btn-primary mt-1 px-5 py-3 text-sm"
              >
                {t("ctaPrimary")}
              </Link>
            </div>
          </motion.div>
        ) : null}
      </AnimatePresence>
    </motion.header>
  );
}
