import { describe, expect, it } from "vitest";
import { deriveOverallStatus, isStepActionable } from "./steps";

describe("deriveOverallStatus", () => {
  it("is pending when nothing reviewed", () => {
    expect(
      deriveOverallStatus({ credentials: "pending", culturalReview: "pending", trialSessions: "pending" })
    ).toBe("pending");
  });

  it("is in_review once any step passed", () => {
    expect(
      deriveOverallStatus({ credentials: "passed", culturalReview: "pending", trialSessions: "pending" })
    ).toBe("in_review");
  });

  it("is approved only when all steps passed", () => {
    expect(
      deriveOverallStatus({ credentials: "passed", culturalReview: "passed", trialSessions: "passed" })
    ).toBe("approved");
  });

  it("is rejected on any failure, even with passes", () => {
    expect(
      deriveOverallStatus({ credentials: "passed", culturalReview: "failed", trialSessions: "pending" })
    ).toBe("rejected");
  });
});

describe("isStepActionable", () => {
  it("first step is always actionable", () => {
    expect(
      isStepActionable(
        { credentials: "pending", culturalReview: "pending", trialSessions: "pending" },
        "credentials"
      )
    ).toBe(true);
  });

  it("later steps require all prior passes", () => {
    const steps = { credentials: "passed", culturalReview: "pending", trialSessions: "pending" } as const;
    expect(isStepActionable(steps, "culturalReview")).toBe(true);
    expect(isStepActionable(steps, "trialSessions")).toBe(false);
  });
});
