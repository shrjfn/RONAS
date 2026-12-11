import { describe, expect, it } from "vitest";
import { dateFormatter, formatDate } from "./dates";

// 10 December 2026, 16:43 in Tehran: Thursday 19 Azar 1405.
const AT = Date.UTC(2026, 11, 10, 13, 13);
const TEHRAN = { timeZone: "Asia/Tehran" } as const;

describe("dateFormatter", () => {
  it("puts the Persian weekday first, with no Latin comma", () => {
    const full = dateFormatter("fa", { ...TEHRAN, dateStyle: "full" }).format(AT);
    expect(full).toBe("پنجشنبه ۱۹ آذر ۱۴۰۵");
    const parts = dateFormatter("fa", { ...TEHRAN, weekday: "long", day: "numeric", month: "long", year: "numeric" }).format(AT);
    expect(parts).toBe("پنجشنبه ۱۹ آذر ۱۴۰۵");
  });

  it("joins a Persian date and time with a Persian comma", () => {
    const short = dateFormatter("fa", { ...TEHRAN, dateStyle: "short", timeStyle: "short" }).format(AT);
    expect(short).toBe("۱۴۰۵/۹/۱۹، ۱۶:۴۳");
    const withWeekday = dateFormatter("fa", {
      ...TEHRAN,
      weekday: "long",
      day: "numeric",
      month: "long",
      hour: "2-digit",
      minute: "2-digit",
    }).format(AT);
    expect(withWeekday).toBe("پنجشنبه ۱۹ آذر، ۱۶:۴۳");
  });

  it("never leaves a Latin comma in Persian output", () => {
    const styles = ["full", "long", "medium", "short"] as const;
    for (const dateStyle of styles) {
      for (const timeStyle of [undefined, "short", "medium"] as const) {
        const out = dateFormatter("fa", { ...TEHRAN, dateStyle, timeStyle }).format(AT);
        expect(out, `${dateStyle}/${timeStyle}`).not.toContain(",");
        expect(out.length).toBeGreaterThan(0);
      }
    }
  });

  it("keeps time-only and weekday-only Persian formats", () => {
    expect(dateFormatter("fa", { ...TEHRAN, hour: "2-digit", minute: "2-digit" }).format(AT)).toBe("۱۶:۴۳");
    expect(dateFormatter("fa", { ...TEHRAN, weekday: "long" }).format(AT)).toBe("پنجشنبه");
  });

  it("leaves English to Intl", () => {
    const opts = { ...TEHRAN, dateStyle: "full", timeStyle: "short" } as const;
    expect(dateFormatter("en", opts).format(AT)).toBe(new Intl.DateTimeFormat("en", opts).format(AT));
  });

  it("formats strings and refuses invalid ones", () => {
    expect(formatDate("en", "2026-12-10T13:13:00Z", { timeZone: "UTC", dateStyle: "medium" })).toBe("Dec 10, 2026");
    expect(formatDate("fa", "not a date", { dateStyle: "medium" })).toBe("");
  });
});

describe("display dates go through dateFormatter", () => {
  it("has no direct Intl.DateTimeFormat for a display locale", async () => {
    const { readdirSync, readFileSync, statSync } = await import("node:fs");
    const { join } = await import("node:path");
    const root = join(__dirname, "..");
    const walk = (dir: string, out: string[] = []): string[] => {
      for (const name of readdirSync(dir)) {
        const full = join(dir, name);
        if (statSync(full).isDirectory()) walk(full, out);
        else if (/\.tsx?$/.test(name) && !/\.test\.tsx?$/.test(name)) out.push(full);
      }
      return out;
    };
    const offenders = walk(root)
      .filter((file) => !file.endsWith(join("lib", "dates.ts")))
      .filter((file) => /new Intl\.DateTimeFormat\((locale|lang)\b/.test(readFileSync(file, "utf8")))
      .map((file) => file.slice(root.length + 1));
    expect(offenders).toEqual([]);
  });
});
