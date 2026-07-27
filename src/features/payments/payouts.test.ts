import { beforeEach, describe, expect, it, vi } from "vitest";
import { computePayoutSplit } from "./fees";

/**
 * payouts.ts is a server module: it imports the db client, the Stripe client
 * factory, and "server-only" at the top level. All three are mocked here so
 * the suite runs with no database, no network, and no env secrets — what is
 * exercised is the guard logic and the exact integer amounts the function
 * forwards to Stripe.
 */

const h = vi.hoisted(() => {
  const transfersCreate = vi.fn();
  const findBooking = vi.fn();
  const findTherapist = vi.fn();
  const updateWhere = vi.fn();
  // Bare vi.fn() (implementation via mockReturnValue) keeps the parameter
  // type as any[], so mock.calls[0][0] stays inspectable under strict TS.
  const updateSet = vi.fn();
  updateSet.mockReturnValue({ where: updateWhere });
  const update = vi.fn();
  update.mockReturnValue({ set: updateSet });
  const state = {
    stripe: null as { transfers: { create: typeof transfersCreate } } | null,
  };
  return { transfersCreate, findBooking, findTherapist, updateWhere, updateSet, update, state };
});

// No vitest config maps the `@/*` tsconfig alias, so the specifiers below are
// registered as raw ids (factories are mandatory) and the schema mock simply
// re-exports the real, resolvable relative module.
vi.mock("server-only", () => ({}));

vi.mock("@/db/schema", () => import("../../db/schema"));

vi.mock("@/db", () => ({
  db: {
    query: {
      bookings: { findFirst: h.findBooking },
      therapistProfiles: { findFirst: h.findTherapist },
    },
    update: h.update,
  },
}));

vi.mock("@/lib/stripe", () => ({
  getStripe: () => h.state.stripe,
}));

import { eq } from "drizzle-orm";
import { bookings, therapistProfiles } from "../../db/schema";
import { payTherapistForCoveredBooking } from "./payouts";

const BOOKING_ID = "bk_0001";
const THERAPIST_ID = "th_0001";
const ACCOUNT_ID = "acct_therapist_1";

type BookingRow = {
  id: string;
  therapistId: string;
  stripeTransferId: string | null;
  therapistPayoutCents: number;
  currency: string;
};

type TherapistRow = {
  id: string;
  payoutsEnabled: boolean;
  stripeAccountId: string | null;
};

function makeBooking(overrides: Partial<BookingRow> = {}): BookingRow {
  return {
    id: BOOKING_ID,
    therapistId: THERAPIST_ID,
    stripeTransferId: null,
    therapistPayoutCents: 3750,
    currency: "USD",
    ...overrides,
  };
}

function makeTherapist(overrides: Partial<TherapistRow> = {}): TherapistRow {
  return {
    id: THERAPIST_ID,
    payoutsEnabled: true,
    stripeAccountId: ACCOUNT_ID,
    ...overrides,
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  h.state.stripe = { transfers: { create: h.transfersCreate } };
  h.transfersCreate.mockResolvedValue({ id: "tr_new" });
  h.findBooking.mockResolvedValue(makeBooking());
  h.findTherapist.mockResolvedValue(makeTherapist());
  h.updateWhere.mockResolvedValue(undefined);
});

