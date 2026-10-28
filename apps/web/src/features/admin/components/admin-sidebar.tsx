"use client";

import { useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Link, usePathname } from "@/i18n/navigation";
import {
  IconArrow,
  IconChart,
  IconChevronDown,
  IconDoc,
  IconGift,
  IconGlobe,
  IconHeartMessage,
  IconMail,
  IconMegaphone,
  IconPeople,
  IconShield,
  IconSliders,
  IconCard,
} from "@/components/icons";

type IconComponent = (p: { size?: number; className?: string }) => React.ReactElement;

type NavNode = {
  /** full message-catalog path, e.g. "Admin.nav.vetting" — also the node's identity */
  label: string;
  /** internal route, rendered with the locale-aware Link; may carry a ?s= section anchor */
  href?: string;
  icon?: IconComponent;
  children?: NavNode[];
};

const TREE: NavNode[] = [
  {
    label: "Admin.nav.admin",
    icon: IconSliders,
    children: [
      // The implementation report leads — it is the panel's most-read document.
      {
        label: "Admin.docs.implementationReport",
        href: "/admin/docs/implementation-report",
        icon: IconDoc,
      },
      // Each document stands on its own — one click from the sidebar, no folder.
      { label: "Admin.docs.emails", href: "/admin/docs/emails", icon: IconMail },
      { label: "Admin.docs.userJourneys", href: "/admin/docs/user-journeys", icon: IconPeople },
      { label: "Admin.docs.productDiagram", href: "/admin/docs/product-diagram", icon: IconChart },
      { label: "Admin.nav.marketing", href: "/admin/marketing", icon: IconMegaphone },
      { label: "Admin.careTeamInbox", href: "/messages", icon: IconHeartMessage },
      // Operational tools trail the reading material.
      { label: "Admin.nav.vetting", href: "/admin/vetting", icon: IconShield },
      { label: "Admin.nav.giftCodes", href: "/admin/gift-codes", icon: IconGift },
      { label: "Admin.nav.settings", href: "/admin/settings", icon: IconCard },
    ],
  },
  {
    label: "Admin.nav.platform",
    icon: IconGlobe,
    children: [
      {
        label: "Admin.nav.clientArea",
        children: [
          { label: "Dashboard.nav.overview", href: "/dashboard" },
          { label: "Dashboard.nav.profile", href: "/dashboard/profile" },
          { label: "Dashboard.nav.subscription", href: "/dashboard/subscription" },
          { label: "Dashboard.nav.reports", href: "/dashboard/reports" },
          { label: "Dashboard.nav.settings", href: "/dashboard/settings" },
          { label: "Admin.nav.onboarding", href: "/onboarding" },
          { label: "Admin.nav.matches", href: "/matches" },
          { label: "Admin.nav.book", href: "/book" },
          { label: "Admin.nav.plans", href: "/plans" },
          { label: "Admin.nav.progress", href: "/progress" },
          { label: "Admin.nav.groups", href: "/groups" },
        ],
      },
      {
        label: "Admin.nav.therapistArea",
        children: [
          { label: "Dashboard.nav.availability", href: "/availability" },
          { label: "Dashboard.nav.clients", href: "/clients" },
          { label: "Admin.nav.security", href: "/security" },
        ],
      },
      {
        label: "Admin.nav.publicSite",
        children: [
          { label: "Admin.nav.landing", href: "/" },
          { label: "Blog.nav", href: "/blog" },
          { label: "Admin.nav.signIn", href: "/sign-in" },
          { label: "Admin.nav.signUp", href: "/sign-up" },
        ],
      },
    ],
  },
];

const nodeId = (label: string) => `admin-nav-${label.replace(/\./g, "-")}`;

/**
 * The admin panel's sidebar: a standing exit back to the landing page, then
 * the whole platform as one collapsible tree —
 * admin sections with their document links, then every app page grouped by
 * audience. The branch holding the current route starts expanded. On narrow
 * screens the tree folds behind the panel title. Logical properties
 * throughout so it mirrors under RTL.
 */
