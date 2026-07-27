import { beforeEach, describe, expect, it, vi } from "vitest";
import { Column, Param, SQL, StringChunk } from "drizzle-orm";
import { giftCodes, giftRedemptions } from "../../db/schema";

/**
 * gift-ledger.ts talks to the database through guarded single-statement
 * updates. These tests replace `db` with a recording fake so we can assert
 * the decision flow (what gets debited, restored, inserted, and in which
 * order) and inspect the SQL the module builds — in particular the
 * never-negative guard (`remaining_cents >= amount`) and the relative
 * `remaining_cents ± amount` adjustments that make the writes race-safe.
 */

type Row = Record<string, unknown>;
type WriteCall = { table: unknown; values: Row; where?: unknown };

const dbState = vi.hoisted(() => {
  const state = {
    /** row returned by db.query.giftCodes.findFirst */
    findFirstResult: undefined as Row | undefined,
    /** args of each findFirst call (to inspect the lookup condition) */
    findFirstArgs: [] as { where?: unknown }[],
    /** queued `.returning()` results, one entry per update() call in order */
    updateReturns: [] as Row[][],
    /** every update recorded: table + set values + where condition */
    updates: [] as WriteCall[],
    /** every insert recorded */
    inserts: [] as WriteCall[],
    /** when set, insert(...).values(...) rejects with this error */
    insertError: null as Error | null,
    reset() {
      state.findFirstResult = undefined;
      state.findFirstArgs = [];
      state.updateReturns = [];
      state.updates = [];
      state.inserts = [];
      state.insertError = null;
    },
  };
  return state;
});

vi.mock("server-only", () => ({}));
vi.mock("@/db/schema", () => import("../../db/schema"));
vi.mock("@/db", () => ({
  db: {
    query: {
      giftCodes: {
        findFirst: async (args: { where?: unknown }) => {
          dbState.findFirstArgs.push(args);
          return dbState.findFirstResult;
        },
      },
    },
    update(table: unknown) {
      const call: WriteCall = { table, values: {} };
      return {
        set(values: Row) {
          call.values = values;
          return {
            where(condition: unknown) {
              call.where = condition;
              dbState.updates.push(call);
              const rows = dbState.updateReturns.shift() ?? [];
              return {
                returning: async () => rows,
                // settleGiftHold / restoreBalance await the chain directly
                then(
                  onFulfilled?: ((value: Row[]) => unknown) | null,
                  onRejected?: ((reason: unknown) => unknown) | null
                ) {
                  return Promise.resolve(rows).then(onFulfilled, onRejected);
                },
              };
            },
          };
        },
      };
    },
    insert(table: unknown) {
      return {
        values: async (values: Row) => {
          dbState.inserts.push({ table, values });
          if (dbState.insertError) throw dbState.insertError;
        },
      };
    },
  },
}));

import { holdGiftCredit, quoteGiftCode, refundGiftCredit, settleGiftHold } from "./gift-ledger";

/** All bound values inside a drizzle SQL tree (eq/gte params and raw numbers). */
function sqlParams(node: unknown): unknown[] {
  if (node instanceof SQL) return node.queryChunks.flatMap(sqlParams);
  if (node instanceof Param) return [node.value];
  if (Array.isArray(node)) return node.flatMap(sqlParams); // inArray value lists
  if (typeof node === "number" || typeof node === "boolean" || typeof node === "string") {
    return [node];
  }
  return [];
}

/**
 * Rendered shape of a drizzle SQL tree — column names and operators, params
 * as `?`. Params alone can't distinguish `remaining - x` from `remaining + x`
 * or `>=` from `<=`, and for money movement the direction IS the behavior.
 */
function sqlText(node: unknown): string {
  if (node instanceof SQL) return node.queryChunks.map(sqlText).join("");
  if (node instanceof StringChunk) return node.value.join("");
  if (node instanceof Param) return "?";
  if (node instanceof Column) return node.name;
  // raw values interpolated into a sql`` template stay primitive chunks
  if (typeof node === "number" || typeof node === "boolean" || typeof node === "string") {
    return "?";
  }
  return "";
}

