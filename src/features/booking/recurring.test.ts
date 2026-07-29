/**
 * Unit tests for recurring-plan fulfilment (src/features/booking/recurring.ts).
 *
 * Everything impure is mocked at the module boundary: the db, Daily rooms,
 * calendar sync and Stripe payouts. The money math (fees, sliding scale) and
 * the DST-critical series math (./slots via the ./queries mock) are the REAL
 * implementations, so these tests exercise genuine timezone arithmetic:
 * weekly recurrences crossing the US and UK DST transitions in both
 * directions, plus Tehran (no DST since 2022) and Dubai (never DST).
 */
import { beforeEach, describe, expect, it, vi } from "vitest";
import { formatInTimeZone } from "date-fns-tz";

// Shared mutable state the hoisted module mocks read at call time.
const h = vi.hoisted(() => ({
  // rows returned by the mocked db lookups
  clientRow: undefined as Record<string, unknown> | undefined,
  therapistRow: undefined as Record<string, unknown> | undefined,
  // every row handed to db.insert(bookings).values(...), with its minted id
  inserted: [] as Record<string, unknown>[],
  nextId: 0,
  // scheduling facts behind the mocked getRecurringSeries (fed to the REAL
  // computeRecurringSeries so DST behavior is the production code path)
  rules: [] as { weekday: number; startMinute: number; endMinute: number }[],
  busy: [] as { startsAt: Date; durationMin: number }[],
  timeOff: [] as { startDate: string; endDate: string }[],
  busyBlocks: [] as { date: string; startMinute: number; endMinute: number }[],
}));

vi.mock("server-only", () => ({}));
// Alias specifiers aren't resolvable under the bare vitest config, so the
// pure modules are re-exported for real via importActual on relative paths.
vi.mock("@/db/schema", () => vi.importActual<typeof import("@/db/schema")>("../../db/schema"));
vi.mock("@/features/payments/fees", () =>
  vi.importActual<typeof import("@/features/payments/fees")>("../payments/fees")
);
vi.mock("@/features/payments/pricing", () =>
  vi.importActual<typeof import("@/features/payments/pricing")>("../payments/pricing")
);
vi.mock("@/features/onboarding/intro", () =>
  vi.importActual<typeof import("@/features/onboarding/intro")>("../onboarding/intro")
);
// Spy on eq so the deterministic "approved therapists only" filter is provable.
vi.mock("drizzle-orm", async (importOriginal) => {
  const actual = await importOriginal<typeof import("drizzle-orm")>();
  return { ...actual, eq: vi.fn(actual.eq) };
});
vi.mock("@/db", () => ({
  db: {
    insert: () => ({
      values: (v: Record<string, unknown>) => ({
        returning: async () => {
          const id = `bk_${++h.nextId}`;
          h.inserted.push({ ...v, id });
          return [{ id }];
        },
      }),
    }),
    query: {
      clientProfiles: { findFirst: async () => h.clientRow },
      therapistProfiles: { findFirst: async () => h.therapistRow },
    },
  },
}));
vi.mock("@/lib/daily", () => ({ createSessionRoom: vi.fn() }));
vi.mock("@/lib/calendar-sync", () => ({ syncBookingToCalendars: vi.fn(async () => {}) }));
vi.mock("@/features/payments/payouts", () => ({
  payTherapistForCoveredBooking: vi.fn(async () => {}),
}));
// getRecurringSeries is db-backed in production; here it delegates to the
// real pure series math with the scheduling facts held in `h`.
vi.mock("./queries", async () => {
  const { computeRecurringSeries } = await vi.importActual<typeof import("./slots")>("./slots");
  return {
    getRecurringSeries: vi.fn(
      async (
        _therapistId: string,
        therapistTimezone: string,
        firstStartsAt: Date,
        now: Date,
        weeks: number
      ) =>
        computeRecurringSeries({
          rules: h.rules,
          therapistTimezone,
          busy: h.busy,
          timeOff: h.timeOff,
          busyBlocks: h.busyBlocks,
          now,
          firstStartsAt,
          weeks,
        })
    ),
  };
});

