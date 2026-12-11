import {
  IconCalendar,
  IconCard,
  IconChart,
  IconClock,
  IconDoc,
  IconFlag,
  IconGift,
  IconGlobe,
  IconGrid,
  IconHeartMessage,
  IconKey,
  IconMegaphone,
  IconPeople,
  IconShield,
  IconSliders,
  IconUser,
} from "@/components/icons";

export type IconComponent = (p: { size?: number; className?: string }) => React.ReactElement;

/** Counts the shell can show beside an item, keyed by `badge`. */
export type NavBadges = {
  vetting: number;
  inbox: number;
  safety: number;
};

export type NavItem = {
  /** full message-catalog path of the label */
  label: string;
  href: string;
  icon: IconComponent;
  /** `true`: only the exact path is active (the cockpit root) */
  exact?: boolean;
  /** shows a count beside the label when above zero */
  badge?: keyof NavBadges;
  /** opens in the public site rather than the admin area */
  external?: boolean;
};

export type NavSection = {
  /** full message-catalog path of the section title */
  title: string;
  items: NavItem[];
};

/**
 * The cockpit's navigation as data. A module is one entry here plus one route
 * under `/admin`; the sidebar and the mobile drawer both render this list, so
 * adding a module never touches layout code.
 */
export const ADMIN_NAV: NavSection[] = [
  {
    title: "Admin.nav.sections.overview",
    items: [{ label: "Admin.nav.cockpit", href: "/admin", icon: IconGrid, exact: true }],
  },
  {
    title: "Admin.nav.sections.people",
    items: [
      { label: "Admin.nav.users", href: "/admin/users", icon: IconUser },
      { label: "Admin.nav.therapists", href: "/admin/therapists", icon: IconPeople },
      { label: "Admin.nav.therapistStatus", href: "/admin/therapists/status", icon: IconShield, badge: "vetting" },
      { label: "Admin.nav.safety", href: "/admin/safety", icon: IconFlag, badge: "safety" },
      { label: "Admin.nav.inbox", href: "/admin/inbox", icon: IconHeartMessage, badge: "inbox" },
    ],
  },
  {
    title: "Admin.nav.sections.operations",
    items: [
      { label: "Admin.nav.sessions", href: "/admin/sessions", icon: IconCalendar },
      { label: "Admin.nav.calendar", href: "/admin/calendar", icon: IconClock },
      { label: "Admin.nav.assignments", href: "/admin/calendar/assignments", icon: IconSliders },
    ],
  },
  {
    title: "Admin.nav.sections.money",
    items: [
      { label: "Admin.nav.pricing", href: "/admin/pricing", icon: IconChart },
      { label: "Admin.nav.vouchers", href: "/admin/vouchers", icon: IconGift },
      { label: "Admin.nav.payments", href: "/admin/settings", icon: IconCard },
    ],
  },
  {
    title: "Admin.nav.sections.system",
    items: [
      { label: "Admin.nav.roles", href: "/admin/roles", icon: IconKey },
      { label: "Admin.nav.audit", href: "/admin/audit", icon: IconShield },
      { label: "Admin.nav.docs", href: "/admin/docs", icon: IconDoc },
      { label: "Admin.nav.marketing", href: "/admin/marketing", icon: IconMegaphone },
    ],
  },
  {
    title: "Admin.nav.sections.site",
    items: [
      { label: "Admin.nav.landing", href: "/", icon: IconGlobe, external: true },
      { label: "Admin.nav.blog", href: "/blog", icon: IconDoc, external: true },
    ],
  },
];
