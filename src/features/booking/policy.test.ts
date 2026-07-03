import { describe, expect, it } from "vitest";
import { isLateCancellation } from "./policy";

const HOUR = 60 * 60 * 1000;

describe("isLateCancellation", () => {
  const startsAt = new Date("2026-07-10T12:00:00Z");

  it("is on time outside the window", () => {
    expect(isLateCancellation(startsAt, 24, new Date(startsAt.getTime() - 25 * HOUR))).toBe(false);
    expect(isLateCancellation(startsAt, 24, new Date(startsAt.getTime() - 24 * HOUR))).toBe(false);
  });

  it("is late inside the window", () => {
    expect(isLateCancellation(startsAt, 24, new Date(startsAt.getTime() - 23 * HOUR))).toBe(true);
    expect(isLateCancellation(startsAt, 24, new Date(startsAt.getTime() - 1 * HOUR))).toBe(true);
  });

  it("a zero-hour window never marks late before start", () => {
    expect(isLateCancellation(startsAt, 0, new Date(startsAt.getTime() - 1))).toBe(false);
  });
});
