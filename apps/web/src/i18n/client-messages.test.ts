/**
 * Every client component gets the message namespaces it uses (audit F-35).
 *
 * The browser only receives the namespaces `client-messages.ts` lists for a
 * route. This walks the imports of every page and layout under `app/[locale]`,
 * finds the client components it reaches (a `"use client"` file, and anything
 * a client file imports), and checks that every key those components call
 * (`t("a.b")`, `t.rich`, `t.has`, a template's static prefix) is under a path
 * the route ships. A call it cannot read needs the whole namespace. A missing
 * key would show raw in the browser, so it fails here instead.
 */
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, normalize, relative, sep } from "node:path";
import { describe, expect, it } from "vitest";
import en from "../../messages/en.json";
import fa from "../../messages/fa.json";
import { namespacesFor, pickMessages, PUBLIC_NAMESPACES, ROUTE_NAMESPACES } from "./client-messages";

const SRC = normalize(join(__dirname, ".."));
const APP = join(SRC, "app", "[locale]");

function walkDir(dir: string, out: string[] = []): string[] {
  for (const name of readdirSync(dir)) {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) walkDir(full, out);
    else if (/^(page|layout|not-found|error)\.tsx$/.test(name)) out.push(full);
  }
  return out;
}

function resolveImport(from: string, spec: string): string | null {
  let base: string;
  if (spec.startsWith("@/")) base = join(SRC, spec.slice(2));
  else if (spec.startsWith(".")) base = join(dirname(from), spec);
  else return null;
  for (const candidate of [`${base}.tsx`, `${base}.ts`, join(base, "index.tsx"), join(base, "index.ts"), base]) {
    if (existsSync(candidate) && statSync(candidate).isFile()) return normalize(candidate);
  }
  return null;
}

type FileInfo = { client: boolean; imports: string[]; keys: string[] };

/**
 * The message paths a file's `useTranslations` handles reach. For each
 * `const x = useTranslations("NS.sub")`, a call `x("a.b")` (or `x.rich`,
 * `x.has`, `x.raw`, `x.markup`) needs `NS.sub.a.b`; a template key needs its
 * static prefix up to the last dot; a non-literal key, or `x` handed on as a
 * value, needs all of `NS.sub`. `useTranslations()` with no namespace is "*".
 */
export function keysUsed(source: string): string[] {
  const keys: string[] = [];
  for (const m of source.matchAll(/\b(?:const|let)\s+([A-Za-z_$][\w$]*)\s*=\s*useTranslations\(\s*(?:["']([^"']*)["'])?\s*\)/g)) {
    const name = m[1];
    const base = m[2];
    if (base === undefined) {
      keys.push("*");
      continue;
    }
    const join = (k: string) => (k ? `${base}.${k}` : base);
    const ident = name.replace(/\$/g, "\\$");
    const use = new RegExp(`(?<![\\w$.'"])${ident}\\b(?!\\s*=[^=])`, "g");
    for (const u of source.matchAll(use)) {
      const rest = source.slice((u.index ?? 0) + name.length);
      if (/^\s*=\s*useTranslations/.test(rest)) continue; // the declaration
      const call = rest.match(/^(?:\.(?:rich|has|raw|markup))?\(\s*(?:"([^"]*)"|'([^']*)'|`([^`]*)`)?/);
      if (call) {
        const literal = call[1] ?? call[2];
        if (literal !== undefined) keys.push(join(literal));
        else if (call[3] !== undefined) {
          // A template: its static head up to the last dot before the first `${`.
          const [head, ...dynamic] = call[3].split("${");
          keys.push(join(dynamic.length === 0 ? head : head.slice(0, Math.max(0, head.lastIndexOf(".")))));
        } else keys.push(base);
      } else if (/^\s*[,)}\]]/.test(rest)) {
        keys.push(base); // handed to a helper: any key
      }
    }
  }
  return keys;
}
const cache = new Map<string, FileInfo>();

