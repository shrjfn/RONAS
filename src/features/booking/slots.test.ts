import { describe, expect, it } from "vitest";
import {
  addDaysToIsoDate,
  busyBlockToUtcInterval,
  computeOpenSlots,
  computeRecurringSeries,
  weeklyOccurrences,
  type AvailabilityRule,
} from "./slots";

// Tuesday 9:00–12:00 therapist-local
const TUE_MORNING: AvailabilityRule[] = [{ weekday: 2, startMinute: 540, endMinute: 720 }];

function slotsInZone(tz: string, now: Date, rules = TUE_MORNING, busy: { startsAt: Date; durationMin: number }[] = []) {
  return computeOpenSlots({ rules, therapistTimezone: tz, busy, now });
}

describe("computeOpenSlots — DST safety", () => {
  it("keeps therapist wall-clock time across the US spring-forward transition", () => {
    // DST in America/Los_Angeles began Sun 2026-03-08.
    const now = new Date("2026-03-02T00:00:00Z");
    const slots = slotsInZone("America/Los_Angeles", now);
    // Tue Mar 3 (PST, UTC-8): 9:00 local = 17:00 UTC
    expect(slots).toContainEqual(new Date("2026-03-03T17:00:00Z"));
    // Tue Mar 10 (PDT, UTC-7): 9:00 local = 16:00 UTC
    expect(slots).toContainEqual(new Date("2026-03-10T16:00:00Z"));
  });

  it("keeps therapist wall-clock time across the EU fall-back transition", () => {
    // CET/CEST switch on Sun 2026-10-25.
    const now = new Date("2026-10-19T00:00:00Z");
    const slots = slotsInZone("Europe/London", now);
    // Tue Oct 20 (BST, UTC+1): 9:00 local = 08:00 UTC
    expect(slots).toContainEqual(new Date("2026-10-20T08:00:00Z"));
    // Tue Oct 27 (GMT, UTC+0): 9:00 local = 09:00 UTC
    expect(slots).toContainEqual(new Date("2026-10-27T09:00:00Z"));
  });

  it("handles zones without DST (Asia/Dubai) and non-hour offsets (Asia/Tehran)", () => {
    const now = new Date("2026-03-02T00:00:00Z");
    const dubai = slotsInZone("Asia/Dubai", now);
    expect(dubai).toContainEqual(new Date("2026-03-03T05:00:00Z")); // UTC+4 year-round
    const tehran = slotsInZone("Asia/Tehran", now);
    expect(tehran).toContainEqual(new Date("2026-03-03T05:30:00Z")); // UTC+3:30
  });
});

describe("computeOpenSlots — rules", () => {
  const now = new Date("2026-03-02T00:00:00Z");

  it("fits 50-minute sessions on a 60-minute grid within the window", () => {
    const slots = slotsInZone("UTC", now);
    const tue = slots.filter((s) => s.toISOString().startsWith("2026-03-03"));
    // 9:00–12:00 → starts at 9:00, 10:00, 11:00 (11:00+50 ≤ 12:00)
    expect(tue.map((s) => s.toISOString())).toEqual([
      "2026-03-03T09:00:00.000Z",
      "2026-03-03T10:00:00.000Z",
      "2026-03-03T11:00:00.000Z",
    ]);
  });

  it("excludes slots that overlap existing bookings", () => {
    const busy = [{ startsAt: new Date("2026-03-03T10:00:00Z"), durationMin: 50 }];
    const slots = slotsInZone("UTC", now, TUE_MORNING, busy);
    expect(slots).not.toContainEqual(new Date("2026-03-03T10:00:00Z"));
    expect(slots).toContainEqual(new Date("2026-03-03T09:00:00Z"));
    expect(slots).toContainEqual(new Date("2026-03-03T11:00:00Z"));
  });

  it("enforces the minimum lead time", () => {
    // now = Tue 08:30 UTC → the 9:00 and 10:00 slots are under 2h notice
    const lateNow = new Date("2026-03-03T08:30:00Z");
    const slots = slotsInZone("UTC", lateNow);
    expect(slots).not.toContainEqual(new Date("2026-03-03T09:00:00Z"));
    expect(slots).not.toContainEqual(new Date("2026-03-03T10:00:00Z"));
    expect(slots).toContainEqual(new Date("2026-03-03T11:00:00Z"));
  });

  it("returns slots sorted ascending", () => {
    const slots = slotsInZone("Europe/Berlin", now);
    const times = slots.map((s) => s.getTime());
    expect(times).toEqual([...times].sort((a, b) => a - b));
  });

  it("offers both windows when a weekday is split around a break", () => {
    // Tuesday 9:00–12:00 and 14:00–17:00 — a lunch break in between.
    const split: AvailabilityRule[] = [
      { weekday: 2, startMinute: 540, endMinute: 720 },
      { weekday: 2, startMinute: 840, endMinute: 1020 },
    ];
    const slots = computeOpenSlots({ rules: split, therapistTimezone: "UTC", busy: [], now });
    const tue = slots
      .filter((s) => s.toISOString().startsWith("2026-03-03"))
      .map((s) => s.toISOString());
    expect(tue).toEqual([
      "2026-03-03T09:00:00.000Z",
      "2026-03-03T10:00:00.000Z",
      "2026-03-03T11:00:00.000Z",
      "2026-03-03T14:00:00.000Z",
      "2026-03-03T15:00:00.000Z",
      "2026-03-03T16:00:00.000Z",
    ]);
    // The break itself is never offered.
    expect(tue).not.toContain("2026-03-03T12:00:00.000Z");
    expect(tue).not.toContain("2026-03-03T13:00:00.000Z");
  });
});

