import { describe, expect, it } from "vitest";
import { computeOpenSlots, type AvailabilityRule } from "./slots";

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
});
