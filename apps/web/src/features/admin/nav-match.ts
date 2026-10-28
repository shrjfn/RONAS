/** The fields of a nav item that decide whether it is the current page. */
export type NavMatch = {
  href: string;
  /** `true`: only the exact path is active (the cockpit root) */
  exact?: boolean;
  /** a link out to the public site, never "current" inside the admin area */
  external?: boolean;
};

/** Whether `pathname` (locale already stripped) belongs to `item`. */
export function isActive(item: NavMatch, pathname: string): boolean {
  if (item.exact || item.external) return pathname === item.href;
  return pathname === item.href || pathname.startsWith(`${item.href}/`);
}