import { eq } from "drizzle-orm";
import { clientProfiles, therapistProfiles } from "@/db/schema";
import { createSessionRoom } from "@/lib/daily";
import { syncBookingToCalendars } from "@/lib/calendar-sync";
import { payTherapistForCoveredBooking } from "@/features/payments/payouts";
import { getRecurringSeries } from "./queries";
import { INTRO_SESSION_DURATION_MIN } from "@/features/onboarding/intro";
import { RECURRING_WEEKS, SESSION_DURATION_MIN, type AvailabilityRule } from "./slots";
import { createSettledBooking, fulfillRecurringPlan } from "./recurring";

type ClientRow = typeof clientProfiles.$inferSelect;
type TherapistRow = typeof therapistProfiles.$inferSelect;

const ROOM_URL = "https://ronas.daily.co/session-room";

// Tuesday 9:00–12:00 therapist-local, same shape the slot tests use.
const TUE_MORNING: AvailabilityRule[] = [{ weekday: 2, startMinute: 540, endMinute: 720 }];

function makeClient(over: Partial<ClientRow> = {}): ClientRow {
  return { id: "cl_1", budgetTier: "standard", timezone: "UTC", ...over } as ClientRow;
}

function makeTherapist(over: Partial<TherapistRow> = {}): TherapistRow {
  return {
    id: "th_1",
    timezone: "UTC",
    sessionPriceCents: 5000,
    currency: "USD",
    vettingStatus: "approved",
    ...over,
  } as TherapistRow;
}

function setupPair(therapistTimezone: string, over: Partial<TherapistRow> = {}) {
  h.clientRow = makeClient();
  h.therapistRow = makeTherapist({ timezone: therapistTimezone, ...over });
}

function insertedStarts(): string[] {
  return h.inserted.map((r) => (r.startsAt as Date).toISOString());
}

function fulfil(over: Partial<Parameters<typeof fulfillRecurringPlan>[0]> = {}) {
  return fulfillRecurringPlan({
    clientProfileId: "cl_1",
    therapistId: "th_1",
    firstStartsAtMs: Date.parse("2026-03-03T17:00:00Z"),
    format: "video",
    subscriptionId: "sub_1",
    now: new Date("2026-03-02T00:00:00Z"),
    ...over,
  });
}

beforeEach(() => {
  vi.resetAllMocks(); // restores the original implementations given to vi.fn(impl)
  h.clientRow = undefined;
  h.therapistRow = undefined;
  h.inserted.length = 0;
  h.nextId = 0;
  h.rules = [...TUE_MORNING];
  h.busy = [];
  h.timeOff = [];
  h.busyBlocks = [];
  vi.mocked(createSessionRoom).mockResolvedValue({ url: ROOM_URL, name: "session-room" });
});

// ---------------------------------------------------------------------------
// createSettledBooking — money, currency, best-effort side effects
// ---------------------------------------------------------------------------

