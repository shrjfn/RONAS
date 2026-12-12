/**
 * Which message namespaces reach the browser (audit F-35).
 *
 * Server components read the whole catalog on the server; only client
 * components need messages in the page. Shipping the full catalog (about
 * 100 KB in Persian) on every page is waste, so each route folder under
 * `app/[locale]` gets the namespaces its client components use and no more:
 * the root layout hands out PUBLIC, and a folder's `layout.tsx` wraps its
 * pages in `<ScopedMessages route="...">`, which hands out PUBLIC plus that
 * folder's extras.
 *
 * An entry is a namespace (`Payments`) or a part of one (`Landing.pricing`):
 * public pages ship only the Landing, Auth, and Blog keys their header, menu,
 * and pricing cards call, not the whole namespaces (audit F-35, page weight).
 *
 * `client-messages.test.ts` walks every page's imports and fails when a client
 * component calls a key its route does not ship. A key it cannot read (built
 * from a variable, or `t` handed to a helper) needs its whole namespace. When
 * it fails, add the key path or namespace here.
 */

/** What every page's client chrome uses: header, menus, locale switcher, crisis link. */
export const PUBLIC_NAMESPACES = [
  // site header and user menu
  "Landing.brand",
  "Landing.menuOpen",
  "Landing.menuClose",
  "Landing.mainNavLabel",
  "Landing.userMenuLabel",
  "Landing.featuresEyebrow",
  "Landing.therapists.eyebrow",
  "Landing.pricing.eyebrow",
  "Landing.ctaPrimary",
  "Landing.ctaSecondary",
  "Landing.ctaExplore",
  "Landing.dashboard",
  "Landing.adminPanel",
  "Landing.profile",
  "Landing.availability",
  "Landing.clients",
  "Landing.messages",
  "Landing.subscription",
  "Blog.nav",
  "Auth.signOut",
  // pricing cards on the home page
  "Landing.pricing.tiers",
  "Landing.pricing.total",
  "Landing.pricing.popular",
  "Landing.pricing.perSession",
  "Landing.pricing.packageDetail",
  "Landing.pricing.insteadOf",
  "Landing.pricing.free",
  "Landing.pricing.choose",
  "Landing.pricing.careMonthlyDesc",
  "Landing.pricing.careMonthlyCta",
  "Landing.pricing.careMonthlyBadge",
  "LocaleSwitcher",
  "Safety",
  "Common",
] as const;

/** Extra namespaces per route folder (the first segment after `[locale]`). */
export const ROUTE_NAMESPACES = {
  "(auth)": ["Auth", "Legal"],
  onboarding: ["Auth", "Legal", "Onboarding"],
  admin: [
    "Admin",
    "Availability",
    "Booking",
    "Legal",
    "Messaging",
    "Onboarding",
    "Payments",
    "Sessions",
    "Vetting",
  ],
  availability: ["Availability"],
  book: ["Booking", "GiftCode", "Payments"],
  clients: ["Progress", "Messaging", "Sessions"],
  dashboard: [
    "Account",
    "CalendarSync",
    "Dashboard",
    "Legal",
    "Onboarding",
    "Payments",
    "Sessions",
    "Support",
    "Vetting",
  ],
  groups: ["Groups", "Payments", "Sessions"],
  matches: ["Matching", "Onboarding"],
  messages: ["Legal", "Messaging"],
  plans: ["Payments"],
  progress: ["Progress", "Legal"],
  security: ["Security"],
  sessions: ["Sessions"],
} as const satisfies Record<string, readonly string[]>;

export type ScopedRoute = keyof typeof ROUTE_NAMESPACES;

/** PUBLIC plus the route's extras. An unknown route gets PUBLIC. */
export function namespacesFor(route: string): readonly string[] {
  const extra: readonly string[] = (ROUTE_NAMESPACES as Record<string, readonly string[]>)[route] ?? [];
  return [...PUBLIC_NAMESPACES, ...extra];
}

/** The top-level keys of `messages` that are in `namespaces`. */
type Tree = Record<string, unknown>;

function isTree(v: unknown): v is Tree {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function merge(into: Tree, from: Tree): Tree {
  const out: Tree = { ...into };
  for (const [k, v] of Object.entries(from)) {
    out[k] = isTree(out[k]) && isTree(v) ? merge(out[k] as Tree, v) : v;
  }
  return out;
}

/** The parts of `messages` named by `paths` (namespaces or dotted key paths). */
export function pickMessages<T extends Record<string, unknown>>(
  messages: T,
  paths: readonly string[],
): Partial<T> {
  const out: Tree = {};
  for (const path of paths) {
    const parts = path.split(".");
    let value: unknown = messages;
    for (const part of parts) {
      value = isTree(value) && part in value ? value[part] : undefined;
    }
    if (value === undefined) continue;
    let dst = out;
    parts.forEach((part, i) => {
      if (i === parts.length - 1) {
        dst[part] = isTree(dst[part]) && isTree(value) ? merge(dst[part] as Tree, value) : value;
      } else {
        if (!isTree(dst[part])) dst[part] = {};
        dst = dst[part] as Tree;
      }
    });
  }
  return out as Partial<T>;
}