describe("computeOpenSlots — time off", () => {
  const now = new Date("2026-03-02T00:00:00Z");

  it("blocks every slot on a single day off", () => {
    const slots = computeOpenSlots({
      rules: TUE_MORNING,
      therapistTimezone: "UTC",
      busy: [],
      timeOff: [{ startDate: "2026-03-03", endDate: "2026-03-03" }],
      now,
    });
    expect(slots.some((s) => s.toISOString().startsWith("2026-03-03"))).toBe(false);
    // The following Tuesday is still bookable.
    expect(slots).toContainEqual(new Date("2026-03-10T09:00:00Z"));
  });

  it("blocks an inclusive multi-day range and nothing outside it", () => {
    const slots = computeOpenSlots({
      rules: TUE_MORNING,
      therapistTimezone: "UTC",
      busy: [],
      // Covers both Tuesdays in the 14-day horizon.
      timeOff: [{ startDate: "2026-03-03", endDate: "2026-03-10" }],
      now,
    });
    expect(slots).toEqual([]);
  });

  it("applies the range in the therapist's zone, not UTC", () => {
    // Tehran is UTC+3:30, so 9:00 local Tue Mar 3 is 05:30Z — still Mar 3
    // locally. A day off on Mar 3 must remove it.
    const slots = computeOpenSlots({
      rules: TUE_MORNING,
      therapistTimezone: "Asia/Tehran",
      busy: [],
      timeOff: [{ startDate: "2026-03-03", endDate: "2026-03-03" }],
      now,
    });
    expect(slots).not.toContainEqual(new Date("2026-03-03T05:30:00Z"));
  });

  it("leaves slots untouched when no time off is set", () => {
    const withEmpty = computeOpenSlots({
      rules: TUE_MORNING,
      therapistTimezone: "UTC",
      busy: [],
      timeOff: [],
      now,
    });
    expect(withEmpty).toEqual(slotsInZone("UTC", now));
  });
});

