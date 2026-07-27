import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { computePayoutSplit } from "../payments/fees";

/**
 * groups/actions.ts is a server module: session store, db client, Stripe,
 * Daily, and next-intl are all mocked so the suite runs with no database, no
 * network, and no env secrets. Exercised: the zod boundaries, the
 * approved-therapist and client guards, the seat/capacity rule, the exact
 * integer amounts sent to Stripe Checkout (money is minor units with an
 * explicit currency), and the seat-release rollback when payment can't start.
 *
 * groups/queries.ts is thin drizzle plumbing (filters/joins/ordering live in
 * SQL) — there is no unit-sized logic to pin down, so it is exercised via
 * integration/e2e instead.
 */

const h = vi.hoisted(() => {
  const getSession = vi.fn();
  const findTherapist = vi.fn();
  const findGroup = vi.fn();
  const findClient = vi.fn();
  const findMembership = vi.fn();
  // Bare vi.fn() (implementation via mockReturnValue) keeps the parameter
  // type as any[], so mock.calls[0][0] stays inspectable under strict TS.
  const insertValues = vi.fn();
  const insert = vi.fn();
  insert.mockReturnValue({ values: insertValues });
  const updateWhere = vi.fn();
  const updateSet = vi.fn();
  updateSet.mockReturnValue({ where: updateWhere });
  const update = vi.fn();
  update.mockReturnValue({ set: updateSet });
  const deleteWhere = vi.fn();
  const del = vi.fn();
  del.mockReturnValue({ where: deleteWhere });
  const selectWhere = vi.fn();
  const selectFrom = vi.fn();
  selectFrom.mockReturnValue({ where: selectWhere });
  const select = vi.fn();
  select.mockReturnValue({ from: selectFrom });
  const createGroupRoom = vi.fn();
  const checkoutCreate = vi.fn();
  const getLocale = vi.fn();
  const revalidatePath = vi.fn();
  const state = {
    stripe: null as { checkout: { sessions: { create: typeof checkoutCreate } } } | null,
  };
  return {
    getSession,
    findTherapist,
    findGroup,
    findClient,
    findMembership,
    insert,
    insertValues,
    update,
    updateSet,
    updateWhere,
    del,
    deleteWhere,
    select,
    selectWhere,
    createGroupRoom,
    checkoutCreate,
    getLocale,
    revalidatePath,
    state,
  };
});

// No vitest config maps the `@/*` tsconfig alias, so the specifiers below are
// registered as raw ids (factories are mandatory); schema and the payout-split
// math re-export the real, resolvable relative modules.
vi.mock("server-only", () => ({}));
vi.mock("next/headers", () => ({ headers: async () => new Headers() }));
vi.mock("next/cache", () => ({ revalidatePath: h.revalidatePath }));
vi.mock("next-intl/server", () => ({ getLocale: h.getLocale }));
vi.mock("@/lib/auth", () => ({ auth: { api: { getSession: h.getSession } } }));
vi.mock("@/db/schema", () => import("../../db/schema"));
vi.mock("@/features/payments/fees", () => import("../payments/fees"));
vi.mock("@/lib/daily", () => ({ createGroupRoom: h.createGroupRoom }));
vi.mock("@/lib/stripe", () => ({ getStripe: () => h.state.stripe }));
vi.mock("@/db", () => ({
  db: {
    query: {
      therapistProfiles: { findFirst: h.findTherapist },
      therapyGroups: { findFirst: h.findGroup },
      clientProfiles: { findFirst: h.findClient },
      groupMemberships: { findFirst: h.findMembership },
    },
    insert: h.insert,
    update: h.update,
    delete: h.del,
    select: h.select,
  },
}));

import { groupMemberships, groupSessions, therapyGroups } from "../../db/schema";
import { createGroup, joinGroup, leaveGroup, scheduleGroupSession } from "./actions";

