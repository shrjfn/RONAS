import { describe, expect, it } from "vitest";
import {
  countDeliveredSessions,
  hasCompletedFullPackage,
  isAutoSubscriptionEligible,
  isDelivered,
  pickPackageForBooking,
  remainingCredits,
  SESSIONS_FOR_AUTO_SUBSCRIPTION,
  type PackageCredit,
} from "./packages";
import {
  packageExpiresAt,
  packagePriceCents,
  packageSessionPriceCents,
  SESSION_PACKAGE,
  applySlidingScale,
} from "./pricing";

const NOW = new Date("2026-03-15T12:00:00Z");

function booking(overrides: Partial<{ startsAt: Date; durationMin: number; status: string }> = {}) {
  return {
    startsAt: new Date("2026-03-15T10:00:00Z"),
    durationMin: 50,
    status: "confirmed",
    ...overrides,
  };
}

describe("package pricing", () => {
  it("is a package of four — one month of the Care plan", () => {
    expect(SESSION_PACKAGE.sessions).toBe(4);
    expect(SESSIONS_FOR_AUTO_SUBSCRIPTION).toBe(4);
  });

  it("discounts each session below the single-session price", () => {
    // $50 single → $45 per session in a package
    expect(packageSessionPriceCents(5000, "standard")).toBe(4500);
    expect(packagePriceCents(5000, "standard")).toBe(18_000);
  });

  it("stacks the sliding scale before the package discount", () => {
    // $50 → sliding tier 40% off = $30 → package 10% off = $27
    expect(applySlidingScale(5000, "sliding")).toBe(3000);
    expect(packageSessionPriceCents(5000, "sliding")).toBe(2700);
    expect(packagePriceCents(5000, "sliding")).toBe(10_800);
  });

  it("keeps the total an exact multiple of the credit price", () => {
    for (const price of [4001, 4999, 6500, 101]) {
      for (const tier of ["standard", "reduced", "sliding"] as const) {
        const unit = packageSessionPriceCents(price, tier);
        expect(Number.isInteger(unit)).toBe(true);
        expect(packagePriceCents(price, tier)).toBe(unit * SESSION_PACKAGE.sessions);
        // never more than paying per session
        expect(unit).toBeLessThanOrEqual(applySlidingScale(price, tier));
      }
    }
  });

  it("expires credits a fixed elapsed duration after purchase", () => {
    // A pure duration, so a DST transition in between cannot shift it.
    const purchased = new Date("2026-03-01T00:00:00Z");
    expect(packageExpiresAt(purchased).getTime() - purchased.getTime()).toBe(
      SESSION_PACKAGE.validityDays * 86_400_000
    );
  });
});

describe("isDelivered", () => {
  it("counts a confirmed session only once the whole slot has elapsed", () => {
    // starts 10:00, 50 min → delivered at 10:50, now is 12:00
    expect(isDelivered(booking(), NOW)).toBe(true);
    expect(isDelivered(booking({ startsAt: new Date("2026-03-15T11:30:00Z") }), NOW)).toBe(false);
    // exactly at the end instant counts
    expect(isDelivered(booking({ startsAt: new Date("2026-03-15T11:10:00Z") }), NOW)).toBe(true);
  });

  it("honours an explicit completion regardless of the clock", () => {
    expect(
      isDelivered(booking({ status: "completed", startsAt: new Date("2026-04-01T10:00:00Z") }), NOW)
    ).toBe(true);
  });

  it("never counts cancelled or unpaid-pending sessions", () => {
    for (const status of ["cancelled_by_client", "cancelled_by_therapist", "pending"]) {
      expect(isDelivered(booking({ status }), NOW)).toBe(false);
    }
  });

  it("counts across a mixed history", () => {
    expect(
      countDeliveredSessions(
        [
          booking(),
          booking({ status: "completed" }),
          booking({ status: "cancelled_by_client" }),
          booking({ startsAt: new Date("2026-03-20T10:00:00Z") }),
        ],
        NOW
      )
    ).toBe(2);
  });
});

describe("package credits", () => {
  const pkg = (over: Partial<PackageCredit> = {}): PackageCredit => ({
    id: "p1",
    sessionsTotal: 4,
    used: 0,
    remaining: 4,
    sessionPriceCents: 4500,
    currency: "USD",
    expiresAt: new Date("2026-06-01T00:00:00Z"),
    ...over,
  });

  it("never reports negative remaining credits", () => {
    expect(remainingCredits(4, 5)).toBe(0);
    expect(remainingCredits(4, 1)).toBe(3);
  });

  it("spends the soonest-expiring package first", () => {
    const soon = pkg({ id: "soon", expiresAt: new Date("2026-04-01T00:00:00Z") });
    const later = pkg({ id: "later", expiresAt: new Date("2026-09-01T00:00:00Z") });
    expect(pickPackageForBooking([later, soon], NOW)?.id).toBe("soon");
  });

  it("skips exhausted and expired packages", () => {
    const spent = pkg({ id: "spent", used: 4, remaining: 0 });
    const expired = pkg({ id: "expired", expiresAt: new Date("2026-01-01T00:00:00Z") });
    expect(pickPackageForBooking([spent, expired], NOW)).toBeNull();
    expect(pickPackageForBooking([spent, expired, pkg()], NOW)?.id).toBe("p1");
  });
});

describe("isAutoSubscriptionEligible", () => {
  const base = {
    deliveredSessions: 4,
    optedIn: true,
    hasSubscription: false,
    prepaidRemaining: 0,
    alreadyActivated: false,
  };

  it("activates after a full package has been delivered", () => {
    expect(isAutoSubscriptionEligible(base)).toBe(true);
    expect(isAutoSubscriptionEligible({ ...base, deliveredSessions: 9 })).toBe(true);
  });

  it("waits until the fourth session is delivered", () => {
    for (const delivered of [0, 1, 3]) {
      expect(isAutoSubscriptionEligible({ ...base, deliveredSessions: delivered })).toBe(false);
    }
  });

  it("never starts a recurring charge without consent", () => {
    expect(isAutoSubscriptionEligible({ ...base, optedIn: false })).toBe(false);
  });

  it("does not bill over an existing plan or unspent prepaid credits", () => {
    expect(isAutoSubscriptionEligible({ ...base, hasSubscription: true })).toBe(false);
    expect(isAutoSubscriptionEligible({ ...base, prepaidRemaining: 1 })).toBe(false);
  });

  it("activates at most once", () => {
    expect(isAutoSubscriptionEligible({ ...base, alreadyActivated: true })).toBe(false);
  });
});

describe("hasCompletedFullPackage", () => {
  it("is the same threshold, without the consent gate", () => {
    expect(hasCompletedFullPackage(3)).toBe(false);
    expect(hasCompletedFullPackage(4)).toBe(true);
  });
});