describe("computeOpenSlots — hand-entered busy blocks", () => {
  const now = new Date("2026-03-02T00:00:00Z");

  const withBlocks = (
    tz: string,
    blocks: { date: string; startMinute: number; endMinute: number }[],
    rules = TUE_MORNING
  ) => computeOpenSlots({ rules, therapistTimezone: tz, busy: [], busyBlocks: blocks, now });

  it("removes only the slots a partial-day block covers", () => {
    // Busy 10:00–11:00 local: the 10:00 session (10:00–10:50) is gone, the
    // 9:00 one (ends 9:50) and the 11:00 one are untouched.
    const slots = withBlocks("UTC", [
      { date: "2026-03-03", startMinute: 600, endMinute: 660 },
    ]);
    const tue = slots.filter((s) => s.toISOString().startsWith("2026-03-03"));
    expect(tue.map((s) => s.toISOString())).toEqual([
      "2026-03-03T09:00:00.000Z",
      "2026-03-03T11:00:00.000Z",
    ]);
  });

  it("removes a slot the block only partly overlaps", () => {
    // 09:30–10:15 clips the tail of the 9:00 session and the head of the 10:00.
    const slots = withBlocks("UTC", [
      { date: "2026-03-03", startMinute: 570, endMinute: 615 },
    ]);
    const tue = slots.filter((s) => s.toISOString().startsWith("2026-03-03"));
    expect(tue.map((s) => s.toISOString())).toEqual(["2026-03-03T11:00:00.000Z"]);
  });

  it("leaves a block that ends exactly when a session starts alone", () => {
    // 08:00–09:00 abuts the 9:00 session without overlapping it.
    const slots = withBlocks("UTC", [
      { date: "2026-03-03", startMinute: 480, endMinute: 540 },
    ]);
    expect(slots).toContainEqual(new Date("2026-03-03T09:00:00Z"));
  });

  it("applies to that date only, leaving the same weekday next week open", () => {
    const slots = withBlocks("UTC", [
      { date: "2026-03-03", startMinute: 0, endMinute: 24 * 60 },
    ]);
    expect(slots.some((s) => s.toISOString().startsWith("2026-03-03"))).toBe(false);
    expect(slots).toContainEqual(new Date("2026-03-10T09:00:00Z"));
  });

  it("blocks the therapist's wall-clock hours, not the UTC ones (Asia/Tehran)", () => {
    // Tehran is UTC+3:30 — 10:00 local is 06:30Z. Blocking 10:00–11:00 local
    // must drop that session, not the one an hour off in UTC terms.
    const slots = withBlocks("Asia/Tehran", [
      { date: "2026-03-03", startMinute: 600, endMinute: 660 },
    ]);
    expect(slots).not.toContainEqual(new Date("2026-03-03T06:30:00Z"));
    expect(slots).toContainEqual(new Date("2026-03-03T05:30:00Z"));
    expect(slots).toContainEqual(new Date("2026-03-03T07:30:00Z"));
  });

  it("keeps blocking the same local hours across a DST transition", () => {
    // Los Angeles springs forward Sun 2026-03-08. A 9:00–10:00 local block on
    // each Tuesday must drop the 9:00 session on both, despite the UTC instant
    // moving from 17:00Z to 16:00Z.
    const slots = computeOpenSlots({
      rules: TUE_MORNING,
      therapistTimezone: "America/Los_Angeles",
      busy: [],
      busyBlocks: [
        { date: "2026-03-03", startMinute: 540, endMinute: 600 },
        { date: "2026-03-10", startMinute: 540, endMinute: 600 },
      ],
      now,
    });
    expect(slots).not.toContainEqual(new Date("2026-03-03T17:00:00Z")); // PST
    expect(slots).not.toContainEqual(new Date("2026-03-10T16:00:00Z")); // PDT
    expect(slots).toContainEqual(new Date("2026-03-03T18:00:00Z"));
    expect(slots).toContainEqual(new Date("2026-03-10T17:00:00Z"));
  });

  it("combines with existing bookings and time off", () => {
    const slots = computeOpenSlots({
      rules: TUE_MORNING,
      therapistTimezone: "Europe/London",
      // 9:00 London (GMT in March until the 29th) = 09:00Z
      busy: [{ startsAt: new Date("2026-03-03T09:00:00Z"), durationMin: 50 }],
      busyBlocks: [{ date: "2026-03-03", startMinute: 600, endMinute: 660 }],
      timeOff: [{ startDate: "2026-03-10", endDate: "2026-03-10" }],
      now,
    });
    // Only the 11:00 London session survives on Mar 3; Mar 10 is off entirely.
    expect(slots.map((s) => s.toISOString())).toEqual(["2026-03-03T11:00:00.000Z"]);
  });

  it("leaves slots untouched when no blocks are set", () => {
    expect(withBlocks("UTC", [])).toEqual(slotsInZone("UTC", now));
  });
});

describe("busyBlockToUtcInterval", () => {
  it("resolves the block's local hours against the zone's offset for that date", () => {
    const block = { date: "2026-03-10", startMinute: 540, endMinute: 660 };
    const { start, end } = busyBlockToUtcInterval(block, "America/Los_Angeles");
    // Mar 10 is already PDT (UTC-7).
    expect(start.toISOString()).toBe("2026-03-10T16:00:00.000Z");
    expect(end.toISOString()).toBe("2026-03-10T18:00:00.000Z");
  });

  it("uses the pre-transition offset for a date before the switch", () => {
    const { start } = busyBlockToUtcInterval(
      { date: "2026-03-03", startMinute: 540, endMinute: 660 },
      "America/Los_Angeles"
    );
    expect(start.toISOString()).toBe("2026-03-03T17:00:00.000Z"); // PST
  });
});

describe("addDaysToIsoDate", () => {
  it("rolls over months and years", () => {
    expect(addDaysToIsoDate("2026-03-03", 7)).toBe("2026-03-10");
    expect(addDaysToIsoDate("2026-12-30", 3)).toBe("2027-01-02");
    expect(addDaysToIsoDate("2028-02-28", 1)).toBe("2028-02-29"); // leap year
  });
});