const GROUP_ID = "6f9619ff-8b86-4d01-b42d-00cf4fc964ff";
const NEW_GROUP_ID = "0d4a6f2e-1c3b-4a5d-8e7f-9a0b1c2d3e4f";
const ROOM_URL = "https://ronas.daily.test/group-room-1";

const THERAPIST_SESSION = { user: { id: "user_t1", role: "therapist", email: "t@example.com" } };
const CLIENT_SESSION = { user: { id: "user_c1", role: "client", email: "c@example.com" } };
const CLIENT = { id: "cl_1", userId: "user_c1" };

type Therapist = {
  id: string;
  currency: string;
  payoutsEnabled: boolean;
  stripeAccountId: string | null;
};

function makeTherapist(over: Partial<Therapist> = {}): Therapist {
  return { id: "th_1", currency: "EUR", payoutsEnabled: true, stripeAccountId: "acct_1", ...over };
}

type Group = {
  id: string;
  facilitatorId: string;
  isOpen: boolean;
  capacity: number;
  priceCents: number;
  currency: string;
};

function makeGroup(over: Partial<Group> = {}): Group {
  return {
    id: GROUP_ID,
    facilitatorId: "th_1",
    isOpen: true,
    capacity: 8,
    priceCents: 0,
    currency: "EUR",
    ...over,
  };
}

/** db.insert(...).values(...) is awaited directly in some paths and chained
 * with .returning() in others — mimic both. */
function insertResult(rows: unknown[]) {
  const promise = Promise.resolve(undefined) as Promise<undefined> & {
    returning: (selection?: unknown) => Promise<unknown[]>;
  };
  promise.returning = () => Promise.resolve(rows);
  return promise;
}

const asCreateInput = (v: unknown) => v as Parameters<typeof createGroup>[0];
const asScheduleInput = (v: unknown) => v as Parameters<typeof scheduleGroupSession>[0];

