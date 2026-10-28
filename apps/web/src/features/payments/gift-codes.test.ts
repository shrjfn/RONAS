import { describe, expect, it } from "vitest";
import { formatGiftCode, normalizeGiftCode } from "./gift-codes";

describe("normalizeGiftCode", () => {
  it("upper-cases and drops separators", () => {
    expect(normalizeGiftCode("abcd-efgh jkmn")).toBe("ABCDEFGHJKMN");
  });

  it("folds Persian and Arabic-Indic digits to ASCII", () => {
    // A Persian keyboard types ۲۳۴۵ for 2345 — the same code either way.
    expect(normalizeGiftCode("ABCD-۲۳۴۵-EFGH")).toBe("ABCD2345EFGH");
    expect(normalizeGiftCode("ABCD-٢٣٤٥-EFGH")).toBe("ABCD2345EFGH");
  });

  it("drops anything that isn't alphanumeric", () => {
    expect(normalizeGiftCode("  ab*cd\n_ef  ")).toBe("ABCDEF");
    expect(normalizeGiftCode("—")).toBe("");
  });
});

describe("formatGiftCode", () => {
  it("groups a full code in fours", () => {
    expect(formatGiftCode("abcdefghjkmn")).toBe("ABCD-EFGH-JKMN");
  });

  it("is idempotent over its own output", () => {
    const once = formatGiftCode("ABCDEFGHJKMN");
    expect(formatGiftCode(once)).toBe(once);
  });

  it("leaves a trailing partial group alone", () => {
    expect(formatGiftCode("ABCDEF")).toBe("ABCD-EF");
  });
});
