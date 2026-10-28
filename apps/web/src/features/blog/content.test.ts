import { describe, expect, it, test } from "vitest";
import { existsSync, readdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { AUTHORS, POSTS } from "./content";
import type { Block, CoverMotif, CoverTone, Post } from "./content/types";
import {
  CATEGORIES,
  categoryCounts,
  formatPostDate,
  getPost,
  isCategory,
  listPosts,
  listSlugs,
  relatedPosts,
} from "./queries";

/*
  Pin the process to a timezone west of Greenwich so the UTC-formatting tests
  are deterministic: on an east-of-UTC machine, dropping `timeZone: "UTC"` from
  `formatPostDate` would NOT shift `T00:00:00Z` to the previous day, and the
  westward-shift regression test would silently pass. Node applies TZ changes to
  subsequently created Intl formatters and Dates. `TODAY_ISO` below is unaffected
  (toISOString is always UTC).
*/
process.env.TZ = "America/Los_Angeles";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const POSTS_DIR = path.join(HERE, "content", "posts");
const PUBLIC_DIR = path.resolve(HERE, "..", "..", "..", "public");

const LOCALES = ["en", "fa"] as const;
const MOTIFS: CoverMotif[] = ["dawn", "star", "lattice"];
const TONES: CoverTone[] = ["sage", "moss", "gold", "mist"];

const SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const ISO_DATE_RE = /^\d{4}-\d{2}-\d{2}$/;
/** Arabic-script block — Persian prose must contain it. */
const PERSIAN_SCRIPT_RE = /[؀-ۿ]/;
/** Extended Arabic-Indic (Persian) digits. */
const PERSIAN_DIGIT_RE = /[۰-۹]/;

/** Today as an ISO date string; lexical comparison is safe on this format. */
const TODAY_ISO = new Date().toISOString().slice(0, 10);

function postFileBasenames(): string[] {
  return readdirSync(POSTS_DIR)
    .filter((name) => name.endsWith(".ts"))
    .map((name) => name.replace(/\.ts$/, ""));
}

function blockTypeSignature(body: Block[]): string[] {
  return body.map((block) => block.type);
}

/** Mirrors the word counting in queries.ts so reading time can be recomputed independently. */
function wordCount(body: Block[]): number {
  return body.reduce((total, block) => {
    const text =
      block.type === "list"
        ? block.items.join(" ")
        : block.type === "callout"
          ? `${block.title} ${block.text}`
          : block.text;
    return total + text.trim().split(/\s+/).filter(Boolean).length;
  }, 0);
}

describe("content registry", () => {
  it("has at least one registered post", () => {
    expect(POSTS.length).toBeGreaterThan(0);
  });

  it("has a unique slug for every registered post", () => {
    const slugs = POSTS.map((post) => post.slug);
    expect(new Set(slugs).size).toBe(slugs.length);
  });

  it("uses well-formed kebab-case slugs", () => {
    for (const post of POSTS) {
      expect(post.slug, `slug "${post.slug}"`).toMatch(SLUG_RE);
    }
  });

  it("registers each post from a source file named after its slug", () => {
    const files = postFileBasenames();
    for (const post of POSTS) {
      expect(files, `no content/posts/${post.slug}.ts for registered slug`).toContain(post.slug);
    }
  });

  it("exports a slug matching the filename from every post module", async () => {
    for (const base of postFileBasenames()) {
      const mod = (await import(`./content/posts/${base}.ts`)) as { post: Post };
      expect(mod.post, `content/posts/${base}.ts must export "post"`).toBeDefined();
      expect(mod.post.slug, `slug in content/posts/${base}.ts`).toBe(base);
    }
  });

  /*
    BUG (documented, not fixed here): content/posts/raising-children-between-languages.ts
    is a complete post — both locales written, publishedAt 2026-02-11 (in the past) — but
    it is never imported into POSTS in content/index.ts, whose comment says it lists
    "Every published post". The post is silently unpublished: no route can reach it.
    Expected correct behavior: every authored module under content/posts/ appears in
    POSTS (or is explicitly excluded as a draft, e.g. under a drafts/ directory).
    `test.fails` keeps the suite green until the registration is fixed.
  */
  test.fails("registers every authored post module under content/posts/", () => {
    const registered = new Set(listSlugs());
    for (const base of postFileBasenames()) {
      expect(registered, `content/posts/${base}.ts is authored but not registered`).toContain(base);
    }
  });
});

describe.each(POSTS.map((post) => [post.slug, post] as const))("post %s", (_slug, post) => {
  it("has valid category, author, and cover tokens", () => {
    expect(CATEGORIES).toContain(post.category);
    expect(Object.keys(AUTHORS)).toContain(post.author);
    expect(MOTIFS).toContain(post.cover.motif);
    expect(TONES).toContain(post.cover.tone);
  });

  it("has a valid, real, non-future UTC publish date", () => {
    expect(post.publishedAt).toMatch(ISO_DATE_RE);
    const parsed = new Date(`${post.publishedAt}T00:00:00Z`);
    expect(Number.isNaN(parsed.getTime()), "date must parse").toBe(false);
    // Round-trip catches impossible dates like 2026-02-30 that Date silently rolls over.
    expect(parsed.toISOString().slice(0, 10)).toBe(post.publishedAt);
    expect(post.publishedAt <= TODAY_ISO, "publishedAt must not be in the future").toBe(true);
  });

  it.each(LOCALES)("has non-empty title, excerpt, and body in %s", (locale) => {
    const content = post[locale];
    expect(content.title.trim().length).toBeGreaterThan(0);
    expect(content.excerpt.trim().length).toBeGreaterThan(0);
    expect(content.body.length).toBeGreaterThan(0);
  });

  it.each(LOCALES)("has only well-formed, non-empty blocks in %s", (locale) => {
    for (const [index, block] of post[locale].body.entries()) {
      const where = `${locale} body[${index}]`;
      switch (block.type) {
        case "p":
        case "h2":
        case "quote":
          expect(block.text.trim().length, `${where} text`).toBeGreaterThan(0);
          break;
        case "list":
          expect(block.items.length, `${where} items`).toBeGreaterThan(0);
          for (const item of block.items) {
            expect(item.trim().length, `${where} item`).toBeGreaterThan(0);
          }
          break;
        case "callout":
          expect(block.title.trim().length, `${where} title`).toBeGreaterThan(0);
          expect(block.text.trim().length, `${where} text`).toBeGreaterThan(0);
          break;
        default:
          expect.unreachable(`${where} has unknown block type ${JSON.stringify(block)}`);
      }
    }
  });

  it("is actually written in Persian under fa", () => {
    expect(post.fa.title).toMatch(PERSIAN_SCRIPT_RE);
    expect(post.fa.excerpt).toMatch(PERSIAN_SCRIPT_RE);
    // Not a half-translation: fa must not just mirror the English strings.
    expect(post.fa.title).not.toBe(post.en.title);
    expect(post.en.title).toMatch(/[A-Za-z]/);
  });

  it("keeps the same block structure in both locales", () => {
    // A missing paragraph or list in one locale is a half-shipped translation.
    expect(blockTypeSignature(post.fa.body)).toEqual(blockTypeSignature(post.en.body));
    const enLists = post.en.body.filter((block) => block.type === "list");
    const faLists = post.fa.body.filter((block) => block.type === "list");
    expect(faLists.map((block) => block.items.length)).toEqual(
      enLists.map((block) => block.items.length),
    );
  });
});

describe("referenced assets", () => {
  it("points every author portrait at a real file under public/", () => {
    for (const [author, { portrait }] of Object.entries(AUTHORS)) {
      expect(portrait.startsWith("/"), `${author} portrait must be a root-relative path`).toBe(
        true,
      );
      const file = path.join(PUBLIC_DIR, portrait);
      expect(existsSync(file), `${author} portrait missing: public${portrait}`).toBe(true);
    }
  });

  it("maps each author to a distinct message key and portrait", () => {
    const entries = Object.values(AUTHORS);
    expect(new Set(entries.map((entry) => entry.messageKey)).size).toBe(entries.length);
    expect(new Set(entries.map((entry) => entry.portrait)).size).toBe(entries.length);
  });

  // Post covers are drawn (motif/tone tokens), not image files — validated per post above.
});

describe("isCategory", () => {
  it("accepts exactly the four known categories", () => {
    for (const category of CATEGORIES) expect(isCategory(category)).toBe(true);
  });

  it("rejects unknown values, empty strings, and undefined", () => {
    expect(isCategory(undefined)).toBe(false);
    expect(isCategory("")).toBe(false);
    expect(isCategory("Belonging")).toBe(false);
    expect(isCategory("belonging ")).toBe(false);
    expect(isCategory("news")).toBe(false);
  });
});

describe("listPosts", () => {
  it.each(LOCALES)("returns every registered post newest-first in %s", (locale) => {
    const posts = listPosts(locale);
    expect(posts.length).toBe(POSTS.length);
    for (let i = 1; i < posts.length; i += 1) {
      expect(
        posts[i - 1].publishedAt >= posts[i].publishedAt,
        `${posts[i - 1].slug} should not sort after ${posts[i].slug}`,
      ).toBe(true);
    }
  });

  it("does not mutate the registry order when sorting", () => {
    const before = POSTS.map((post) => post.slug);
    listPosts("en");
    expect(POSTS.map((post) => post.slug)).toEqual(before);
  });

  it("resolves the requested locale's content", () => {
    const en = listPosts("en");
    const fa = listPosts("fa");
    for (const post of en) {
      const source = POSTS.find((candidate) => candidate.slug === post.slug)!;
      expect(post.title).toBe(source.en.title);
      expect(post.excerpt).toBe(source.en.excerpt);
      expect(post.body).toBe(source.en.body);
    }
    for (const post of fa) {
      const source = POSTS.find((candidate) => candidate.slug === post.slug)!;
      expect(post.title).toBe(source.fa.title);
      expect(post.excerpt).toBe(source.fa.excerpt);
      expect(post.body).toBe(source.fa.body);
    }
  });

  it.each(CATEGORIES)("narrows to only %s posts when filtered", (category) => {
    const posts = listPosts("en", category);
    expect(posts.every((post) => post.category === category)).toBe(true);
    expect(posts.length).toBe(POSTS.filter((post) => post.category === category).length);
  });
});

describe("reading time", () => {
  it.each(LOCALES)("is a positive integer for every post in %s", (locale) => {
    for (const post of listPosts(locale)) {
      expect(Number.isInteger(post.readingMinutes)).toBe(true);
      expect(post.readingMinutes).toBeGreaterThanOrEqual(1);
    }
  });

  it("uses the documented per-locale words-per-minute rates", () => {
    const rates = { en: 220, fa: 190 } as const;
    for (const locale of LOCALES) {
      for (const post of listPosts(locale)) {
        const source = POSTS.find((candidate) => candidate.slug === post.slug)!;
        const expected = Math.max(1, Math.round(wordCount(source[locale].body) / rates[locale]));
        expect(post.readingMinutes, `${post.slug} (${locale})`).toBe(expected);
      }
    }
  });
});

describe("getPost", () => {
  it("resolves a known slug in both locales", () => {
    const source = POSTS[0];
    const en = getPost(source.slug, "en");
    const fa = getPost(source.slug, "fa");
    expect(en?.title).toBe(source.en.title);
    expect(fa?.title).toBe(source.fa.title);
    expect(en?.slug).toBe(source.slug);
    expect(en?.publishedAt).toBe(source.publishedAt);
  });

  it("returns null for unknown slugs", () => {
    expect(getPost("no-such-post", "en")).toBeNull();
    expect(getPost("", "fa")).toBeNull();
  });
});

describe("listSlugs", () => {
  it("mirrors the registry exactly", () => {
    expect(listSlugs()).toEqual(POSTS.map((post) => post.slug));
  });
});

describe("categoryCounts", () => {
  it("covers every category and sums to the registry size", () => {
    const counts = categoryCounts();
    expect(Object.keys(counts).sort()).toEqual([...CATEGORIES].sort());
    expect(Object.values(counts).reduce((a, b) => a + b, 0)).toBe(POSTS.length);
    for (const category of CATEGORIES) {
      expect(counts[category]).toBe(POSTS.filter((post) => post.category === category).length);
    }
  });
});

describe("relatedPosts", () => {
  it("never includes the current post and fills the default limit of 3 exactly", () => {
    for (const post of POSTS) {
      const related = relatedPosts(post.slug, "en");
      expect(related.map((r) => r.slug)).not.toContain(post.slug);
      // Exact, not <=: a slice(0, limit - 1) off-by-one must fail here.
      expect(related.length).toBe(Math.min(3, POSTS.length - 1));
    }
  });

  it("resolves related posts in the requested locale", () => {
    // Guards against a hard-coded "en" inside relatedPosts.
    for (const related of relatedPosts(POSTS[0].slug, "fa", POSTS.length)) {
      expect(related.title, related.slug).toMatch(PERSIAN_SCRIPT_RE);
    }
  });

  it("puts same-category posts first, then newest of the rest", () => {
    for (const post of POSTS) {
      const related = relatedPosts(post.slug, "en", POSTS.length);
      const sameCategoryTotal = POSTS.filter(
        (candidate) => candidate.category === post.category && candidate.slug !== post.slug,
      ).length;
      const prefix = related.slice(0, sameCategoryTotal);
      expect(prefix.every((r) => r.category === post.category)).toBe(true);
      // Both segments stay newest-first.
      const segments = [prefix, related.slice(sameCategoryTotal)];
      for (const segment of segments) {
        for (let i = 1; i < segment.length; i += 1) {
          expect(segment[i - 1].publishedAt >= segment[i].publishedAt).toBe(true);
        }
      }
    }
  });

  it("returns all other posts when the limit exceeds the registry", () => {
    const related = relatedPosts(POSTS[0].slug, "fa", 100);
    expect(related.length).toBe(POSTS.length - 1);
  });

  it("returns an empty list for an unknown slug", () => {
    expect(relatedPosts("no-such-post", "en")).toEqual([]);
  });
});

describe("formatPostDate", () => {
  it("formats English dates long-form in UTC", () => {
    const formatted = formatPostDate("2026-06-18", "en");
    expect(formatted).toContain("June 18");
    expect(formatted).toContain("2026");
  });

  it("does not shift the date westward across the UTC midnight boundary", () => {
    // Stored UTC, formatted UTC: the 1st must never render as December 31st.
    const formatted = formatPostDate("2026-01-01", "en");
    expect(formatted).toContain("January 1");
    expect(formatted).not.toContain("December");
  });

  it("renders fa dates in the Persian calendar with Persian digits", () => {
    const formatted = formatPostDate("2026-06-18", "fa");
    expect(formatted).toMatch(PERSIAN_DIGIT_RE);
    expect(formatted).toMatch(PERSIAN_SCRIPT_RE);
    // 2026-06-18 falls in Persian year 1405.
    expect(formatted).toContain("۱۴۰۵");
  });

  it("converts correctly just before Nowruz (still the old Persian year)", () => {
    // 2026-03-19 is 28 Esfand 1404 — the year must not read 1405 yet.
    const formatted = formatPostDate("2026-03-19", "fa");
    expect(formatted).toContain("۱۴۰۴");
  });

  it("formats every registered publish date without throwing in both locales", () => {
    for (const post of POSTS) {
      for (const locale of LOCALES) {
        expect(formatPostDate(post.publishedAt, locale).length).toBeGreaterThan(0);
      }
    }
  });
});