function createInput(over: Partial<Parameters<typeof createGroup>[0]> = {}) {
  return asCreateInput({
    track: "anxiety",
    title: "Managing anxiety together",
    capacity: 8,
    priceCents: 4500,
    curriculum: [],
    ...over,
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  h.state.stripe = { checkout: { sessions: { create: h.checkoutCreate } } };
  h.getSession.mockResolvedValue(CLIENT_SESSION);
  h.findTherapist.mockResolvedValue(makeTherapist());
  h.findGroup.mockResolvedValue(makeGroup());
  h.findClient.mockResolvedValue(CLIENT);
  h.findMembership.mockResolvedValue(undefined);
  h.selectWhere.mockResolvedValue([{ members: 3 }]);
  h.insertValues.mockImplementation(() => insertResult([{ id: NEW_GROUP_ID }]));
  h.updateWhere.mockResolvedValue(undefined);
  h.deleteWhere.mockResolvedValue(undefined);
  h.createGroupRoom.mockResolvedValue({ url: ROOM_URL });
  h.checkoutCreate.mockResolvedValue({ id: "cs_1", url: "https://checkout.stripe.test/cs_1" });
  h.getLocale.mockResolvedValue("en");
});

afterEach(() => {
  vi.unstubAllEnvs();
  vi.useRealTimers();
});

describe("createGroup — approved-therapist guard", () => {
  it("rejects signed-out callers and clients", async () => {
    h.getSession.mockResolvedValue(null);
    expect(await createGroup(createInput())).toEqual({ ok: false, error: "unauthorized" });
    h.getSession.mockResolvedValue(CLIENT_SESSION);
    expect(await createGroup(createInput())).toEqual({ ok: false, error: "unauthorized" });
    expect(h.insert).not.toHaveBeenCalled();
  });

  it("rejects a therapist who is not vetting-approved (the filter is in the query)", async () => {
    h.getSession.mockResolvedValue(THERAPIST_SESSION);
    h.findTherapist.mockResolvedValue(undefined);
    expect(await createGroup(createInput())).toEqual({ ok: false, error: "unauthorized" });
    expect(h.insert).not.toHaveBeenCalled();
  });
});

describe("createGroup — validation boundary", () => {
  beforeEach(() => {
    h.getSession.mockResolvedValue(THERAPIST_SESSION);
  });

  it.each([
    ["unknown track", { track: "sleep" }],
    ["title under 3 chars", { title: "ab" }],
    ["title over 120 chars", { title: "x".repeat(121) }],
    ["capacity below the group minimum of 2", { capacity: 1 }],
    ["capacity above 12", { capacity: 13 }],
    ["fractional capacity", { capacity: 8.5 }],
    ["negative price", { priceCents: -1 }],
    ["price above the 50000-cent cap", { priceCents: 50001 }],
    ["fractional cents (money is integer minor units)", { priceCents: 12.5 }],
    ["curriculum over 16 weeks", {
      curriculum: Array.from({ length: 17 }, (_, i) => ({ title: `Week ${i + 1}`, titleFa: null })),
    }],
    ["curriculum item with an empty title", { curriculum: [{ title: "", titleFa: null }] }],
  ])("rejects %s", async (_label, over) => {
    const res = await createGroup(createInput(over as Record<string, unknown>));
    expect(res).toEqual({ ok: false, error: "invalid" });
    expect(h.insert).not.toHaveBeenCalled();
  });

  it("accepts every exact boundary: 3/120-char title, capacity 2 and 12, 50000-cent price, 16-week curriculum", async () => {
    // Guards against off-by-one tightening: only the rejecting side of each
    // bound is covered above, so min(3)→min(4) or max(12)→max(10) would
    // otherwise pass the suite unnoticed.
    for (const over of [
      { title: "abc" },
      { title: "x".repeat(120) },
      { capacity: 2 },
      { capacity: 12 },
      { priceCents: 50_000 },
      {
        curriculum: Array.from({ length: 16 }, (_, i) => ({
          title: `Week ${i + 1}`,
          titleFa: null,
        })),
      },
    ]) {
      h.insert.mockClear();
      expect(await createGroup(createInput(over))).toEqual({ ok: true, groupId: NEW_GROUP_ID });
      expect(h.insert).toHaveBeenCalledTimes(1);
    }
  });

  it("applies the schema defaults: capacity 8, free enrollment, empty curriculum", async () => {
    const res = await createGroup(
      asCreateInput({ track: "migration", title: "Arriving well" })
    );
    expect(res).toEqual({ ok: true, groupId: NEW_GROUP_ID });
    const values = h.insertValues.mock.calls[0][0];
    expect(values.capacity).toBe(8);
    expect(values.priceCents).toBe(0);
    expect(values.curriculum).toEqual([]);
  });
});

describe("createGroup — writes", () => {
  beforeEach(() => {
    h.getSession.mockResolvedValue(THERAPIST_SESSION);
  });

  it("inserts the group with the facilitator's id and currency — never client input", async () => {
    const res = await createGroup(createInput({ priceCents: 3000 }));
    expect(res).toEqual({ ok: true, groupId: NEW_GROUP_ID });
    expect(h.insert).toHaveBeenCalledWith(therapyGroups);
    const values = h.insertValues.mock.calls[0][0];
    expect(values.facilitatorId).toBe("th_1");
    expect(values.currency).toBe("EUR"); // from the therapist profile
    expect(values.priceCents).toBe(3000);
    expect(Number.isInteger(values.priceCents)).toBe(true);
    expect(h.revalidatePath).toHaveBeenCalledWith("/groups");
  });

  it("nulls out empty optional localized fields instead of storing empty strings", async () => {
    await createGroup(createInput({ titleFa: "", description: "   ", descriptionFa: "" }));
    const values = h.insertValues.mock.calls[0][0];
    expect(values.titleFa).toBeNull();
    expect(values.description).toBeNull();
    expect(values.descriptionFa).toBeNull();
  });
});

describe("scheduleGroupSession", () => {
  beforeEach(() => {
    h.getSession.mockResolvedValue(THERAPIST_SESSION);
  });

  it.each([
    ["malformed group id", { groupId: "nope", startsAtMs: Date.now() + 86_400_000, durationMin: 60 }],
    ["duration under 30", { groupId: GROUP_ID, startsAtMs: Date.now() + 86_400_000, durationMin: 29 }],
    ["duration over 120", { groupId: GROUP_ID, startsAtMs: Date.now() + 86_400_000, durationMin: 121 }],
    ["fractional duration", { groupId: GROUP_ID, startsAtMs: Date.now() + 86_400_000, durationMin: 45.5 }],
    ["zero epoch", { groupId: GROUP_ID, startsAtMs: 0, durationMin: 60 }],
    ["fractional epoch ms", { groupId: GROUP_ID, startsAtMs: (Date.now() + 86_400_000) + 0.5, durationMin: 60 }],
  ])("rejects %s", async (_label, input) => {
    expect(await scheduleGroupSession(asScheduleInput(input))).toEqual({
      ok: false,
      error: "invalid",
    });
    expect(h.insert).not.toHaveBeenCalled();
  });

  it("rejects a start at or before now — no scheduling into the past", async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-07-27T12:00:00Z"));
    const now = Date.now();
    expect(
      await scheduleGroupSession({ groupId: GROUP_ID, startsAtMs: now, durationMin: 60 })
    ).toEqual({ ok: false, error: "invalid" });
    expect(
      await scheduleGroupSession({ groupId: GROUP_ID, startsAtMs: now - 1000, durationMin: 60 })
    ).toEqual({ ok: false, error: "invalid" });
    expect(h.insert).not.toHaveBeenCalled();
  });

  it("accepts one millisecond into the future and both duration bounds", async () => {
    // The rejecting side of `startsAtMs <= Date.now()` is pinned above; this
    // pins the accepting side so the comparison can't drift to `<` … `- 1000`
    // or a minimum-lead-time rule without a test noticing.
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-07-27T12:00:00Z"));
    const now = Date.now();
    expect(
      await scheduleGroupSession({ groupId: GROUP_ID, startsAtMs: now + 1, durationMin: 30 })
    ).toEqual({ ok: true });
    expect(
      await scheduleGroupSession({ groupId: GROUP_ID, startsAtMs: now + 1, durationMin: 120 })
    ).toEqual({ ok: true });
    expect(h.insert).toHaveBeenCalledTimes(2);
  });

  it("treats a group the therapist does not facilitate as unauthorized", async () => {
    h.findGroup.mockResolvedValue(undefined); // ownership filter is in the query
    const res = await scheduleGroupSession({
      groupId: GROUP_ID,
      startsAtMs: Date.now() + 86_400_000,
      durationMin: 60,
    });
    expect(res).toEqual({ ok: false, error: "unauthorized" });
    expect(h.insert).not.toHaveBeenCalled();
  });

  it("stores the UTC instant exactly and attaches the server-created room", async () => {
    const startsAtMs = Date.UTC(2026, 8, 1, 17, 30); // an exact UTC instant
    const res = await scheduleGroupSession({ groupId: GROUP_ID, startsAtMs, durationMin: 90 });
    expect(res).toEqual({ ok: true });
    expect(h.createGroupRoom).toHaveBeenCalledWith({
      startsAt: new Date(startsAtMs),
      durationMin: 90,
    });
    expect(h.insert).toHaveBeenCalledWith(groupSessions);
    const values = h.insertValues.mock.calls[0][0];
    expect(values.groupId).toBe(GROUP_ID);
    expect(values.startsAt).toBeInstanceOf(Date);
    expect(values.startsAt.getTime()).toBe(startsAtMs);
    expect(values.durationMin).toBe(90);
    expect(values.videoRoomUrl).toBe(ROOM_URL);
  });

  it("fails soft when the video provider is down: session saved without a room", async () => {
    h.createGroupRoom.mockRejectedValue(new Error("daily down"));
    const res = await scheduleGroupSession({
      groupId: GROUP_ID,
      startsAtMs: Date.now() + 86_400_000,
      durationMin: 60,
    });
    expect(res).toEqual({ ok: true });
    expect(h.insertValues.mock.calls[0][0].videoRoomUrl).toBeNull();
  });

  it("stores null when the provider returns no room", async () => {
    h.createGroupRoom.mockResolvedValue(undefined);
    await scheduleGroupSession({
      groupId: GROUP_ID,
      startsAtMs: Date.now() + 86_400_000,
      durationMin: 60,
    });
    expect(h.insertValues.mock.calls[0][0].videoRoomUrl).toBeNull();
  });
});

