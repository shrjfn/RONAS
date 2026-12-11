import type { MetadataRoute } from "next";
import { siteOrigin } from "@/lib/metadata";

/** Signed-in areas carry noindex too; this keeps crawlers off them and the API. */
const PRIVATE = [
  "admin",
  "dashboard",
  "availability",
  "book",
  "clients",
  "groups",
  "matches",
  "messages",
  "pay",
  "plans",
  "progress",
  "security",
  "sessions",
  "two-factor",
  "reset-password",
  "verify-email",
];

export const dynamic = "force-dynamic";

export default async function robots(): Promise<MetadataRoute.Robots> {
  const origin = await siteOrigin();
  return {
    rules: { userAgent: "*", allow: "/", disallow: ["/api/", ...PRIVATE.map((p) => `/*/${p}`)] },
    sitemap: `${origin}/sitemap.xml`,
  };
}
