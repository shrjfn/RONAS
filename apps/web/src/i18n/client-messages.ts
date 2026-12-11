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
 * `client-messages.test.ts` walks every page's imports and fails when a client
 * component uses a namespace its route does not ship. When it fails, add the
 * namespace here.
 */

/** What every page's client chrome uses: header, menus, locale switcher, crisis link. */
export const PUBLIC_NAMESPACES = ["Landing", "Blog", "Auth", "LocaleSwitcher", "Safety", "Common"] as const;

/** Extra namespaces per route folder (the first segment after `[locale]`). */
export const ROUTE_NAMESPACES = {
  "(auth)": ["Legal"],
  onboarding: ["Legal", "Onboarding"],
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
export function pickMessages<T extends Record<string, unknown>>(
  messages: T,
  namespaces: readonly string[],
): Partial<T> {
  const out: Partial<T> = {};
  for (const ns of namespaces) {
    if (ns in messages) {
      (out as Record<string, unknown>)[ns] = messages[ns];
    }
  }
  return out;
}