describe("createSettledBooking — money", () => {
  const base = () => ({
    client: makeClient(),
    therapist: makeTherapist(),
    startsAt: new Date("2026-03-03T17:00:00Z"),
    format: "video" as const,
  });

  it("defaults the price to the therapist rate through the client's sliding scale", async () => {
    await createSettledBooking({
      ...base(),
      client: makeClient({ budgetTier: "sliding" }), // 40% off 5000 → 3000
    });
    const row = h.inserted[0];
    expect(row.priceCents).toBe(3000);
    // 25% platform fee on the discounted price
    expect(row.platformFeeCents).toBe(750);
    expect(row.therapistPayoutCents).toBe(2250);
  });

  it("applies the reduced tier (20% off) on the default price", async () => {
    await createSettledBooking({ ...base(), client: makeClient({ budgetTier: "reduced" }) });
    expect(h.inserted[0].priceCents).toBe(4000);
  });

  it("uses an explicit priceCents (package rate) instead of the sliding scale", async () => {
    await createSettledBooking({
      ...base(),
      client: makeClient({ budgetTier: "sliding" }),
      priceCents: 3499,
      packageId: "pkg_1",
    });
    const row = h.inserted[0];
    expect(row.priceCents).toBe(3499);
    // fee floors, remainder goes to the therapist, sum stays exact
    expect(row.platformFeeCents).toBe(874);
    expect(row.therapistPayoutCents).toBe(2625);
  });

  it("records integer minor units that sum exactly to the price, for awkward amounts", async () => {
    // Expected prices pin the rounding direction: the discount rounds UP
    // (client's favor) — 101@40% → ceil(40.4)=41 → 60, 5001@20% →
    // ceil(1000.2)=1001 → 4000. A floor/round regression charges 1¢ more.
    for (const [price, tier, wantPrice] of [
      [3999, "standard", 3999],
      [5001, "reduced", 4000],
      [101, "sliding", 60],
    ] as const) {
      h.inserted.length = 0;
      await createSettledBooking({
        ...base(),
        client: makeClient({ budgetTier: tier }),
        therapist: makeTherapist({ sessionPriceCents: price }),
      });
      const row = h.inserted[0];
      expect(row.priceCents).toBe(wantPrice);
      for (const field of ["priceCents", "platformFeeCents", "therapistPayoutCents"] as const) {
        expect(Number.isInteger(row[field])).toBe(true);
      }
      expect((row.platformFeeCents as number) + (row.therapistPayoutCents as number)).toBe(
        row.priceCents
      );
    }
  });

  it("copies the explicit currency from the therapist profile", async () => {
    await createSettledBooking({ ...base(), therapist: makeTherapist({ currency: "EUR" }) });
    expect(h.inserted[0].currency).toBe("EUR");
  });
});

