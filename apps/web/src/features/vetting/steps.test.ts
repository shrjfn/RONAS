import { describe, expect, it } from "vitest";
import { isStepActionable } from "./steps";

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