describe("joinGroup — guards", () => {
  it("rejects signed-out callers and therapists", async () => {
    h.getSession.mockResolvedValue(null);
    expect(await joinGroup({ groupId: GROUP_ID })).toEqual({ ok: false, error: "unauthorized" });
    h.getSession.mockResolvedValue(THERAPIST_SESSION);
    expect(await joinGroup({ groupId: GROUP_ID })).toEqual({ ok: false, error: "unauthorized" });
    expect(h.findClient).not.toHaveBeenCalled();
  });

  it("rejects a malformed group id before any lookup", async () => {
    expect(await joinGroup({ groupId: "not-a-uuid" })).toEqual({ ok: false, error: "invalid" });
    expect(h.findClient).not.toHaveBeenCalled();
  });

  it("fails with no_profile when intake was never completed", async () => {
    h.findClient.mockResolvedValue(undefined);
    expect(await joinGroup({ groupId: GROUP_ID })).toEqual({ ok: false, error: "no_profile" });
  });

  it("treats a closed or unknown group as invalid (isOpen filter is in the query)", async () => {
    h.findGroup.mockResolvedValue(undefined);
    expect(await joinGroup({ groupId: GROUP_ID })).toEqual({ ok: false, error: "invalid" });
    expect(h.insert).not.toHaveBeenCalled();
  });

  it("is idempotent for an already-active member — no writes, no Stripe", async () => {
    h.findMembership.mockResolvedValue({ id: "mem_1", status: "active" });
    expect(await joinGroup({ groupId: GROUP_ID })).toEqual({ ok: true });
    expect(h.insert).not.toHaveBeenCalled();
    expect(h.update).not.toHaveBeenCalled();
    expect(h.checkoutCreate).not.toHaveBeenCalled();
  });
});

