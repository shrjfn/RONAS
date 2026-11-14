import {
  IconChart,
  IconCard,
  IconDoc,
  IconGift,
  IconGlobe,
  IconGrid,
  IconHeartMessage,
  IconMail,
  IconMegaphone,
  IconPeople,
  IconShield,
} from "@/components/icons";

export type IconComponent = (p: { size?: number; className?: string }) => React.ReactElement;

/** Counts the shell can show beside an item, keyed by `badge`. */
export type NavBadges = {
  vetting: number;
  inbox: number;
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
      { label: "Admin.nav.therapists", href: "/admin/vetting", icon: IconShield, badge: "vetting" },
      { label: "Admin.nav.inbox", href: "/admin/inbox", icon: IconHeartMessage, badge: "inbox" },
    ],
  },
  {
    title: "Admin.nav.sections.money",
    items: [
      { label: "Admin.nav.pricing", href: "/admin/pricing", icon: IconChart },
      { label: "Admin.nav.payments", href: "/admin/settings", icon: IconCard },
      { label: "Admin.nav.giftCodes", href: "/admin/gift-codes", icon: IconGift },
    ],
  },
  {
    title: "Admin.nav.sections.content",
    items: [
      { label: "Admin.nav.marketing", href: "/admin/marketing", icon: IconMegaphone },
      { label: "Admin.docs.implementationReport", href: "/admin/docs/implementation-report", icon: IconDoc },
      { label: "Admin.docs.emails", href: "/admin/docs/emails", icon: IconMail },
      { label: "Admin.docs.userJourneys", href: "/admin/docs/user-journeys", icon: IconPeople },
      { label: "Admin.docs.productDiagram", href: "/admin/docs/product-diagram", icon: IconChart },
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