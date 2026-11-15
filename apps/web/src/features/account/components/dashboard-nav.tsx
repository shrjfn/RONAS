"use client";

import { useTranslations } from "next-intl";
import { Link, usePathname } from "@/i18n/navigation";
import {
  IconCalendar,
  IconCard,
  IconClock,
  IconFlag,
  IconPeople,
  IconSliders,
  IconUser,
} from "@/components/icons";

type NavKey =
  | "overview"
  | "profile"
  | "subscription"
  | "reports"
  | "settings"
  | "availability"
  | "clients";

const ICONS: Record<NavKey, (p: { size?: number; className?: string }) => React.ReactElement> = {
  overview: IconCalendar,
  profile: IconUser,
  subscription: IconCard,
  reports: IconFlag,
  settings: IconSliders,
  availability: IconClock,
  clients: IconPeople,
};

const CLIENT_NAV: { key: NavKey; href: string }[] = [
  { key: "overview", href: "/dashboard" },
  { key: "profile", href: "/dashboard/profile" },
  { key: "subscription", href: "/dashboard/subscription" },
  { key: "reports", href: "/dashboard/reports" },
  { key: "settings", href: "/dashboard/settings" },
];

const THERAPIST_NAV: { key: NavKey; href: string }[] = [
  { key: "overview", href: "/dashboard" },
  { key: "availability", href: "/availability" },
  { key: "clients", href: "/clients" },
];

/**
 * The panel's section bar. Sits under the masthead and stays put across the
 * dashboard routes; the active tab is marked with a rule on the block-end edge
 * so it mirrors correctly under RTL without any directional utilities.
 */
export function DashboardNav({ role }: { role: "client" | "therapist" }) {
  const t = useTranslations("Dashboard.nav");
  const pathname = usePathname();
  const items = role === "therapist" ? THERAPIST_NAV : CLIENT_NAV;

  return (
    <nav aria-label={t("label")} className="border-b border-line bg-canvas">
      <ul className="mx-auto flex h-12 w-full max-w-6xl items-center gap-1 overflow-x-auto px-5 sm:px-8 [scrollbar-width:none] [-ms-overflow-style:none] [&::-webkit-scrollbar]:hidden">
        {items.map(({ key, href }) => {
          const active = pathname === href;
          const Icon = ICONS[key];
          return (
            <li key={key} className="h-full shrink-0">
              <Link
                href={href}
                aria-current={active ? "page" : undefined}
                className={`flex h-full items-center gap-2 border-b-2 px-3 text-sm transition-colors ${
                  active
                    ? "border-brand font-semibold text-ink"
                    : "border-transparent font-medium text-mist hover:text-ink"
                }`}
              >
                <Icon size={17} className={active ? "text-brand-deep" : ""} />
                {t(key)}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