describe("joinGroup — capacity", () => {
  it("returns full when memberships (active + pending seat-holds) reach capacity", async () => {
    h.selectWhere.mockResolvedValue([{ members: 8 }]); // capacity is 8
    expect(await joinGroup({ groupId: GROUP_ID })).toEqual({ ok: false, error: "full" });
    expect(h.insert).not.toHaveBeenCalled();
  });

  it("admits the last seat", async () => {
    h.selectWhere.mockResolvedValue([{ members: 7 }]);
    expect(await joinGroup({ groupId: GROUP_ID })).toEqual({ ok: true });
    expect(h.insert).toHaveBeenCalledTimes(1);
  });

  it("enforces the group's own capacity — a 2-seat group is full at 2", async () => {
    // Catches a regression that hardcodes the default capacity of 8 instead
    // of reading group.capacity: 2 < 8, so that bug would admit this client.
    h.findGroup.mockResolvedValue(makeGroup({ capacity: 2 }));
    h.selectWhere.mockResolvedValue([{ members: 2 }]);
    expect(await joinGroup({ groupId: GROUP_ID })).toEqual({ ok: false, error: "full" });
    expect(h.insert).not.toHaveBeenCalled();
  });

  it("lets a client holding a pending seat retry even when the group is full", async () => {
    h.selectWhere.mockResolvedValue([{ members: 8 }]);
    h.findMembership.mockResolvedValue({ id: "mem_held", status: "pending" });
    // Free group: the held seat simply activates.
    expect(await joinGroup({ groupId: GROUP_ID })).toEqual({ ok: true });
    expect(h.update).toHaveBeenCalledWith(groupMemberships);
    expect(h.updateSet).toHaveBeenCalledWith({ status: "active" });
  });
});