function activeCode(over: Partial<Row> = {}): Row {
  return {
    id: "gc_1",
    code: "ABCD2345JKMN",
    amountCents: 20_000,
    remainingCents: 6_000,
    currency: "USD",
    recipientEmail: null,
    status: "active",
    expiresAt: null,
    ...over,
  };
}

const quoteArgs = {
  code: "ABCD2345JKMN",
  priceCents: 9_000,
  currency: "USD",
  email: "client@example.com",
  now: new Date("2026-07-01T12:00:00Z"),
};

beforeEach(() => {
  dbState.reset();
});

describe("quoteGiftCode — lookup and rejections", () => {
  it("rejects input that normalizes to nothing without touching the database", async () => {
    for (const raw of ["", "   ", "----", "!!؟؟"]) {
      const result = await quoteGiftCode({ ...quoteArgs, code: raw });
      expect(result).toEqual({ ok: false, reason: "not_found" });
    }
    expect(dbState.findFirstArgs).toHaveLength(0);
  });

  it("returns not_found for an unknown code", async () => {
    dbState.findFirstResult = undefined;
    const result = await quoteGiftCode(quoteArgs);
    expect(result).toEqual({ ok: false, reason: "not_found" });
    expect(dbState.findFirstArgs).toHaveLength(1);
  });

  it("looks the code up in canonical form (case, separators, Persian digits)", async () => {
    dbState.findFirstResult = activeCode();
    // lower case, dashes, and Persian digits ۲۳۴۵ — as retyped from a card
    const result = await quoteGiftCode({ ...quoteArgs, code: "abcd-۲۳۴۵-jkmn" });
    expect(result.ok).toBe(true);
    expect(sqlParams(dbState.findFirstArgs[0]?.where)).toContain("ABCD2345JKMN");
  });

  it("passes rejection reasons through untouched", async () => {
    const cases: [Row, string][] = [
      [activeCode({ status: "void" }), "void"],
      [activeCode({ expiresAt: new Date("2026-06-30T12:00:00Z") }), "expired"],
      // boundary: a code expiring exactly now is already expired
      [activeCode({ expiresAt: quoteArgs.now }), "expired"],
      [activeCode({ remainingCents: 0 }), "spent"],
      [activeCode({ currency: "EUR" }), "currency"],
      [activeCode({ recipientEmail: "someone.else@example.com" }), "recipient"],
    ];
    for (const [row, reason] of cases) {
      dbState.findFirstResult = row;
      expect(await quoteGiftCode(quoteArgs)).toEqual({ ok: false, reason });
    }
  });

  it("accepts a code that expires just after now (only <= now is expired)", async () => {
    // pins the other side of the expiry boundary: an inverted comparison
    // (`>= now`) would reject every still-valid dated code
    dbState.findFirstResult = activeCode({ expiresAt: new Date(quoteArgs.now.getTime() + 1) });
    const result = await quoteGiftCode(quoteArgs);
    expect(result.ok).toBe(true);
  });

  it("matches the named recipient case- and whitespace-insensitively", async () => {
    dbState.findFirstResult = activeCode({ recipientEmail: "Client@Example.com " });
    const result = await quoteGiftCode({ ...quoteArgs, email: " client@example.COM" });
    expect(result.ok).toBe(true);
  });
});

