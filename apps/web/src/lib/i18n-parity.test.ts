/**
 * Locale-catalog parity tests for the next-intl message catalogs.
 *
 * Persian is a first-class locale (CLAUDE.md): every user-facing string exists
 * in both `messages/en.json` and `messages/fa.json`, no message may be empty,
 * and the ICU arguments a message interpolates must be renderable in both
 * locales. A key present in one catalog only, or a placeholder used in one
 * locale only, is a runtime error for that locale.
 */
import { describe, expect, it, test } from "vitest";
import en from "../../messages/en.json";
import fa from "../../messages/fa.json";

type Catalog = Record<string, unknown>;

function flatten(obj: Catalog, prefix = "", out: Record<string, unknown> = {}): Record<string, unknown> {
  for (const [key, value] of Object.entries(obj)) {
    const path = prefix ? `${prefix}.${key}` : key;
    if (value !== null && typeof value === "object" && !Array.isArray(value)) {
      flatten(value as Catalog, path, out);
    } else {
      out[path] = value;
    }
  }
  return out;
}

/**
 * Extracts the set of ICU MessageFormat argument names a message consumes.
 *
 * A plain regex over `{word}` is not enough: plural/select branch bodies are
 * themselves brace-delimited messages (`{count, plural, one {# time}}`), so a
 * branch body like `{Free}` must NOT count as an argument while an argument
 * nested inside a branch body must. This is a small recursive-descent walk of
 * the ICU grammar subset used in these catalogs, including `''`/quoted-literal
 * escapes.
 */
function icuArgs(src: string): string[] {
  const args = new Set<string>();
  let i = 0;

  const skipWs = () => {
    while (i < src.length && /\s/.test(src[i])) i++;
  };

  // Skip the remainder of an already-open `{...}` group, brace-balanced.
  const skipBalanced = () => {
    let depth = 1;
    while (i < src.length && depth > 0) {
      if (src[i] === "{") depth++;
      else if (src[i] === "}") depth--;
      i++;
    }
  };

  const message = (stopAtCloseBrace: boolean): void => {
    while (i < src.length) {
      const ch = src[i];
      if (ch === "'") {
        if (src[i + 1] === "'") {
          i += 2; // literal apostrophe
          continue;
        }
        if (src[i + 1] === "{" || src[i + 1] === "}" || src[i + 1] === "#") {
          const close = src.indexOf("'", i + 2); // quoted literal text
          i = close === -1 ? src.length : close + 1;
          continue;
        }
        i++;
        continue;
      }
      if (ch === "}" && stopAtCloseBrace) return; // caller consumes it
      if (ch === "{") {
        i++;
        argument();
        continue;
      }
      i++;
    }
  };

  const argument = (): void => {
    const head = /^\s*([a-zA-Z0-9_]+)\s*/.exec(src.slice(i));
    if (!head) {
      skipBalanced();
      return;
    }
    args.add(head[1]);
    i += head[0].length;
    if (src[i] === "}") {
      i++; // {name}
      return;
    }
    if (src[i] !== ",") {
      skipBalanced();
      return;
    }
    i++; // consume ','
    const typeMatch = /^\s*([a-zA-Z]+)\s*/.exec(src.slice(i));
    if (!typeMatch) {
      skipBalanced();
      return;
    }
    const type = typeMatch[1];
    i += typeMatch[0].length;
    if (src[i] === "}") {
      i++; // {name, number}
      return;
    }
    if (src[i] === ",") {
      i++;
      if (type === "plural" || type === "select" || type === "selectordinal") {
        branches();
        skipWs();
        if (src[i] === "}") i++; // close of the plural/select argument
      } else {
        skipBalanced(); // style/skeleton — no nested arguments
      }
      return;
    }
    skipBalanced();
  };

  // Sequence of `selector {message}` inside a plural/select argument.
  const branches = (): void => {
    for (;;) {
      skipWs();
      if (i >= src.length || src[i] === "}") return;
      while (i < src.length && src[i] !== "{" && src[i] !== "}") i++; // selector
      if (src[i] !== "{") return;
      i++;
      message(true);
      if (src[i] === "}") i++;
    }
  };

  message(false);
  return [...args].sort();
}

const flatEnRaw = flatten(en);
const flatFaRaw = flatten(fa);

// BUG (documented below via test.fails): fa drops the {count} argument that
// the en message renders. Keep this list minimal — every entry must have a
// matching test.fails so a fix forces the entry's removal.
const KNOWN_PLACEHOLDER_MISMATCHES = new Set(["Payments.autoRenewNote"]);

describe("icuArgs helper (self-test)", () => {
  it("extracts simple and typed arguments", () => {
    expect(icuArgs("Hello {name}!")).toEqual(["name"]);
    expect(icuArgs("{remaining, number} of {total, number}")).toEqual(["remaining", "total"]);
    expect(icuArgs("no arguments at all")).toEqual([]);
  });

  it("does not mistake plural branch bodies for arguments", () => {
    expect(icuArgs("{count, plural, one {# item} other {Free}}")).toEqual(["count"]);
  });

  it("finds arguments nested inside plural branches", () => {
    expect(icuArgs("{count, plural, one {{name} waits} other {nobody}}")).toEqual(["count", "name"]);
  });

  it("ignores quoted literal braces", () => {
    expect(icuArgs("literal '{brace}' and {real}")).toEqual(["real"]);
  });
});

