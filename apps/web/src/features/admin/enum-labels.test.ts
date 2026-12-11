/**
 * Admin screens show enum values through labels, never raw (audit F-27).
 */
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import en from "../../../messages/en.json";
import fa from "../../../messages/fa.json";
import { ADMIN_ENUMS, enumLabel } from "./enum-labels";

type Catalog = { Admin: { enum: Record<string, Record<string, string>> } };

function files(dir: string, out: string[] = []): string[] {
  for (const name of readdirSync(dir)) {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) files(full, out);
    else if (name.endsWith(".tsx")) out.push(full);
  }
  return out;
}

describe("admin enum labels", () => {
  it.each([
    ["en", en as unknown as Catalog],
    ["fa", fa as unknown as Catalog],
  ])("labels every value in %s", (_, catalog) => {
    for (const [group, values] of Object.entries(ADMIN_ENUMS)) {
      for (const value of values) {
        expect(catalog.Admin.enum[group]?.[value], `${group}.${value}`).toBeTruthy();
      }
    }
  });

  it("falls back to the raw value for one the catalog does not know", () => {
    const t = Object.assign((key: string) => `label:${key}`, { has: (key: string) => key === "enum.role.client" });
    expect(enumLabel(t, "role", "client")).toBe("label:enum.role.client");
    expect(enumLabel(t, "role", "auditor")).toBe("auditor");
  });

  it("leaves no enum field rendered raw on an admin screen", () => {
    const root = join(__dirname, "..", "..");
    const sources = [
      ...files(join(root, "features", "admin")),
      ...files(join(root, "features", "vetting")),
      ...files(join(root, "app", "[locale]", "admin")),
    ];
    // `{row.status}` as JSX text; `${row.status}` inside a message key is fine.
    const raw = /(?<!\$)\{[\w.?]+\.(status|role|paymentStatus|paymentProvider|format|type|kind|stage|outcome|vettingStatus)\}/;
    const offenders = sources.flatMap((file) =>
      readFileSync(file, "utf8")
        .split("\n")
        .map((line, i) => [line, i] as const)
        .filter(([line]) => raw.test(line))
        .map(([line, i]) => `${file.slice(root.length + 1)}:${i + 1}: ${line.trim()}`),
    );
    expect(offenders).toEqual([]);
  });
});