describe("quoteGiftCode — settlement math (integer minor units)", () => {
  it("covers the whole price when the balance allows, charging nothing", async () => {
    dbState.findFirstResult = activeCode({ remainingCents: 20_000 });
    const result = await quoteGiftCode(quoteArgs);
    expect(result).toEqual({
      ok: true,
      quote: { giftCodeId: "gc_1", creditCents: 9_000, chargeCents: 0, currency: "USD" },
    });
  });

  it("splits price between balance and card when the balance is short", async () => {
    dbState.findFirstResult = activeCode({ remainingCents: 6_000 });
    const result = await quoteGiftCode(quoteArgs);
    expect(result).toEqual({
      ok: true,
      quote: { giftCodeId: "gc_1", creditCents: 6_000, chargeCents: 3_000, currency: "USD" },
    });
  });

  it("shaves the credit so the card charge never falls under the 50¢ minimum", async () => {
    // naive split would charge 9000 - 8980 = 20¢, which Stripe refuses
    dbState.findFirstResult = activeCode({ remainingCents: 8_980 });
    const result = await quoteGiftCode(quoteArgs);
    expect(result).toEqual({
      ok: true,
      quote: { giftCodeId: "gc_1", creditCents: 8_950, chargeCents: 50, currency: "USD" },
    });
  });

  it("rejects a balance too small to leave a chargeable remainder", async () => {
    // 20¢ toward a 50¢ session would leave a 30¢ charge; shaving pushes the
    // credit to zero, so the code must stay untouched for a cheaper session.
    dbState.findFirstResult = activeCode({ remainingCents: 20 });
    const result = await quoteGiftCode({ ...quoteArgs, priceCents: 50 });
    expect(result).toEqual({ ok: false, reason: "too_small" });
  });

  it("returns the code's stored currency on the quote", async () => {
    dbState.findFirstResult = activeCode({ currency: "eur" });
    const result = await quoteGiftCode({ ...quoteArgs, currency: "EUR" });
    expect(result.ok).toBe(true);
    if (result.ok) expect(result.quote.currency).toBe("eur");
  });

  it("holds the ledger invariants across price × balance combinations", async () => {
    const prices = [1, 49, 50, 51, 99, 100, 5_000, 9_999];
    const balances = [1, 25, 49, 50, 51, 4_999, 5_000, 12_345];
    for (const priceCents of prices) {
      for (const remainingCents of balances) {
        dbState.findFirstResult = activeCode({ remainingCents });
        const result = await quoteGiftCode({ ...quoteArgs, priceCents });
        if (result.ok) {
          const { creditCents, chargeCents } = result.quote;
          expect(Number.isInteger(creditCents)).toBe(true);
          expect(Number.isInteger(chargeCents)).toBe(true);
          // never negative, never overdrawn, always sums to the price
          expect(creditCents).toBeGreaterThan(0);
          expect(chargeCents).toBeGreaterThanOrEqual(0);
          expect(creditCents).toBeLessThanOrEqual(remainingCents);
          expect(creditCents + chargeCents).toBe(priceCents);
          // the remainder is either nothing or at least the card minimum
          expect(chargeCents === 0 || chargeCents >= 50).toBe(true);
        } else {
          expect(result.reason).toBe("too_small");
        }
      }
    }
  });

  it("rejects non-integer and negative prices (money is integer cents)", async () => {
    dbState.findFirstResult = activeCode();
    await expect(quoteGiftCode({ ...quoteArgs, priceCents: 100.5 })).rejects.toThrow();
    await expect(quoteGiftCode({ ...quoteArgs, priceCents: -1 })).rejects.toThrow();
  });
});

describe("holdGiftCredit", () => {
  const holdArgs = {
    giftCodeId: "gc_1",
    clientId: "cp_1",
    bookingId: "bk_1",
    amountCents: 2_500,
  };

  it("refuses zero or negative amounts without touching the database", async () => {
    expect(await holdGiftCredit({ ...holdArgs, amountCents: 0 })).toBe(false);
    expect(await holdGiftCredit({ ...holdArgs, amountCents: -100 })).toBe(false);
    expect(dbState.updates).toHaveLength(0);
    expect(dbState.inserts).toHaveLength(0);
  });

  it("debits with a guard and records the hold in the ledger", async () => {
    dbState.updateReturns = [[{ id: "gc_1" }]];
    expect(await holdGiftCredit(holdArgs)).toBe(true);

    expect(dbState.updates).toHaveLength(1);
    const debit = dbState.updates[0];
    expect(debit.table).toBe(giftCodes);
    // a relative `remaining - amount` expression, not a read-modify-write value
    expect(debit.values.remainingCents).toBeInstanceOf(SQL);
    expect(sqlParams(debit.values.remainingCents)).toContain(2_500);
    // ...and it is a *debit* — a flipped sign would credit money on every hold
    expect(sqlText(debit.values.remainingCents)).toBe("remaining_cents - ?");
    // the guard: only an active code whose balance still covers the amount —
    // this is what keeps a balance from ever going negative under races
    expect(sqlParams(debit.where)).toEqual(expect.arrayContaining(["gc_1", "active", 2_500]));
    expect(sqlText(debit.where)).toContain("remaining_cents >= ?");

    expect(dbState.inserts).toHaveLength(1);
    expect(dbState.inserts[0].table).toBe(giftRedemptions);
    expect(dbState.inserts[0].values).toEqual({
      giftCodeId: "gc_1",
      clientId: "cp_1",
      bookingId: "bk_1",
      amountCents: 2_500,
    });
  });

  it("returns false and writes no ledger row when the guarded debit matches nothing", async () => {
    // spent / voided / raced away in between — zero rows updated
    dbState.updateReturns = [[]];
    expect(await holdGiftCredit(holdArgs)).toBe(false);
    expect(dbState.updates).toHaveLength(1);
    expect(dbState.inserts).toHaveLength(0);
  });

  it("restores the debited amount when the ledger insert fails (duplicate booking)", async () => {
    dbState.updateReturns = [[{ id: "gc_1" }]];
    dbState.insertError = new Error("UNIQUE constraint failed: gift_redemptions.booking_id");
    expect(await holdGiftCredit(holdArgs)).toBe(false);

    // debit, then the compensating credit back onto the same code
    expect(dbState.updates).toHaveLength(2);
    const restore = dbState.updates[1];
    expect(restore.table).toBe(giftCodes);
    expect(restore.values.remainingCents).toBeInstanceOf(SQL);
    expect(sqlParams(restore.values.remainingCents)).toContain(2_500);
    // the compensation credits the money back — an addition, not another debit
    expect(sqlText(restore.values.remainingCents)).toBe("remaining_cents + ?");
    expect(sqlParams(restore.where)).toContain("gc_1");
  });
});

