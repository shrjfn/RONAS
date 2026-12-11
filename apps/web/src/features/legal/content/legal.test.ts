import { describe, expect, it } from "vitest";
import { en } from "./en";
import { fa } from "./fa";
import { FILLS, fill } from "./index";
import type { LegalDoc } from "./types";

const placeholders = (doc: LegalDoc) =>
  JSON.stringify(doc)
    .match(/\{[a-zA-Z]+\}/g)
    ?.sort() ?? [];

describe("legal texts", () => {
  for (const slug of ["privacy", "terms", "imprint", "contact"] as const) {
    it(`${slug}: the two languages have the same shape and placeholders`, () => {
      expect(fa[slug].sections.length).toBe(en[slug].sections.length);
      en[slug].sections.forEach((s, i) => {
        const f = fa[slug].sections[i];
        expect(f.body?.length ?? 0).toBe(s.body?.length ?? 0);
        expect(f.items?.length ?? 0).toBe(s.items?.length ?? 0);
        expect(f.table?.rows.length ?? 0).toBe(s.table?.rows.length ?? 0);
      });
      expect(placeholders(fa[slug])).toEqual(placeholders(en[slug]));
    });
  }

  it("uses only known placeholders", () => {
    for (const doc of [...Object.values(en), ...Object.values(fa)]) {
      for (const p of placeholders(doc)) expect(Object.keys(FILLS)).toContain(p.slice(1, -1));
    }
  });

  it("marks an unset placeholder as missing rather than inventing it", () => {
    expect(fill("Run by {operator}.")).toEqual([
      { text: "Run by " },
      { text: "operator", missing: true },
      { text: "." },
    ]);
  });
});
