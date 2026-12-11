/**
 * Every client component gets the message namespaces it uses (audit F-35).
 *
 * The browser only receives the namespaces `client-messages.ts` lists for a
 * route. This walks the imports of every page and layout under `app/[locale]`,
 * finds the client components it reaches (a `"use client"` file, and anything
 * a client file imports), and checks that each `useTranslations("X")` there
 * names a namespace the route ships. A missing one would show raw keys in the
 * browser, so it fails here instead.
 */
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, normalize, relative, sep } from "node:path";
import { describe, expect, it } from "vitest";
import en from "../../messages/en.json";
import { namespacesFor, pickMessages, PUBLIC_NAMESPACES, ROUTE_NAMESPACES } from "./client-messages";

const SRC = normalize(join(__dirname, ".."));
const APP = join(SRC, "app", "[locale]");

function walkDir(dir: string, out: string[] = []): string[] {
  for (const name of readdirSync(dir)) {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) walkDir(full, out);
    else if (/^(page|layout|not-found)\.tsx$/.test(name)) out.push(full);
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

type FileInfo = { client: boolean; imports: string[]; namespaces: string[] };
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
  const namespaces = [...source.matchAll(/useTranslations\(\s*(?:["']([^"']+)["'])?\s*\)/g)].map((m) =>
    m[1] ? m[1].split(".")[0] : "*",
  );
  const result = { client, imports, namespaces };
  cache.set(file, result);
  return result;
}

/** Namespaces used by client code reachable from `entry`, with where each is used. */
function clientNamespaces(entry: string): Map<string, string> {
  const used = new Map<string, string>();
  const seen = new Set<string>();
  const visit = (file: string, inClient: boolean) => {
    const key = `${file}|${inClient}`;
    if (seen.has(key)) return;
    seen.add(key);
    const { client, imports, namespaces } = info(file);
    const isClient = inClient || client;
    if (isClient) for (const ns of namespaces) if (!used.has(ns)) used.set(ns, relative(SRC, file));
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

  it.each(entries.map((f) => [relative(APP, f), f]))("%s ships every namespace its client components use", (_, file) => {
    const shipped = new Set(namespacesFor(routeOf(file)));
    const missing = [...clientNamespaces(file)]
      .filter(([ns]) => !shipped.has(ns))
      .map(([ns, where]) => `${ns === "*" ? "useTranslations() with no namespace" : ns} (used in ${where})`);
    expect(missing).toEqual([]);
  });

  it("names only namespaces that exist", () => {
    const known = new Set(Object.keys(en));
    for (const ns of [...PUBLIC_NAMESPACES, ...Object.values(ROUTE_NAMESPACES).flat()]) {
      expect(known.has(ns), ns).toBe(true);
    }
  });

  it("gives every scoped route folder a layout that uses it", () => {
    for (const route of Object.keys(ROUTE_NAMESPACES)) {
      const layout = join(APP, route, "layout.tsx");
      expect(existsSync(layout), `${route}/layout.tsx`).toBe(true);
      expect(readFileSync(layout, "utf8")).toContain(`<ScopedMessages route="${route}">`);
    }
  });

  it("keeps public pages well under the full catalog", () => {
    const full = JSON.stringify(en).length;
    const shipped = JSON.stringify(pickMessages(en, namespacesFor("public"))).length;
    expect(shipped).toBeLessThan(full / 3);
  });
});
