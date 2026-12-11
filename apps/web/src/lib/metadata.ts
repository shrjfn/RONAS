import type { Metadata } from "next";
import { routing } from "@/i18n/routing";
import { getPublicOrigin } from "@/lib/session";

/**
 * The site's public origin for absolute URLs (sitemap, robots, canonical
 * links). `SITE_URL` (for example https://example.org) wins; without it the
 * request's forwarded host is used, which is fine behind our own nginx.
 */
export async function siteOrigin(): Promise<string> {
  const configured = process.env.SITE_URL?.trim().replace(/\/+$/, "");
  if (configured && /^https?:\/\/[^/\s]+$/.test(configured)) return configured;
  return getPublicOrigin();
}

/**
 * Canonical and hreflang links for a path that exists in every locale.
 * `path` is the part after the locale, "" for the home page.
 */
export function localizedAlternates(locale: string, path: string): Metadata["alternates"] {
  return {
    canonical: `/${locale}${path}`,
    languages: {
      ...Object.fromEntries(routing.locales.map((l) => [l, `/${l}${path}`])),
      "x-default": `/${routing.defaultLocale}${path}`,
    },
  };
}

/** Title (the layout adds the brand), description, and alternates for a public page. */
export function pageMetadata(locale: string, path: string, title: string, description: string): Metadata {
  return { title, description, alternates: localizedAlternates(locale, path) };
}

/** For signed-in areas: kept out of search results. */
export const PRIVATE_METADATA: Metadata = { robots: { index: false, follow: false } };
