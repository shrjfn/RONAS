import { dateFormatter } from "../../lib/dates";
import type { Locale } from "@/i18n/routing";
import { POSTS } from "./content";
import type { Block, Post, PostCategory } from "./content/types";

/** A post flattened into one locale, ready to render. */
export type ResolvedPost = {
  slug: string;
  category: PostCategory;
  author: Post["author"];
  cover: Post["cover"];
  /** ISO date, UTC — format at the display edge with `formatPostDate`. */
  publishedAt: string;
  title: string;
  excerpt: string;
  body: Block[];
  readingMinutes: number;
};

export const CATEGORIES: PostCategory[] = ["belonging", "family", "starting", "everyday"];

export function isCategory(value: string | undefined): value is PostCategory {
  return value !== undefined && (CATEGORIES as string[]).includes(value);
}

/*
  Reading speed differs between the two scripts, and quoting the same number for
  both would be wrong in one of them. These are conservative averages for
  non-fiction prose; the estimate only ever needs to be honest, not exact.
*/
const WORDS_PER_MINUTE: Record<Locale, number> = { en: 220, fa: 190 };

function blockWords(block: Block): number {
  const text =
    block.type === "list"
      ? block.items.join(" ")
      : block.type === "callout"
        ? `${block.title} ${block.text}`
        : block.text;

  // Persian joins word parts with a zero-width non-joiner, so whitespace alone
  // is the correct word boundary in both locales.
  return text.trim().split(/\s+/).filter(Boolean).length;
}

function readingMinutes(body: Block[], locale: Locale): number {
  const words = body.reduce((total, block) => total + blockWords(block), 0);
  return Math.max(1, Math.round(words / WORDS_PER_MINUTE[locale]));
}

function resolve(post: Post, locale: Locale): ResolvedPost {
  const content = post[locale];
  return {
    slug: post.slug,
    category: post.category,
    author: post.author,
    cover: post.cover,
    publishedAt: post.publishedAt,
    title: content.title,
    excerpt: content.excerpt,
    body: content.body,
    readingMinutes: readingMinutes(content.body, locale),
  };
}

/** Newest first. Pass a category to narrow the list. */
export function listPosts(locale: Locale, category?: PostCategory): ResolvedPost[] {
  return POSTS.filter((post) => !category || post.category === category)
    .slice()
    .sort((a, b) => b.publishedAt.localeCompare(a.publishedAt))
    .map((post) => resolve(post, locale));
}

export function getPost(slug: string, locale: Locale): ResolvedPost | null {
  const post = POSTS.find((candidate) => candidate.slug === slug);
  return post ? resolve(post, locale) : null;
}

export function listSlugs(): string[] {
  return POSTS.map((post) => post.slug);
}

/** How many posts sit in each category — used for the filter row's counts. */
export function categoryCounts(): Record<PostCategory, number> {
  const counts = { belonging: 0, family: 0, starting: 0, everyday: 0 };
  for (const post of POSTS) counts[post.category] += 1;
  return counts;
}

/**
 * Same category first, then whatever is newest, so the rail is never short on a
 * category that only has one post in it.
 */
export function relatedPosts(slug: string, locale: Locale, limit = 3): ResolvedPost[] {
  const current = POSTS.find((post) => post.slug === slug);
  if (!current) return [];

  const others = listPosts(locale).filter((post) => post.slug !== slug);
  const sameCategory = others.filter((post) => post.category === current.category);
  const rest = others.filter((post) => post.category !== current.category);

  return [...sameCategory, ...rest].slice(0, limit);
}

/**
 * Dates are stored UTC, so they are formatted UTC — otherwise a post published
 * on the 1st renders as the 31st for readers west of Greenwich. Under `fa` the
 * ICU default gives the Persian calendar and Persian digits, which is correct.
 */
export function formatPostDate(iso: string, locale: Locale): string {
  return dateFormatter(locale, {
    dateStyle: "long",
    timeZone: "UTC",
  }).format(new Date(`${iso}T00:00:00Z`));
}