describe("settleGiftHold", () => {
  it("consumes only a currently-held redemption for that booking", async () => {
    await settleGiftHold("bk_1");
    expect(dbState.updates).toHaveLength(1);
    const settle = dbState.updates[0];
    expect(settle.table).toBe(giftRedemptions);
    expect(settle.values.status).toBe("consumed");
    // the held → consumed transition is the idempotency guard
    expect(sqlParams(settle.where)).toEqual(expect.arrayContaining(["bk_1", "held"]));
    expect(sqlParams(settle.where)).not.toContain("released");
  });
});

describe("refundGiftCredit", () => {
  it("releases the redemption and returns the amount to the code", async () => {
    dbState.updateReturns = [[{ giftCodeId: "gc_1", amountCents: 1_500 }]];
    await refundGiftCredit("bk_1");

    expect(dbState.updates).toHaveLength(2);
    const release = dbState.updates[0];
    expect(release.table).toBe(giftRedemptions);
    expect(release.values.status).toBe("released");
    // both a pending hold and an already-consumed redemption are refundable
    expect(sqlParams(release.where)).toEqual(expect.arrayContaining(["bk_1", "held", "consumed"]));

    const restore = dbState.updates[1];
    expect(restore.table).toBe(giftCodes);
    expect(restore.values.remainingCents).toBeInstanceOf(SQL);
    expect(sqlParams(restore.values.remainingCents)).toContain(1_500);
    expect(sqlText(restore.values.remainingCents)).toBe("remaining_cents + ?");
    expect(sqlParams(restore.where)).toContain("gc_1");
  });

  it("restores nothing when no held/consumed row matches (already refunded or forfeited)", async () => {
    // replayed webhook / second cancel: the status guard matches zero rows,
    // so the amount is returned exactly once overall
    dbState.updateReturns = [[]];
    await refundGiftCredit("bk_1");
    expect(dbState.updates).toHaveLength(1);
    expect(dbState.updates[0].table).toBe(giftRedemptions);
  });

  it("restores each released row to its own code", async () => {
    dbState.updateReturns = [
      [
        { giftCodeId: "gc_1", amountCents: 1_000 },
        { giftCodeId: "gc_2", amountCents: 2_000 },
      ],
    ];
    await refundGiftCredit("bk_1");
    const restores = dbState.updates.slice(1);
    expect(restores).toHaveLength(2);
    expect(sqlParams(restores[0].where)).toContain("gc_1");
    expect(sqlParams(restores[0].values.remainingCents)).toContain(1_000);
    expect(sqlParams(restores[1].where)).toContain("gc_2");
    expect(sqlParams(restores[1].values.remainingCents)).toContain(2_000);
  });
});