describe("joinGroup — free groups", () => {
  it("activates a new membership immediately, with no Stripe involvement", async () => {
    const res = await joinGroup({ groupId: GROUP_ID });
    expect(res).toEqual({ ok: true });
    expect(h.insert).toHaveBeenCalledWith(groupMemberships);
    const values = h.insertValues.mock.calls[0][0];
    expect(values).toEqual({ groupId: GROUP_ID, clientId: "cl_1", status: "active" });
    expect(h.checkoutCreate).not.toHaveBeenCalled();
    expect(h.revalidatePath).toHaveBeenCalledWith("/groups");
    expect(h.revalidatePath).toHaveBeenCalledWith(`/groups/${GROUP_ID}`);
  });

  it("activates immediately when Stripe is not configured, even for a paid group", async () => {
    // Documented dev fallback: getStripe() is null without STRIPE_SECRET_KEY
    // and enrollment proceeds unpaid (mirrors the pre-Stripe booking flow).
    h.state.stripe = null;
    h.findGroup.mockResolvedValue(makeGroup({ priceCents: 4500 }));
    expect(await joinGroup({ groupId: GROUP_ID })).toEqual({ ok: true });
    expect(h.insertValues.mock.calls[0][0].status).toBe("active");
  });
});

describe("joinGroup — paid enrollment via Stripe Checkout", () => {
  const MEMBERSHIP = { id: "mem_new", groupId: GROUP_ID, clientId: "cl_1", status: "pending" };

  beforeEach(() => {
    h.findGroup.mockResolvedValue(makeGroup({ priceCents: 4500 }));
    h.insertValues.mockImplementation(() => insertResult([MEMBERSHIP]));
  });

  it("holds the seat pending and sends the exact integer amount and currency", async () => {
    vi.stubEnv("BETTER_AUTH_URL", "https://app.test");
    const before = Math.floor(Date.now() / 1000);
    const res = await joinGroup({ groupId: GROUP_ID });
    const after = Math.floor(Date.now() / 1000);

    expect(res).toEqual({ ok: true, checkoutUrl: "https://checkout.stripe.test/cs_1" });
    expect(h.insertValues.mock.calls[0][0]).toEqual({
      groupId: GROUP_ID,
      clientId: "cl_1",
      status: "pending",
    });

    expect(h.checkoutCreate).toHaveBeenCalledTimes(1);
    const params = h.checkoutCreate.mock.calls[0][0];
    expect(params.mode).toBe("payment");
    expect(params.customer_email).toBe("c@example.com");
    const price = params.line_items[0].price_data;
    expect(price.unit_amount).toBe(4500);
    expect(Number.isInteger(price.unit_amount)).toBe(true);
    expect(price.currency).toBe("eur"); // stored uppercase, wire-format lowercase
    expect(params.metadata).toEqual({ groupMembershipId: "mem_new" });
    // Unpaid enrollments expire after 30 minutes so the held seat frees up.
    // Stripe requires integer epoch seconds — a missing Math.floor would
    // send a fractional timestamp.
    expect(Number.isInteger(params.expires_at)).toBe(true);
    expect(params.expires_at).toBeGreaterThanOrEqual(before + 30 * 60);
    expect(params.expires_at).toBeLessThanOrEqual(after + 30 * 60);
    expect(params.success_url).toBe(`https://app.test/en/groups/${GROUP_ID}?enrolled=1`);
    expect(params.cancel_url).toBe("https://app.test/en/groups");

    // The checkout session id is written back onto the held membership.
    expect(h.update).toHaveBeenCalledWith(groupMemberships);
    expect(h.updateSet).toHaveBeenCalledWith({ stripeCheckoutSessionId: "cs_1" });
  });

  it("routes the destination charge with the platform's exact integer fee", async () => {
    await joinGroup({ groupId: GROUP_ID });
    const split = computePayoutSplit(4500);
    const pid = h.checkoutCreate.mock.calls[0][0].payment_intent_data;
    expect(pid).toEqual({
      metadata: { groupMembershipId: "mem_new" },
      transfer_data: { destination: "acct_1" },
      application_fee_amount: split.platformFeeCents,
    });
    // 25% of 4500 splits cleanly; the two shares always reconstruct the price.
    expect(split.platformFeeCents).toBe(1125);
    expect(split.platformFeeCents + split.therapistPayoutCents).toBe(4500);
    expect(Number.isInteger(pid.application_fee_amount)).toBe(true);
  });

  it.each([
    ["payouts not yet enabled", makeTherapist({ payoutsEnabled: false })],
    ["connected account missing", makeTherapist({ stripeAccountId: null })],
    ["facilitator profile missing", undefined],
  ])("charges on-platform (no transfer, no fee) when %s", async (_label, facilitator) => {
    h.findTherapist.mockResolvedValue(facilitator);
    await joinGroup({ groupId: GROUP_ID });
    const pid = h.checkoutCreate.mock.calls[0][0].payment_intent_data;
    expect(pid).toEqual({ metadata: { groupMembershipId: "mem_new" } });
  });

  it("releases a newly held seat when Checkout can't start", async () => {
    h.checkoutCreate.mockRejectedValue(new Error("stripe down"));
    const res = await joinGroup({ groupId: GROUP_ID });
    expect(res).toEqual({ ok: false, error: "payment_failed" });
    expect(h.del).toHaveBeenCalledWith(groupMemberships);
    expect(h.deleteWhere).toHaveBeenCalledTimes(1);
  });

  it("keeps a pre-existing pending seat when Checkout fails on a retry", async () => {
    h.findMembership.mockResolvedValue({ id: "mem_held", status: "pending" });
    h.checkoutCreate.mockRejectedValue(new Error("stripe down"));
    const res = await joinGroup({ groupId: GROUP_ID });
    expect(res).toEqual({ ok: false, error: "payment_failed" });
    expect(h.del).not.toHaveBeenCalled();
  });

  it("reuses an existing pending membership instead of inserting a second row", async () => {
    h.findMembership.mockResolvedValue({ id: "mem_held", status: "pending" });
    await joinGroup({ groupId: GROUP_ID });
    expect(h.insert).not.toHaveBeenCalled();
    expect(h.checkoutCreate.mock.calls[0][0].metadata).toEqual({
      groupMembershipId: "mem_held",
    });
  });
});

