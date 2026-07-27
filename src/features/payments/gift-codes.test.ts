import { describe, expect, it } from "vitest";
import {
  checkGiftCode,
  formatGiftCode,
  generateGiftCode,
  GIFT_CODE_LENGTH,
  MIN_CHARGE_CENTS,
  normalizeGiftCode,
  settleGiftCredit,
  type GiftCodeState,
} from "./gift-codes";

const NOW = new Date("2026-03-01T12:00:00Z");

function code(overrides: Partial<GiftCodeState> = {}): GiftCodeState {
  return {
    status: "active",
    remainingCents: 5000,
    currency: "USD",
    expiresAt: null,
    recipientEmail: null,
    ...overrides,
  };
}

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

describe("generateGiftCode", () => {
  it("returns codes of the expected length from the safe alphabet", () => {
    for (let i = 0; i < 200; i++) {
      const generated = generateGiftCode();
      expect(generated).toHaveLength(GIFT_CODE_LENGTH);
      // No look-alikes: I, L, O, U, 0 and 1 are never emitted.
      expect(generated).toMatch(/^[ABCDEFGHJKMNPQRSTVWXYZ23456789]+$/);
      // Generated codes are already canonical.
      expect(normalizeGiftCode(generated)).toBe(generated);
    }
  });

  it("does not repeat itself", () => {
    const seen = new Set(Array.from({ length: 500 }, () => generateGiftCode()));
    expect(seen.size).toBe(500);
  });
});

describe("checkGiftCode", () => {
  const ctx = { currency: "USD", email: "client@example.com", now: NOW };

  it("accepts a live code", () => {
    expect(checkGiftCode(code(), ctx)).toBeNull();
  });

  it("rejects voided, spent and expired codes", () => {
    expect(checkGiftCode(code({ status: "void" }), ctx)).toBe("void");
    expect(checkGiftCode(code({ remainingCents: 0 }), ctx)).toBe("spent");
    expect(checkGiftCode(code({ expiresAt: new Date("2026-02-28T00:00:00Z") }), ctx)).toBe("expired");
  });

  it("treats the expiry instant itself as expired, and a later one as live", () => {
    expect(checkGiftCode(code({ expiresAt: NOW }), ctx)).toBe("expired");
    expect(checkGiftCode(code({ expiresAt: new Date(NOW.getTime() + 1) }), ctx)).toBeNull();
  });

  it("rejects a code issued in another currency", () => {
    expect(checkGiftCode(code({ currency: "EUR" }), ctx)).toBe("currency");
    // ...but currency codes compare case-insensitively.
    expect(checkGiftCode(code({ currency: "usd" }), ctx)).toBeNull();
  });

  it("honours a named recipient, case- and space-insensitively", () => {
    expect(checkGiftCode(code({ recipientEmail: "someone@else.com" }), ctx)).toBe("recipient");
    expect(checkGiftCode(code({ recipientEmail: " Client@Example.com " }), ctx)).toBeNull();
  });

  it("checks the code's own state before the redeemer's", () => {
    // A voided code reads as voided even to the wrong recipient — the
    // holder learns nothing about who it was for.
    expect(checkGiftCode(code({ status: "void", recipientEmail: "someone@else.com" }), ctx)).toBe("void");
  });
});

describe("settleGiftCredit", () => {
  it("covers a session outright when the balance allows", () => {
    expect(settleGiftCredit(5000, 5000)).toEqual({ creditCents: 5000, chargeCents: 0 });
    expect(settleGiftCredit(5000, 9000)).toEqual({ creditCents: 5000, chargeCents: 0 });
  });

  it("covers part of a session and charges the rest", () => {
    expect(settleGiftCredit(5000, 2000)).toEqual({ creditCents: 2000, chargeCents: 3000 });
  });

  it("shaves the credit so the remainder clears the processor minimum", () => {
    // 5000 - 4980 = 20, which no card network will charge; charge 50 instead
    // and leave the extra 30 on the code.
    expect(settleGiftCredit(5000, 4980)).toEqual({ creditCents: 4950, chargeCents: 50 });
    // Exactly at the minimum, nothing is shaved.
    expect(settleGiftCredit(5000, 4950)).toEqual({ creditCents: 4950, chargeCents: 50 });
  });

  it("never overdraws the balance while shaving", () => {
    // Price below the minimum with a partial balance: no usable credit.
    expect(settleGiftCredit(40, 20)).toEqual({ creditCents: 0, chargeCents: 40 });
    // ...but a balance that covers the whole price still covers it.
    expect(settleGiftCredit(40, 40)).toEqual({ creditCents: 40, chargeCents: 0 });
  });

  it("yields nothing from an empty balance", () => {
    expect(settleGiftCredit(5000, 0)).toEqual({ creditCents: 0, chargeCents: 5000 });
  });

  it("keeps the split exact, integral and non-negative", () => {
    for (const price of [0, 1, 49, 50, 99, 3000, 5000, 12_900]) {
      for (const balance of [0, 1, 49, 50, 51, 2999, 5000, 20_000]) {
        const { creditCents, chargeCents } = settleGiftCredit(price, balance);
        expect(creditCents + chargeCents).toBe(price);
        expect(Number.isInteger(creditCents)).toBe(true);
        expect(creditCents).toBeGreaterThanOrEqual(0);
        expect(creditCents).toBeLessThanOrEqual(balance);
        expect(chargeCents).toBeGreaterThanOrEqual(0);
        // A gift never turns a chargeable price into an uncollectable
        // remainder: the client either pays nothing or pays the minimum.
        // (A price already below the minimum stays as unchargeable as it was.)
        if (price === 0 || price >= MIN_CHARGE_CENTS) {
          expect(chargeCents === 0 || chargeCents >= MIN_CHARGE_CENTS).toBe(true);
        }
      }
    }
  });

  it("rejects invalid input", () => {
    expect(() => settleGiftCredit(12.5, 5000)).toThrow();
    expect(() => settleGiftCredit(-1, 5000)).toThrow();
    expect(() => settleGiftCredit(5000, -1)).toThrow();
    expect(() => settleGiftCredit(5000, 10.5)).toThrow();
  });
});