export function AdminSidebar() {
  const t = useTranslations();
  const locale = useLocale();
  const pathname = usePathname();

  const [open, setOpen] = useState<Record<string, boolean>>(() => {
    // Every route is enumerated as its own leaf, so activity is exact-match;
    // a branch starts open when it holds the current page.
    const containsActive = (node: NavNode): boolean =>
      node.href === pathname || (node.children?.some(containsActive) ?? false);
    const initial: Record<string, boolean> = { "Admin.nav.admin": true };
    const walk = (nodes: NavNode[]) => {
      for (const node of nodes) {
        if (!node.children) continue;
        // Open when a descendant is current — or when the node itself is,
        // so a document's own section list unfolds while it is being read.
        if (node.href === pathname || node.children.some(containsActive)) initial[node.label] = true;
        walk(node.children);
      }
    };
    walk(TREE);
    return initial;
  });
  const [mobileOpen, setMobileOpen] = useState(false);

  // Fold the mobile tree away once a navigation is chosen.
  const closeMobile = () => setMobileOpen(false);

  const toggle = (label: string) => setOpen((s) => ({ ...s, [label]: !s[label] }));

  const leafClass = (active: boolean) =>
    `flex min-w-0 flex-1 items-center gap-2.5 rounded-lg px-3 py-1.5 text-sm transition-colors ${
      active
        ? "bg-surface font-semibold text-ink ring-1 ring-line"
        : "font-medium text-mist hover:text-ink"
    }`;

  const renderNodes = (nodes: NavNode[], depth: number) => (
    <ul
      className={
        depth === 0
          ? "flex flex-col gap-1"
          : "ms-4 mt-1 flex flex-col gap-0.5 border-s border-line ps-2"
      }
    >
      {nodes.map((node) => {
        const { label, href, icon: Icon, children } = node;
        const active = href != null && pathname === href;
        const expanded = !!open[label];
        const chevron = children && (
          <button
            type="button"
            onClick={() => toggle(label)}
            aria-expanded={expanded}
            aria-controls={nodeId(label)}
            aria-label={t("Admin.nav.submenu", { section: t(label) })}
            className="rounded-md p-1.5 text-mist transition-colors hover:text-ink"
          >
            <IconChevronDown size={15} className={`transition-transform ${expanded ? "rotate-180" : ""}`} />
          </button>
        );
        return (
          <li key={label}>
            {href != null ? (
              <div className="flex items-center gap-0.5">
                <Link
                  href={href}
                  aria-current={active ? "page" : undefined}
                  onClick={closeMobile}
                  className={leafClass(active)}
                >
                  {Icon && <Icon size={17} className={active ? "text-brand-deep" : ""} />}
                  {t(label)}
                </Link>
                {chevron}
              </div>
            ) : (
              <button
                type="button"
                onClick={() => toggle(label)}
                aria-expanded={expanded}
                aria-controls={nodeId(label)}
                className="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-semibold text-ink transition-colors hover:bg-surface"
              >
                {Icon && <Icon size={17} />}
                <span className="min-w-0 flex-1 text-start">{t(label)}</span>
                <IconChevronDown size={15} className={`transition-transform ${expanded ? "rotate-180" : ""}`} />
              </button>
            )}
            {children && expanded && <div id={nodeId(label)}>{renderNodes(children, depth + 1)}</div>}
          </li>
        );
      })}
    </ul>
  );

  return (
    <aside className="lg:sticky lg:top-10 lg:w-64 lg:shrink-0 lg:self-start">
      {/* The way out of the panel entirely — always visible, above the tree,
          so leaving never depends on how deep the admin has wandered. */}
      <Link
        href="/"
        onClick={closeMobile}
        className="-ms-3 mb-3 inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-sm font-medium text-mist transition hover:bg-surface hover:text-ink"
      >
        <IconArrow direction={locale === "fa" ? "end" : "start"} size={16} />
        {t("Admin.backToLanding")}
      </Link>
      <button
        type="button"
        onClick={() => setMobileOpen((v) => !v)}
        aria-expanded={mobileOpen}
        aria-controls="admin-sidebar-nav"
        className="flex w-full items-center justify-between rounded-lg bg-surface px-3 py-2.5 ring-1 ring-line lg:hidden"
      >
        <span className="display text-lg font-semibold">{t("Admin.panelTitle")}</span>
        <IconChevronDown size={18} className={`transition-transform ${mobileOpen ? "rotate-180" : ""}`} />
      </button>
      <p className="display hidden text-lg font-semibold lg:block">{t("Admin.panelTitle")}</p>

      <nav
        id="admin-sidebar-nav"
        aria-label={t("Admin.nav.label")}
        className={`${mobileOpen ? "mt-3 block" : "hidden"} lg:mt-4 lg:block`}
      >
        {renderNodes(TREE, 0)}
      </nav>
    </aside>
  );
}