describe("leaveGroup", () => {
  it("rejects non-clients and malformed ids", async () => {
    h.getSession.mockResolvedValue(null);
    expect(await leaveGroup({ groupId: GROUP_ID })).toEqual({ ok: false, error: "unauthorized" });
    h.getSession.mockResolvedValue(CLIENT_SESSION);
    expect(await leaveGroup({ groupId: "nope" })).toEqual({ ok: false, error: "invalid" });
    expect(h.del).not.toHaveBeenCalled();
  });

  it("fails with no_profile before deleting anything", async () => {
    h.findClient.mockResolvedValue(undefined);
    expect(await leaveGroup({ groupId: GROUP_ID })).toEqual({ ok: false, error: "no_profile" });
    expect(h.del).not.toHaveBeenCalled();
  });

  it("removes the membership and revalidates both group surfaces", async () => {
    const res = await leaveGroup({ groupId: GROUP_ID });
    expect(res).toEqual({ ok: true });
    expect(h.del).toHaveBeenCalledWith(groupMemberships);
    expect(h.deleteWhere).toHaveBeenCalledTimes(1);
    expect(h.revalidatePath).toHaveBeenCalledWith("/groups");
    expect(h.revalidatePath).toHaveBeenCalledWith(`/groups/${GROUP_ID}`);
  });
});