describe("payTherapistForCoveredBooking — guards", () => {
  it("does nothing when Stripe is not configured (local dev without keys)", async () => {
    h.state.stripe = null;
    await payTherapistForCoveredBooking(BOOKING_ID);
    expect(h.findBooking).not.toHaveBeenCalled();
    expect(h.transfersCreate).not.toHaveBeenCalled();
    expect(h.update).not.toHaveBeenCalled();
  });

  it("skips a booking that does not exist", async () => {
    h.findBooking.mockResolvedValue(undefined);
    await payTherapistForCoveredBooking("bk_missing");
    expect(h.findTherapist).not.toHaveBeenCalled();
    expect(h.transfersCreate).not.toHaveBeenCalled();
    expect(h.update).not.toHaveBeenCalled();
  });

  it("is idempotent: a booking that already carries a transfer id is not paid again", async () => {
    h.findBooking.mockResolvedValue(makeBooking({ stripeTransferId: "tr_already_done" }));
    await payTherapistForCoveredBooking(BOOKING_ID);
    expect(h.findTherapist).not.toHaveBeenCalled();
    expect(h.transfersCreate).not.toHaveBeenCalled();
    expect(h.update).not.toHaveBeenCalled();
  });

  it("skips a zero payout (100% platform-fee edge of the split)", async () => {
    h.findBooking.mockResolvedValue(makeBooking({ therapistPayoutCents: 0 }));
    await payTherapistForCoveredBooking(BOOKING_ID);
    // Guard fires before the therapist lookup, not after.
    expect(h.findTherapist).not.toHaveBeenCalled();
    expect(h.transfersCreate).not.toHaveBeenCalled();
    expect(h.update).not.toHaveBeenCalled();
  });

  it("refuses a negative payout rather than reversing money", async () => {
    h.findBooking.mockResolvedValue(makeBooking({ therapistPayoutCents: -100 }));
    await payTherapistForCoveredBooking(BOOKING_ID);
    expect(h.transfersCreate).not.toHaveBeenCalled();
  });

  it("skips when the therapist profile is missing", async () => {
    h.findTherapist.mockResolvedValue(undefined);
    await payTherapistForCoveredBooking(BOOKING_ID);
    expect(h.transfersCreate).not.toHaveBeenCalled();
    expect(h.update).not.toHaveBeenCalled();
  });

  it("leaves the payout owed while Connect onboarding is unfinished", async () => {
    h.findTherapist.mockResolvedValue(makeTherapist({ payoutsEnabled: false }));
    await payTherapistForCoveredBooking(BOOKING_ID);
    // No transfer AND no db write: stripeTransferId stays null so
    // settleOwedPayouts can pick this booking up later.
    expect(h.transfersCreate).not.toHaveBeenCalled();
    expect(h.update).not.toHaveBeenCalled();
  });

  it("skips when the connected account id is missing even if payouts are flagged enabled", async () => {
    h.findTherapist.mockResolvedValue(makeTherapist({ stripeAccountId: null }));
    await payTherapistForCoveredBooking(BOOKING_ID);
    expect(h.transfersCreate).not.toHaveBeenCalled();
  });
});

describe("payTherapistForCoveredBooking — happy path", () => {
  it("transfers exactly the stored integer payout to the connected account", async () => {
    await payTherapistForCoveredBooking(BOOKING_ID);
    expect(h.transfersCreate).toHaveBeenCalledTimes(1);
    expect(h.transfersCreate).toHaveBeenCalledWith({
      amount: 3750,
      currency: "usd",
      destination: ACCOUNT_ID,
      metadata: { bookingId: BOOKING_ID },
    });
    const { amount } = h.transfersCreate.mock.calls[0][0];
    expect(Number.isInteger(amount)).toBe(true);
  });

  it("queries the booking by its id and the therapist by the booking's therapistId", async () => {
    // Row-targeting matters: BOOKING_ID !== THERAPIST_ID, so passing the
    // wrong id into either lookup (or dropping the where clause) fails here.
    // Drizzle eq() nodes deep-compare structurally, column and value included.
    await payTherapistForCoveredBooking(BOOKING_ID);
    expect(h.findBooking).toHaveBeenCalledTimes(1);
    expect(h.findBooking).toHaveBeenCalledWith({ where: eq(bookings.id, BOOKING_ID) });
    expect(h.findTherapist).toHaveBeenCalledTimes(1);
    expect(h.findTherapist).toHaveBeenCalledWith({
      where: eq(therapistProfiles.id, THERAPIST_ID),
    });
  });

  it("records the transfer id on the booking after a successful transfer", async () => {
    h.transfersCreate.mockResolvedValue({ id: "tr_123" });
    await payTherapistForCoveredBooking(BOOKING_ID);
    expect(h.update).toHaveBeenCalledTimes(1);
    expect(h.update).toHaveBeenCalledWith(bookings);
    expect(h.updateSet).toHaveBeenCalledWith(
      expect.objectContaining({ stripeTransferId: "tr_123" })
    );
    expect(h.updateSet.mock.calls[0][0].updatedAt).toBeInstanceOf(Date);
    // The write must target exactly the paid booking's row.
    expect(h.updateWhere).toHaveBeenCalledTimes(1);
    expect(h.updateWhere).toHaveBeenCalledWith(eq(bookings.id, BOOKING_ID));
  });

  it("lowercases the booking currency for the Stripe API (multi-currency)", async () => {
    for (const [stored, wire] of [
      ["EUR", "eur"],
      ["GBP", "gbp"],
      ["usd", "usd"],
    ] as const) {
      h.transfersCreate.mockClear();
      h.findBooking.mockResolvedValue(makeBooking({ currency: stored }));
      await payTherapistForCoveredBooking(BOOKING_ID);
      expect(h.transfersCreate).toHaveBeenCalledWith(
        expect.objectContaining({ currency: wire })
      );
    }
  });

  it("pays out even the smallest positive amount (1 cent)", async () => {
    h.findBooking.mockResolvedValue(makeBooking({ therapistPayoutCents: 1 }));
    await payTherapistForCoveredBooking(BOOKING_ID);
    expect(h.transfersCreate).toHaveBeenCalledWith(expect.objectContaining({ amount: 1 }));
  });

  it("reconciles with the fee split: transferred amount + platform fee === full price", async () => {
    // The stored payout comes from computePayoutSplit (fees.ts). Whatever the
    // price and fee tier (PRD allows 25–30%), the cents moved to the therapist
    // plus the platform's share must reconstruct the price exactly — no float
    // drift is allowed anywhere on the money path.
    for (const priceCents of [1, 99, 4999, 5001, 123457]) {
      for (const feeBps of [2500, 2750, 3000]) {
        const { platformFeeCents, therapistPayoutCents } = computePayoutSplit(priceCents, feeBps);
        if (therapistPayoutCents <= 0) continue; // guard skips those, by design
        h.transfersCreate.mockClear();
        h.findBooking.mockResolvedValue(makeBooking({ therapistPayoutCents }));
        await payTherapistForCoveredBooking(BOOKING_ID);
        expect(h.transfersCreate).toHaveBeenCalledTimes(1);
        const { amount } = h.transfersCreate.mock.calls[0][0];
        expect(Number.isInteger(amount)).toBe(true);
        expect(amount).toBe(therapistPayoutCents);
        expect(amount + platformFeeCents).toBe(priceCents);
      }
    }
  });
});