describe("createSettledBooking — booking row and side effects", () => {
  const base = () => ({
    client: makeClient(),
    therapist: makeTherapist(),
    startsAt: new Date("2026-03-03T17:00:00Z"),
    format: "video" as const,
  });

  it("stores a confirmed 50-minute session at the exact UTC instant given", async () => {
    const id = await createSettledBooking(base());
    const row = h.inserted[0];
    expect(id).toBe(row.id);
    expect(row.clientId).toBe("cl_1");
    expect(row.therapistId).toBe("th_1");
    expect(row.status).toBe("confirmed");
    expect(row.durationMin).toBe(SESSION_DURATION_MIN);
    expect((row.startsAt as Date).toISOString()).toBe("2026-03-03T17:00:00.000Z");
  });

  it("provisions the video room for the session's start, duration and format", async () => {
    await createSettledBooking({ ...base(), format: "audio" });
    expect(createSessionRoom).toHaveBeenCalledWith({
      startsAt: new Date("2026-03-03T17:00:00Z"),
      durationMin: SESSION_DURATION_MIN,
      format: "audio",
    });
    expect(h.inserted[0].videoRoomUrl).toBe(ROOM_URL);
  });

  it("still creates the booking when video provisioning throws (best-effort)", async () => {
    vi.mocked(createSessionRoom).mockRejectedValue(new Error("daily down"));
    const id = await createSettledBooking(base());
    expect(id).toBe(h.inserted[0].id);
    expect(h.inserted[0].videoRoomUrl).toBeNull();
  });

  it("stores a null room url when Daily is not configured (room = null)", async () => {
    vi.mocked(createSessionRoom).mockResolvedValue(null);
    await createSettledBooking(base());
    expect(h.inserted[0].videoRoomUrl).toBeNull();
  });

  it("marks a subscription-credit booking covered and pays the therapist's share", async () => {
    const id = await createSettledBooking({ ...base(), subscriptionId: "sub_9" });
    const row = h.inserted[0];
    expect(row.paymentStatus).toBe("covered");
    expect(row.subscriptionId).toBe("sub_9");
    expect(row.packageId).toBeNull();
    expect(payTherapistForCoveredBooking).toHaveBeenCalledExactlyOnceWith(id);
  });

  it("marks a package-credit booking covered and pays the therapist's share", async () => {
    const id = await createSettledBooking({ ...base(), packageId: "pkg_9" });
    const row = h.inserted[0];
    expect(row.paymentStatus).toBe("covered");
    expect(row.packageId).toBe("pkg_9");
    expect(row.subscriptionId).toBeNull();
    expect(payTherapistForCoveredBooking).toHaveBeenCalledExactlyOnceWith(id);
  });

  it("leaves an unpaid dev booking uncovered and transfers nothing", async () => {
    await createSettledBooking(base());
    const row = h.inserted[0];
    expect("paymentStatus" in row).toBe(false);
    expect("subscriptionId" in row).toBe(false);
    expect(payTherapistForCoveredBooking).not.toHaveBeenCalled();
  });

  it("syncs the created booking to both participants' calendars", async () => {
    const id = await createSettledBooking(base());
    expect(syncBookingToCalendars).toHaveBeenCalledExactlyOnceWith(id);
  });

  it("books the free intro shorter, at zero, with no payout to move", async () => {
    await createSettledBooking({ ...base(), intro: true });
    const row = h.inserted[0];
    expect(row.isIntroSession).toBe(true);
    expect(row.durationMin).toBe(INTRO_SESSION_DURATION_MIN);
    expect(row.priceCents).toBe(0);
    expect(row.platformFeeCents).toBe(0);
    expect(row.therapistPayoutCents).toBe(0);
    // Nothing was charged for it, so there is nothing to transfer either.
    expect(row.paymentStatus).toBe("covered");
    expect(payTherapistForCoveredBooking).not.toHaveBeenCalled();
  });

  it("provisions the intro's video room for 15 minutes, not 50", async () => {
    await createSettledBooking({ ...base(), intro: true });
    expect(createSessionRoom).toHaveBeenCalledWith({
      startsAt: new Date("2026-03-03T17:00:00Z"),
      durationMin: INTRO_SESSION_DURATION_MIN,
      format: "video",
    });
  });

  it("never lets a credit pay for the free intro", async () => {
    // A stray credit id alongside `intro` must not consume the credit — the
    // intro is free, and a spent credit would be unrecoverable.
    await createSettledBooking({ ...base(), intro: true, subscriptionId: "sub_9" });
    const row = h.inserted[0];
    expect("subscriptionId" in row).toBe(false);
    expect(row.priceCents).toBe(0);
    expect(payTherapistForCoveredBooking).not.toHaveBeenCalled();
  });
});

// ---------------------------------------------------------------------------
// fulfillRecurringPlan — DST-critical weekly recurrence
// ---------------------------------------------------------------------------