describe("weeklyOccurrences — monthly-plan recurrence", () => {
  it("keeps the therapist's wall-clock time across the US spring-forward", () => {
    // 9:00 Tue Mar 3 in Los Angeles (PST, UTC-8); DST begins Sun Mar 8, so the
    // later weeks are PDT (UTC-7). A +7-day instant offset would drift an hour.
    const first = new Date("2026-03-03T17:00:00Z");
    const series = weeklyOccurrences(first, "America/Los_Angeles");
    expect(series.map((d) => d.toISOString())).toEqual([
      "2026-03-03T17:00:00.000Z",
      "2026-03-10T16:00:00.000Z",
      "2026-03-17T16:00:00.000Z",
      "2026-03-24T16:00:00.000Z",
    ]);
  });

  it("keeps the therapist's wall-clock time across the UK fall-back", () => {
    // 9:00 Tue Oct 20 in London (BST, UTC+1); clocks go back Sun Oct 25.
    const first = new Date("2026-10-20T08:00:00Z");
    const series = weeklyOccurrences(first, "Europe/London");
    expect(series.map((d) => d.toISOString())).toEqual([
      "2026-10-20T08:00:00.000Z",
      "2026-10-27T09:00:00.000Z",
      "2026-11-03T09:00:00.000Z",
      "2026-11-10T09:00:00.000Z",
    ]);
  });

  it("holds steady in zones without DST, including half-hour offsets", () => {
    const dubai = weeklyOccurrences(new Date("2026-03-03T05:00:00Z"), "Asia/Dubai");
    expect(dubai.map((d) => d.toISOString().slice(11))).toEqual(Array(4).fill("05:00:00.000Z"));
    const tehran = weeklyOccurrences(new Date("2026-03-03T05:30:00Z"), "Asia/Tehran");
    expect(tehran.map((d) => d.toISOString().slice(11))).toEqual(Array(4).fill("05:30:00.000Z"));
    // …and every occurrence is exactly a week later on the calendar.
    expect(tehran.map((d) => d.toISOString().slice(0, 10))).toEqual([
      "2026-03-03",
      "2026-03-10",
      "2026-03-17",
      "2026-03-24",
    ]);
  });

  it("crosses month and year boundaries", () => {
    const series = weeklyOccurrences(new Date("2026-12-22T09:00:00Z"), "UTC");
    expect(series.map((d) => d.toISOString().slice(0, 10))).toEqual([
      "2026-12-22",
      "2026-12-29",
      "2027-01-05",
      "2027-01-12",
    ]);
  });
});

describe("computeRecurringSeries — availability of each week", () => {
  const now = new Date("2026-03-02T00:00:00Z");
  const first = new Date("2026-03-03T17:00:00Z"); // 9:00 Tue in Los Angeles

  const series = (over: Partial<Parameters<typeof computeRecurringSeries>[0]> = {}) =>
    computeRecurringSeries({
      rules: TUE_MORNING,
      therapistTimezone: "America/Los_Angeles",
      busy: [],
      now,
      firstStartsAt: first,
      ...over,
    });

  it("reserves four weeks, reaching past the 14-day browsing horizon", () => {
    const result = series();
    expect(result).toHaveLength(4);
    expect(result.every((o) => o.available)).toBe(true);
    // Week 4 is 21 days out — outside what /book offers, still bookable here.
    const horizon = computeOpenSlots({
      rules: TUE_MORNING,
      therapistTimezone: "America/Los_Angeles",
      busy: [],
      now,
    });
    expect(horizon).not.toContainEqual(result[3].startsAt);
  });

  it("marks a week the therapist has taken off, without dropping it", () => {
    const result = series({ timeOff: [{ startDate: "2026-03-17", endDate: "2026-03-17" }] });
    expect(result.map((o) => o.available)).toEqual([true, true, false, true]);
    expect(result[2].startsAt.toISOString()).toBe("2026-03-17T16:00:00.000Z");
  });

  it("marks a week already booked by someone else", () => {
    const result = series({
      busy: [{ startsAt: new Date("2026-03-10T16:00:00Z"), durationMin: 50 }],
    });
    expect(result.map((o) => o.available)).toEqual([true, false, true, true]);
  });

  it("marks a week blocked by a hand-entered busy block", () => {
    const result = series({
      busyBlocks: [{ date: "2026-03-24", startMinute: 540, endMinute: 600 }],
    });
    expect(result.map((o) => o.available)).toEqual([true, true, true, false]);
  });

  it("marks the whole series unavailable when the weekday is no longer offered", () => {
    // Therapist now works Wednesdays only.
    const result = series({ rules: [{ weekday: 3, startMinute: 540, endMinute: 720 }] });
    expect(result.map((o) => o.available)).toEqual([false, false, false, false]);
  });
});
