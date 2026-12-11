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
  /** message key of the label, inside the Admin namespace */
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
  /** message key of the section title, inside the Admin namespace */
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
    title: "nav.sections.overview",
    items: [{ label: "nav.cockpit", href: "/admin", icon: IconGrid, exact: true }],
  },
  {
    title: "nav.sections.people",
    items: [
      { label: "nav.users", href: "/admin/users", icon: IconUser },
      { label: "nav.therapists", href: "/admin/therapists", icon: IconPeople },
      { label: "nav.therapistStatus", href: "/admin/therapists/status", icon: IconShield, badge: "vetting" },
      { label: "nav.safety", href: "/admin/safety", icon: IconFlag, badge: "safety" },
      { label: "nav.inbox", href: "/admin/inbox", icon: IconHeartMessage, badge: "inbox" },
    ],
  },
  {
    title: "nav.sections.operations",
    items: [
      { label: "nav.sessions", href: "/admin/sessions", icon: IconCalendar },
      { label: "nav.calendar", href: "/admin/calendar", icon: IconClock },
      { label: "nav.assignments", href: "/admin/calendar/assignments", icon: IconSliders },
    ],
  },
  {
    title: "nav.sections.money",
    items: [
      { label: "nav.pricing", href: "/admin/pricing", icon: IconChart },
      { label: "nav.vouchers", href: "/admin/vouchers", icon: IconGift },
      { label: "nav.payments", href: "/admin/settings", icon: IconCard },
    ],
  },
  {
    title: "nav.sections.system",
    items: [
      { label: "nav.roles", href: "/admin/roles", icon: IconKey },
      { label: "nav.audit", href: "/admin/audit", icon: IconShield },
      { label: "nav.docs", href: "/admin/docs", icon: IconDoc },
      { label: "nav.marketing", href: "/admin/marketing", icon: IconMegaphone },
    ],
  },
  {
    title: "nav.sections.site",
    items: [
      { label: "nav.landing", href: "/", icon: IconGlobe, external: true },
      { label: "nav.blog", href: "/blog", icon: IconDoc, external: true },
    ],
  },
];