describe("fulfillRecurringPlan — DST transitions", () => {
  it("US spring-forward (America/Los_Angeles): local 9:00 holds, UTC shifts back an hour", async () => {
    // DST begins Sun 2026-03-08. First session Tue Mar 3, 9:00 PST (UTC-8).
    setupPair("America/Los_Angeles");
    const result = await fulfil({
      firstStartsAtMs: Date.parse("2026-03-03T17:00:00Z"),
      now: new Date("2026-03-02T00:00:00Z"),
    });
    expect(result.skipped).toBe(0);
    expect(result.bookingIds).toHaveLength(4);
    expect(insertedStarts()).toEqual([
      "2026-03-03T17:00:00.000Z", // PST, UTC-8
      "2026-03-10T16:00:00.000Z", // PDT, UTC-7 — a +7d instant add would drift
      "2026-03-17T16:00:00.000Z",
      "2026-03-24T16:00:00.000Z",
    ]);
    for (const row of h.inserted) {
      expect(formatInTimeZone(row.startsAt as Date, "America/Los_Angeles", "HH:mm")).toBe("09:00");
    }
  });

  it("US fall-back (America/Los_Angeles): local 9:00 holds, UTC shifts forward an hour", async () => {
    // DST ends Sun 2026-11-01. First session Tue Oct 27, 9:00 PDT (UTC-7).
    setupPair("America/Los_Angeles");
    const result = await fulfil({
      firstStartsAtMs: Date.parse("2026-10-27T16:00:00Z"),
      now: new Date("2026-10-26T00:00:00Z"),
    });
    expect(result.skipped).toBe(0);
    expect(insertedStarts()).toEqual([
      "2026-10-27T16:00:00.000Z", // PDT
      "2026-11-03T17:00:00.000Z", // PST
      "2026-11-10T17:00:00.000Z",
      "2026-11-17T17:00:00.000Z",
    ]);
    for (const row of h.inserted) {
      expect(formatInTimeZone(row.startsAt as Date, "America/Los_Angeles", "HH:mm")).toBe("09:00");
    }
  });

  it("UK spring-forward (Europe/London): local 9:00 holds across the BST start", async () => {
    // BST begins Sun 2026-03-29. First session Tue Mar 24, 9:00 GMT (UTC+0).
    setupPair("Europe/London");
    const result = await fulfil({
      firstStartsAtMs: Date.parse("2026-03-24T09:00:00Z"),
      now: new Date("2026-03-23T00:00:00Z"),
    });
    expect(result.skipped).toBe(0);
    expect(insertedStarts()).toEqual([
      "2026-03-24T09:00:00.000Z", // GMT
      "2026-03-31T08:00:00.000Z", // BST, UTC+1
      "2026-04-07T08:00:00.000Z",
      "2026-04-14T08:00:00.000Z",
    ]);
    for (const row of h.inserted) {
      expect(formatInTimeZone(row.startsAt as Date, "Europe/London", "HH:mm")).toBe("09:00");
    }
  });

  it("UK fall-back (Europe/London): local 9:00 holds across the BST end", async () => {
    // BST ends Sun 2026-10-25. First session Tue Oct 20, 9:00 BST (UTC+1).
    setupPair("Europe/London");
    const result = await fulfil({
      firstStartsAtMs: Date.parse("2026-10-20T08:00:00Z"),
      now: new Date("2026-10-19T00:00:00Z"),
    });
    expect(result.skipped).toBe(0);
    expect(insertedStarts()).toEqual([
      "2026-10-20T08:00:00.000Z", // BST
      "2026-10-27T09:00:00.000Z", // GMT
      "2026-11-03T09:00:00.000Z",
      "2026-11-10T09:00:00.000Z",
    ]);
    for (const row of h.inserted) {
      expect(formatInTimeZone(row.startsAt as Date, "Europe/London", "HH:mm")).toBe("09:00");
    }
  });

  it("Asia/Tehran: fixed UTC+3:30 across late March (Iran abolished DST in 2022)", async () => {
    // Before 2022 Iran sprang forward around Mar 21-22; the series crosses
    // that historical boundary and must NOT shift.
    setupPair("Asia/Tehran");
    const result = await fulfil({
      firstStartsAtMs: Date.parse("2026-03-17T05:30:00Z"), // Tue 9:00 Tehran
      now: new Date("2026-03-16T00:00:00Z"),
    });
    expect(result.skipped).toBe(0);
    expect(insertedStarts()).toEqual([
      "2026-03-17T05:30:00.000Z",
      "2026-03-24T05:30:00.000Z",
      "2026-03-31T05:30:00.000Z",
      "2026-04-07T05:30:00.000Z",
    ]);
    for (const row of h.inserted) {
      expect(formatInTimeZone(row.startsAt as Date, "Asia/Tehran", "HH:mm")).toBe("09:00");
    }
  });

  it("Asia/Dubai: fixed UTC+4, one calendar week apart every time", async () => {
    setupPair("Asia/Dubai");
    const result = await fulfil({
      firstStartsAtMs: Date.parse("2026-03-03T05:00:00Z"), // Tue 9:00 Dubai
      now: new Date("2026-03-02T00:00:00Z"),
    });
    expect(result.skipped).toBe(0);
    expect(insertedStarts()).toEqual([
      "2026-03-03T05:00:00.000Z",
      "2026-03-10T05:00:00.000Z",
      "2026-03-17T05:00:00.000Z",
      "2026-03-24T05:00:00.000Z",
    ]);
  });
});