describe("en/fa deep key parity", () => {
  it("every en key exists in fa", () => {
    const missingInFa = Object.keys(flatEnRaw).filter((key) => !(key in flatFaRaw));
    expect(missingInFa).toEqual([]);
  });

  it("every fa key exists in en", () => {
    const missingInEn = Object.keys(flatFaRaw).filter((key) => !(key in flatEnRaw));
    expect(missingInEn).toEqual([]);
  });

  it("the deep key sets are identical", () => {
    expect(Object.keys(flatFaRaw).sort()).toEqual(Object.keys(flatEnRaw).sort());
  });

  it("both catalogs are non-trivial", () => {
    expect(Object.keys(flatEnRaw).length).toBeGreaterThan(100);
  });
});

describe("message values", () => {
  it("every leaf value is a string in both catalogs", () => {
    const nonString = [
      ...Object.entries(flatEnRaw).filter(([, v]) => typeof v !== "string").map(([k]) => `en:${k}`),
      ...Object.entries(flatFaRaw).filter(([, v]) => typeof v !== "string").map(([k]) => `fa:${k}`),
    ];
    expect(nonString).toEqual([]);
  });

  it("no message is empty or whitespace-only", () => {
    const empty = [
      ...Object.entries(flatEnRaw)
        .filter(([, v]) => typeof v === "string" && v.trim() === "")
        .map(([k]) => `en:${k}`),
      ...Object.entries(flatFaRaw)
        .filter(([, v]) => typeof v === "string" && v.trim() === "")
        .map(([k]) => `fa:${k}`),
    ];
    expect(empty).toEqual([]);
  });
});

describe("ICU placeholder parity", () => {
  const flatEn = flatEnRaw as Record<string, string>;
  const flatFa = flatFaRaw as Record<string, string>;

  it("every message consumes the same placeholder set in en and fa", () => {
    const mismatches: string[] = [];
    for (const key of Object.keys(flatEn)) {
      if (!(key in flatFa) || KNOWN_PLACEHOLDER_MISMATCHES.has(key)) continue;
      const enArgs = icuArgs(flatEn[key]);
      const faArgs = icuArgs(flatFa[key]);
      if (enArgs.join(",") !== faArgs.join(",")) {
        mismatches.push(`${key} — en: [${enArgs.join(", ")}] fa: [${faArgs.join(", ")}]`);
      }
    }
    expect(mismatches).toEqual([]);
  });

  // BUG: messages/fa.json:498 — "Payments.autoRenewNote" omits the {count}
  // argument that messages/en.json:498 interpolates ("only once all
  // {count, number} sessions ... have taken place"). The Persian copy hardcodes
  // "همهٔ جلسه‌های این پکیج" instead, so fa users never see the actual session
  // count. Expected correct behavior: both locales consume the same argument
  // set. When fa.json is fixed, this test will start "unexpectedly passing" —
  // then delete it and remove the key from KNOWN_PLACEHOLDER_MISMATCHES.
  test.fails("Payments.autoRenewNote consumes {count} in both locales", () => {
    expect(icuArgs(flatFa["Payments.autoRenewNote"])).toEqual(icuArgs(flatEn["Payments.autoRenewNote"]));
  });
});

describe("safety-critical strings", () => {
  // The crisis-scope notices must exist and be non-empty in BOTH locales —
  // crisis surfaces must never silently disappear for one language.
  const crisisKeys = [
    "Landing.crisisNotice",
    "Onboarding.crisisNotice",
    "Onboarding.crisisDetectedTitle",
    "Onboarding.crisisDetectedBody",
    "Messaging.crisisBanner",
    "Messaging.scopeNote",
  ];

  it.each(crisisKeys)("%s exists and is non-empty in both catalogs", (key) => {
    const enValue = flatEnRaw[key];
    const faValue = flatFaRaw[key];
    expect(typeof enValue).toBe("string");
    expect(typeof faValue).toBe("string");
    expect((enValue as string).trim().length).toBeGreaterThan(0);
    expect((faValue as string).trim().length).toBeGreaterThan(0);
  });
});

describe("fa is actually translated", () => {
  // Leaf values legitimately containing no Arabic-script characters: locale
  // names shown in their own script, and a Latin-format gift-code hint.
  const ALLOWED_LATIN_ONLY = new Set([
    "LocaleSwitcher.en",
    "Account.localeEn",
    "GiftCode.placeholder",
    // A keyboard shortcut and an example role key are typed in Latin.
    "Admin.shell.jumpShortcut",
    "Admin.acl.namePlaceholder",
  ]);

  it("every other fa message contains Arabic-script characters", () => {
    // Catches the "English pasted into fa.json" regression class, which key
    // parity alone cannot see.
    const latinOnly = Object.entries(flatFaRaw)
      .filter(
        ([key, value]) =>
          typeof value === "string" && !ALLOWED_LATIN_ONLY.has(key) && !/[؀-ۿ]/.test(value),
      )
      .map(([key]) => key);
    expect(latinOnly).toEqual([]);
  });
});

describe("locale switcher labels", () => {
  it("each language is named in its own script in both catalogs", () => {
    // The switcher must show each locale's native name regardless of the
    // active locale, so the labels are identical across catalogs.
    expect(en.LocaleSwitcher.fa).toBe("فارسی");
    expect(fa.LocaleSwitcher.fa).toBe("فارسی");
    expect(en.LocaleSwitcher.en).toBe("English");
    expect(fa.LocaleSwitcher.en).toBe("English");
  });
});