function info(file: string): FileInfo {
  const hit = cache.get(file);
  if (hit) return hit;
  const source = readFileSync(file, "utf8");
  const client = /^\s*["']use client["']/.test(source);
  const imports = [
    ...source.matchAll(/(?:import|export)[^'"]*?from\s+["']([^"']+)["']/g),
    ...source.matchAll(/import\(\s*["']([^"']+)["']\s*\)/g),
  ]
    .map((m) => resolveImport(file, m[1]))
    .filter((f): f is string => f !== null);
  const result = { client, imports, keys: keysUsed(source) };
  cache.set(file, result);
  return result;
}

/** Message paths used by client code reachable from `entry`, with where each is used. */
function clientKeys(entry: string): Map<string, string> {
  const used = new Map<string, string>();
  const seen = new Set<string>();
  const visit = (file: string, inClient: boolean) => {
    const key = `${file}|${inClient}`;
    if (seen.has(key)) return;
    seen.add(key);
    const { client, imports, keys } = info(file);
    const isClient = inClient || client;
    if (isClient) for (const k of keys) if (!used.has(k)) used.set(k, relative(SRC, file));
    for (const next of imports) visit(next, isClient);
  };
  visit(entry, false);
  return used;
}

/** The route folder a file belongs to: the first segment after `[locale]`. */
function routeOf(file: string): string {
  const rel = relative(APP, file).split(sep);
  return rel.length > 1 ? rel[0] : "public";
}

const entries = walkDir(APP);

describe("client message namespaces", () => {
  it("finds the pages", () => {
    expect(entries.length).toBeGreaterThan(30);
  });

  it.each(entries.map((f) => [relative(APP, f), f]))("%s ships every key its client components use", (_, file) => {
    const shipped = namespacesFor(routeOf(file));
    const covered = (key: string) => shipped.some((p) => key === p || key.startsWith(`${p}.`));
    const missing = [...clientKeys(file)]
      .filter(([key]) => !covered(key))
      .map(([key, where]) => `${key === "*" ? "useTranslations() with no namespace" : key} (used in ${where})`);
    expect(missing).toEqual([]);
  });

  it("names only paths that exist in the catalog", () => {
    for (const path of [...PUBLIC_NAMESPACES, ...Object.values(ROUTE_NAMESPACES).flat()]) {
      let node: unknown = en;
      for (const part of path.split(".")) {
        node = typeof node === "object" && node !== null ? (node as Record<string, unknown>)[part] : undefined;
      }
      expect(node, path).toBeDefined();
    }
  });

  it("reads the keys a component calls", () => {
    const src = `
      const t = useTranslations("Landing");
      const tAdmin = useTranslations("Admin");
      t("brand"); t.rich("hero.title", {}); t(\`pricing.tiers.\${k}.title\`); t(\`\${k}\`);
      enumLabel(tAdmin, "role", r);
    `;
    expect(keysUsed(src).sort()).toEqual(["Admin", "Landing", "Landing.brand", "Landing.hero.title", "Landing.pricing.tiers"].sort());
  });

  it("picks dotted paths and merges overlaps", () => {
    const m = { A: { x: 1, y: { z: 2, w: 3 } }, B: { q: 4 } };
    expect(pickMessages(m, ["A.y.z", "B"])).toEqual({ A: { y: { z: 2 } }, B: { q: 4 } });
    expect(pickMessages(m, ["A.y.z", "A"])).toEqual({ A: m.A });
    expect(pickMessages(m, ["A.missing"])).toEqual({});
  });

  it("gives every scoped route folder a layout that uses it", () => {
    for (const route of Object.keys(ROUTE_NAMESPACES)) {
      const layout = join(APP, route, "layout.tsx");
      expect(existsSync(layout), `${route}/layout.tsx`).toBe(true);
      expect(readFileSync(layout, "utf8")).toContain(`<ScopedMessages route="${route}">`);
    }
  });

  it("keeps the public payload small (page weight)", () => {
    // Every public page carries this (twice: HTML and React payload). Persian
    // was 18 KB with whole namespaces and is under 4 KB by key; a whole
    // namespace slipping back in (Landing alone is about 10 KB) fails here.
    const bytes = (o: unknown) => new TextEncoder().encode(JSON.stringify(o)).length;
    expect(bytes(pickMessages(fa, namespacesFor("public")))).toBeLessThan(6 * 1024);
    expect(bytes(pickMessages(en, namespacesFor("public")))).toBeLessThan(6 * 1024);
  });
});