describe("fulfillRecurringPlan — cross-timezone client/therapist pairs", () => {
  it("anchors the series to the therapist's zone: Tehran therapist stays 9:00 while the LA client shifts", async () => {
    setupPair("Asia/Tehran");
    h.clientRow = makeClient({ timezone: "America/Los_Angeles" });
    await fulfil({
      firstStartsAtMs: Date.parse("2026-03-03T05:30:00Z"), // Tue 9:00 Tehran
      now: new Date("2026-03-02T00:00:00Z"),
    });
    const starts = h.inserted.map((r) => r.startsAt as Date);
    // Therapist wall clock is invariant…
    expect(starts.map((d) => formatInTimeZone(d, "Asia/Tehran", "HH:mm"))).toEqual(
      Array(4).fill("09:00")
    );
    // …so the LA client's local time moves by an hour when the US enters DST
    // on Mar 8 (Mon 21:30 PST → Mon 22:30 PDT).
    expect(starts.map((d) => formatInTimeZone(d, "America/Los_Angeles", "EEE HH:mm"))).toEqual([
      "Mon 21:30",
      "Mon 22:30",
      "Mon 22:30",
      "Mon 22:30",
    ]);
    // The series was computed with the therapist's stored timezone.
    expect(vi.mocked(getRecurringSeries).mock.calls[0][1]).toBe("Asia/Tehran");
  });

  it("LA therapist with a London client: the mid-March gap where only the US is on DST", async () => {
    setupPair("America/Los_Angeles");
    h.clientRow = makeClient({ timezone: "Europe/London" });
    await fulfil({
      firstStartsAtMs: Date.parse("2026-03-03T17:00:00Z"),
      now: new Date("2026-03-02T00:00:00Z"),
    });
    const starts = h.inserted.map((r) => r.startsAt as Date);
    expect(starts.map((d) => formatInTimeZone(d, "America/Los_Angeles", "HH:mm"))).toEqual(
      Array(4).fill("09:00")
    );
    // London doesn't switch until Mar 29, so the client sees 17:00 → 16:00.
    expect(starts.map((d) => formatInTimeZone(d, "Europe/London", "HH:mm"))).toEqual([
      "17:00",
      "16:00",
      "16:00",
      "16:00",
    ]);
  });

  it("a busy interval at the pre-DST UTC hour does not shadow the shifted occurrence", async () => {
    // Week 2's session is Mar 10 16:00Z (9:00 PDT). Another booking at
    // 17:00Z that day is 10:00 local — a different slot — and must not
    // knock the 9:00 occurrence out.
    setupPair("America/Los_Angeles");
    h.busy = [{ startsAt: new Date("2026-03-10T17:00:00Z"), durationMin: 50 }];
    const result = await fulfil();
    expect(result).toEqual({ bookingIds: ["bk_1", "bk_2", "bk_3", "bk_4"], skipped: 0 });
  });
});

// ---------------------------------------------------------------------------
// fulfillRecurringPlan — skipping, limits, idempotency
// ---------------------------------------------------------------------------

