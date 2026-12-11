import type { MetadataRoute } from "next";
import { routing } from "@/i18n/routing";
import { listPosts } from "@/features/blog/queries";
import { siteOrigin } from "@/lib/metadata";

/**
 * Public pages only, in every locale, each with its hreflang alternates
 * (audit F-36). Signed-in areas are not listed and are disallowed in robots.
 */
const PUBLIC_PATHS = ["", "/blog", "/onboarding", "/onboarding/therapist", "/urgent-help", "/contact", "/privacy", "/terms", "/imprint"];

export const dynamic = "force-dynamic";

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const origin = await siteOrigin();
  const posts = listPosts(routing.defaultLocale);
  const entries: { path: string; lastModified?: string }[] = [
    ...PUBLIC_PATHS.map((path) => ({ path })),
    ...posts.map((post) => ({ path: `/blog/${post.slug}`, lastModified: post.publishedAt })),
  ];
  return entries.flatMap(({ path, lastModified }) =>
    routing.locales.map((locale) => ({
      url: `${origin}/${locale}${path}`,
      ...(lastModified ? { lastModified } : {}),
      alternates: {
        languages: Object.fromEntries(routing.locales.map((l) => [l, `${origin}/${l}${path}`])),
      },
    })),
  );
}
