/*
  The blog's content model.

  Article prose lives here rather than in the next-intl catalogues on purpose.
  The catalogues are loaded for every route and serialised into the client
  payload, so long-form editorial copy there would be paid for on every page of
  the app. These modules are imported only by the blog routes, and only on the
  server. Every string a *reader interacts with* — labels, filters, aria-labels,
  dates, calls to action — still goes through next-intl (`Blog` namespace).

  The `Localized` shape is required for both locales, so a post cannot ship
  half-translated: TypeScript refuses the object.
*/

/** A paragraph-level block. The renderer maps each to one typographic form. */
export type Block =
  | { type: "p"; text: string }
  | { type: "h2"; text: string }
  | { type: "list"; items: string[] }
  | { type: "quote"; text: string; by?: string }
  | { type: "callout"; title: string; text: string };

/** Category keys resolve to labels in `Blog.categories.*`. */
export type PostCategory = "belonging" | "family" | "starting" | "everyday";

/**
 * Authors are the therapists already introduced on the landing page — their
 * names and titles come from `Landing.therapists.people.*` so a name is
 * translated in exactly one place.
 */
export type PostAuthor = "leila" | "kaveh";

export const AUTHORS: Record<PostAuthor, { messageKey: "one" | "two"; portrait: string }> = {
  leila: { messageKey: "one", portrait: "/therapists/leila.webp" },
  kaveh: { messageKey: "two", portrait: "/therapists/kaveh.webp" },
};

/** Covers are drawn, not photographed — see `post-cover.tsx` for the why. */
export type CoverMotif = "dawn" | "star" | "lattice";
export type CoverTone = "sage" | "moss" | "gold" | "mist";

export type Localized = {
  title: string;
  /** Two sentences at most — it carries the card and the meta description. */
  excerpt: string;
  body: Block[];
};

export type Post = {
  slug: string;
  category: PostCategory;
  author: PostAuthor;
  /** ISO date, UTC — formatted at the display edge under the active locale. */
  publishedAt: string;
  cover: { motif: CoverMotif; tone: CoverTone };
  en: Localized;
  fa: Localized;
};