describe("fulfillRecurringPlan — unavailable weeks", () => {
  beforeEach(() => setupPair("America/Los_Angeles"));

  it("skips a week already booked by someone else, at the DST-shifted instant", async () => {
    h.busy = [{ startsAt: new Date("2026-03-10T16:00:00Z"), durationMin: 50 }];
    const result = await fulfil();
    expect(result.skipped).toBe(1);
    expect(result.bookingIds).toHaveLength(3);
    expect(insertedStarts()).toEqual([
      "2026-03-03T17:00:00.000Z",
      "2026-03-17T16:00:00.000Z",
      "2026-03-24T16:00:00.000Z",
    ]);
  });

  it("skips a week the therapist took off", async () => {
    h.timeOff = [{ startDate: "2026-03-17", endDate: "2026-03-17" }];
    const result = await fulfil();
    expect(result.skipped).toBe(1);
    expect(insertedStarts()).not.toContain("2026-03-17T16:00:00.000Z");
  });

  it("skips a week covered by a hand-entered busy block", async () => {
    h.busyBlocks = [{ date: "2026-03-24", startMinute: 540, endMinute: 600 }];
    const result = await fulfil();
    expect(result.skipped).toBe(1);
    expect(insertedStarts()).not.toContain("2026-03-24T16:00:00.000Z");
  });

  it("books nothing when the weekday is no longer offered", async () => {
    h.rules = [{ weekday: 3, startMinute: 540, endMinute: 720 }]; // Wednesdays now
    const result = await fulfil();
    expect(result).toEqual({ bookingIds: [], skipped: 4 });
    expect(h.inserted).toHaveLength(0);
  });

  it("skips weeks in the past or under the 2h lead time when the webhook arrives late", async () => {
    // Retry lands 30 min before week 2's session (Mar 10 16:00Z): week 1 is
    // already past and week 2 is under the 2h minimum notice — both must be
    // skipped, never booked retroactively; weeks 3 and 4 are still reserved.
    const result = await fulfil({ now: new Date("2026-03-10T15:30:00Z") });
    expect(result.skipped).toBe(2);
    expect(result.bookingIds).toHaveLength(2);
    expect(insertedStarts()).toEqual(["2026-03-17T16:00:00.000Z", "2026-03-24T16:00:00.000Z"]);
  });

  it("is idempotent on a webhook retry: already-reserved weeks are skipped, not double-booked", async () => {
    const first = await fulfil();
    expect(first.bookingIds).toHaveLength(4);
    // The retry re-checks availability against the bookings the first run made.
    h.busy = h.inserted.map((r) => ({
      startsAt: r.startsAt as Date,
      durationMin: r.durationMin as number,
    }));
    h.inserted.length = 0;
    const retry = await fulfil();
    expect(retry).toEqual({ bookingIds: [], skipped: 4 });
    expect(h.inserted).toHaveLength(0);
  });
});