describe("payTherapistForCoveredBooking — failure handling", () => {
  it("swallows a Stripe failure and leaves the payout owed (session must not fail)", async () => {
    h.transfersCreate.mockRejectedValueOnce(new Error("stripe down"));
    await expect(payTherapistForCoveredBooking(BOOKING_ID)).resolves.toBeUndefined();
    // stripeTransferId is never written, so settleOwedPayouts retries later.
    expect(h.update).not.toHaveBeenCalled();
  });

  it("swallows a db failure after the transfer instead of failing the session", async () => {
    h.transfersCreate.mockResolvedValue({ id: "tr_persist_me" });
    h.updateWhere.mockRejectedValueOnce(new Error("db down"));
    await expect(payTherapistForCoveredBooking(BOOKING_ID)).resolves.toBeUndefined();
    expect(h.transfersCreate).toHaveBeenCalledTimes(1);
    // The persist WAS attempted with the real transfer id — the failure is in
    // the db, not in the code path (skipping the write would also "pass" a
    // weaker version of this test).
    expect(h.updateSet).toHaveBeenCalledWith(
      expect.objectContaining({ stripeTransferId: "tr_persist_me" })
    );
  });

  // BUG (src/features/payments/payouts.ts:30-43): the transfer is created
  // without a Stripe idempotency key, and the catch also swallows a db-update
  // failure that happens AFTER the transfer succeeded. In that case the
  // booking keeps stripeTransferId = null, so the next retry
  // (settleOwedPayouts) creates a brand-new transfer and the therapist is
  // paid twice. Expected correct behavior: pass request options with an
  // idempotency key derived from the booking id (e.g.
  // { idempotencyKey: `payout-${bookingId}` }) so Stripe dedupes the retry —
  // or persist an "in-flight" marker before calling Stripe.
  it.fails("passes a booking-derived idempotency key so retries cannot double-pay", async () => {
    await payTherapistForCoveredBooking(BOOKING_ID);
    expect(h.transfersCreate).toHaveBeenCalledWith(
      expect.objectContaining({ metadata: { bookingId: BOOKING_ID } }),
      expect.objectContaining({ idempotencyKey: expect.stringContaining(BOOKING_ID) })
    );
  });
});
