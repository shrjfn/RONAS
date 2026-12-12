"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { Link, useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import type { SessionUser } from "@/features/account/types";
import {
  IconCalendar,
  IconCard,
  IconChevronDown,
  IconClock,
  IconHeartMessage,
  IconPeople,
  IconShield,
  IconUser,
} from "@/components/icons";

export type UserMenuProps = {
  user: SessionUser;
  tone?: "default" | "onDark";
};

export function UserMenu({ user, tone = "default" }: UserMenuProps) {
  const t = useTranslations("Landing");
  const tAuth = useTranslations("Auth");
  const [open, setOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const router = useRouter();

  // Close on outside click
  useEffect(() => {
    if (!open) return;
    const handleClick = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
        triggerRef.current?.focus();
      }
    };
    document.addEventListener("mousedown", handleClick);
    document.addEventListener("keydown", handleKey);
    return () => {
      document.removeEventListener("mousedown", handleClick);
      document.removeEventListener("keydown", handleKey);
    };
  }, [open]);

  const onDark = tone === "onDark";

  const handleSignOut = async () => {
    setOpen(false);
    await apiFetch("/api/v1/auth/sign-out", { method: "POST", token: "" });
    router.push("/");
    router.refresh();
  };

  const isStaff = user.role === "admin" || user.role === "super_admin";
  const isTherapist = user.role === "therapist";

  // Derive initials
  const initials = user.name
    ? user.name
        .split(" ")
        .map((p) => p[0])
        .filter(Boolean)
        .slice(0, 2)
        .join("")
        .toUpperCase()
    : "U";

  const roleLabel = isStaff
    ? "Staff"
    : isTherapist
    ? "Therapist"
    : "Client";

  return (
    <div ref={menuRef} className="relative inline-block text-start">
      <button
        ref={triggerRef}
        type="button"
        onClick={() => setOpen((prev) => !prev)}
        aria-expanded={open}
        aria-haspopup="menu"
        aria-label={t("userMenuLabel")}
        className={`flex items-center gap-2 rounded-btn border px-3 py-1.5 text-sm font-medium transition-all ${
          onDark
            ? "border-white/30 bg-white/10 text-white hover:border-white/60 hover:bg-white/15"
            : "border-line bg-surface text-ink hover:border-line-strong hover:bg-canvas"
        }`}
      >
        <span className="flex size-6 items-center justify-center rounded-full bg-brand font-semibold text-xs text-on-brand shrink-0">
          {initials}
        </span>
        <span className="max-w-[120px] truncate text-xs font-medium hidden sm:inline">
          {user.name}
        </span>
        <IconChevronDown
          size={14}
          className={`shrink-0 transition-transform duration-200 ${open ? "rotate-180" : ""}`}
        />
      </button>

      {open && (
        <div
          role="menu"
          aria-label={t("userMenuLabel")}
          className="absolute end-0 top-full mt-2 w-64 rounded-card border border-line bg-surface p-2 shadow-xl z-50 text-ink"
        >
          {/* User profile card */}
          <div className="px-3 py-2.5 border-b border-line">
            <p className="font-semibold text-sm truncate text-ink">{user.name}</p>
            <p className="text-xs text-mist truncate mt-0.5" dir="ltr">
              {user.email}
            </p>
            <div className="mt-1.5 flex items-center gap-1.5">
              <span className="inline-block rounded-full bg-brand-wash px-2 py-0.5 text-[10px] font-medium text-brand-deep">
                {roleLabel}
              </span>
            </div>
          </div>

          {/* Navigation Links */}
          <div className="py-1">
            {isStaff ? (
              <>
                <Link
                  href="/admin"
                  role="menuitem"
                  onClick={() => setOpen(false)}
                  className="flex items-center gap-2.5 rounded-btn px-3 py-2 text-xs font-medium text-ink hover:bg-canvas transition-colors"
                >
                  <IconShield size={16} className="text-brand-deep shrink-0" />
                  <span>{t("adminPanel")}</span>
                </Link>
                <Link
                  href="/admin/therapists"
                  role="menuitem"
                  onClick={() => setOpen(false)}
                  className="flex items-center gap-2.5 rounded-btn px-3 py-2 text-xs font-medium text-ink hover:bg-canvas transition-colors"
                >
                  <IconPeople size={16} className="text-brand-deep shrink-0" />
                  <span>{t("clients")}</span>
                </Link>
                <Link
                  href="/admin/calendar"
                  role="menuitem"
                  onClick={() => setOpen(false)}
                  className="flex items-center gap-2.5 rounded-btn px-3 py-2 text-xs font-medium text-ink hover:bg-canvas transition-colors"
                >
                  <IconCalendar size={16} className="text-brand-deep shrink-0" />
                  <span>{t("availability")}</span>
                </Link>
              </>
            ) : isTherapist ? (
              <>
                <Link
                  href="/dashboard"
                  role="menuitem"
                  onClick={() => setOpen(false)}
                  className="flex items-center gap-2.5 rounded-btn px-3 py-2 text-xs font-medium text-ink hover:bg-canvas transition-colors"
                >
                  <IconCalendar size={16} className="text-brand-deep shrink-0" />
                  <span>{t("dashboard")}</span>
                </Link>
                <Link
                  href="/availability"
                  role="menuitem"
                  onClick={() => setOpen(false)}
                  className="flex items-center gap-2.5 rounded-btn px-3 py-2 text-xs font-medium text-ink hover:bg-canvas transition-colors"
                >
                  <IconClock size={16} className="text-brand-deep shrink-0" />
                  <span>{t("availability")}</span>
                </Link>
                <Link
                  href="/clients"
                  role="menuitem"
                  onClick={() => setOpen(false)}
                  className="flex items-center gap-2.5 rounded-btn px-3 py-2 text-xs font-medium text-ink hover:bg-canvas transition-colors"
                >
                  <IconPeople size={16} className="text-brand-deep shrink-0" />
                  <span>{t("clients")}</span>
                </Link>
              </>
            ) : (
              <>
                <Link
                  href="/dashboard"
                  role="menuitem"
                  onClick={() => setOpen(false)}
                  className="flex items-center gap-2.5 rounded-btn px-3 py-2 text-xs font-medium text-ink hover:bg-canvas transition-colors"
                >
                  <IconCalendar size={16} className="text-brand-deep shrink-0" />
                  <span>{t("dashboard")}</span>
                </Link>
                <Link
                  href="/dashboard/profile"
                  role="menuitem"
                  onClick={() => setOpen(false)}
                  className="flex items-center gap-2.5 rounded-btn px-3 py-2 text-xs font-medium text-ink hover:bg-canvas transition-colors"
                >
                  <IconUser size={16} className="text-brand-deep shrink-0" />
                  <span>{t("profile")}</span>
                </Link>
                <Link
                  href="/messages"
                  role="menuitem"
                  onClick={() => setOpen(false)}
                  className="flex items-center gap-2.5 rounded-btn px-3 py-2 text-xs font-medium text-ink hover:bg-canvas transition-colors"
                >
                  <IconHeartMessage size={16} className="text-brand-deep shrink-0" />
                  <span>{t("messages")}</span>
                </Link>
                <Link
                  href="/dashboard/subscription"
                  role="menuitem"
                  onClick={() => setOpen(false)}
                  className="flex items-center gap-2.5 rounded-btn px-3 py-2 text-xs font-medium text-ink hover:bg-canvas transition-colors"
                >
                  <IconCard size={16} className="text-brand-deep shrink-0" />
                  <span>{t("subscription")}</span>
                </Link>
              </>
            )}
          </div>

          {/* Sign out */}
          <div className="border-t border-line pt-1 mt-1">
            <button
              type="button"
              role="menuitem"
              onClick={handleSignOut}
              className="flex w-full items-center gap-2.5 rounded-btn px-3 py-2 text-xs font-medium text-mist hover:bg-danger-wash hover:text-danger-ink transition-colors"
            >
              <span>{tAuth("signOut")}</span>
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