describe("fulfillRecurringPlan — limit and weeks", () => {
  beforeEach(() => setupPair("America/Los_Angeles"));

  it("reserves the earliest weeks first when the plan has fewer credits than weeks", async () => {
    const result = await fulfil({ limit: 2 });
    expect(result.bookingIds).toHaveLength(2);
    expect(result.skipped).toBe(2);
    expect(insertedStarts()).toEqual(["2026-03-03T17:00:00.000Z", "2026-03-10T16:00:00.000Z"]);
  });

  it("does not let an unavailable week consume a credit", async () => {
    // Week 1 is taken; with 2 credits weeks 2 and 3 must be reserved.
    h.busy = [{ startsAt: new Date("2026-03-03T17:00:00Z"), durationMin: 50 }];
    const result = await fulfil({ limit: 2 });
    expect(result.bookingIds).toHaveLength(2);
    expect(result.skipped).toBe(2); // week 1 (taken) + week 4 (out of credits)
    expect(insertedStarts()).toEqual(["2026-03-10T16:00:00.000Z", "2026-03-17T16:00:00.000Z"]);
  });

  it("reserves nothing with zero credits", async () => {
    const result = await fulfil({ limit: 0 });
    expect(result).toEqual({ bookingIds: [], skipped: 4 });
  });

  it("clamps a negative limit to zero", async () => {
    const result = await fulfil({ limit: -3 });
    expect(result).toEqual({ bookingIds: [], skipped: 4 });
  });

  it("never reserves more weeks than the series has, whatever the limit", async () => {
    const result = await fulfil({ limit: 99 });
    expect(result.bookingIds).toHaveLength(4);
    expect(result.skipped).toBe(0);
  });

  it("passes a shorter weeks override through to the series", async () => {
    const result = await fulfil({ weeks: 2 });
    expect(result.bookingIds).toHaveLength(2);
    expect(result.skipped).toBe(0);
    expect(vi.mocked(getRecurringSeries).mock.calls[0][4]).toBe(2);
  });

  it("defaults to the four-week plan series", async () => {
    const now = new Date("2026-03-02T00:00:00Z");
    await fulfil({ now });
    expect(getRecurringSeries).toHaveBeenCalledExactlyOnceWith(
      "th_1",
      "America/Los_Angeles",
      new Date("2026-03-03T17:00:00Z"),
      now,
      RECURRING_WEEKS
    );
  });
});

describe("fulfillRecurringPlan — participants and payment", () => {
  it("returns empty without touching the schedule when the client is unknown", async () => {
    h.clientRow = undefined;
    h.therapistRow = makeTherapist();
    const result = await fulfil();
    expect(result).toEqual({ bookingIds: [], skipped: 0 });
    expect(getRecurringSeries).not.toHaveBeenCalled();
    expect(h.inserted).toHaveLength(0);
  });

  it("returns empty when the therapist lookup misses (e.g. not approved)", async () => {
    h.clientRow = makeClient();
    h.therapistRow = undefined;
    const result = await fulfil();
    expect(result).toEqual({ bookingIds: [], skipped: 0 });
    expect(h.inserted).toHaveLength(0);
  });

  it("filters therapists on approved vetting status in the query itself (deterministic gate)", async () => {
    setupPair("America/Los_Angeles");
    await fulfil();
    expect(eq).toHaveBeenCalledWith(therapistProfiles.vettingStatus, "approved");
  });

  it("covers every reserved session with the paying subscription and pays out each one", async () => {
    setupPair("America/Los_Angeles");
    h.clientRow = makeClient({ budgetTier: "sliding" });
    const result = await fulfil({ subscriptionId: "sub_42" });
    expect(h.inserted).toHaveLength(4);
    for (const row of h.inserted) {
      expect(row.paymentStatus).toBe("covered");
      expect(row.subscriptionId).toBe("sub_42");
      expect(row.priceCents).toBe(3000); // sliding scale still applies
      expect(row.currency).toBe("USD");
    }
    expect(payTherapistForCoveredBooking).toHaveBeenCalledTimes(4);
    for (const id of result.bookingIds) {
      expect(payTherapistForCoveredBooking).toHaveBeenCalledWith(id);
    }
  });

  it("leaves dev bookings (no subscription) uncovered and transfers nothing", async () => {
    setupPair("America/Los_Angeles");
    await fulfil({ subscriptionId: null });
    expect(h.inserted).toHaveLength(4);
    for (const row of h.inserted) {
      expect("paymentStatus" in row).toBe(false);
    }
    expect(payTherapistForCoveredBooking).not.toHaveBeenCalled();
  });

  it("returns booking ids earliest-first, matching insertion order", async () => {
    setupPair("America/Los_Angeles");
    const result = await fulfil();
    expect(result.bookingIds).toEqual(h.inserted.map((r) => r.id));
    const times = h.inserted.map((r) => (r.startsAt as Date).getTime());
    expect(times).toEqual([...times].sort((a, b) => a - b));
  });
});
