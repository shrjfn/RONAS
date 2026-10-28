// Multi-step vetting workflow (PRD 4.5): credential verification →
// cultural-competency review → supervised trial sessions. Pure derivation
// logic, unit-tested; approval is deterministic code, never AI.

export const VETTING_STEPS = ["credentials", "culturalReview", "trialSessions"] as const;
export type VettingStep = (typeof VETTING_STEPS)[number];
export type StepStatus = "pending" | "passed" | "failed";
export type OverallStatus = "pending" | "in_review" | "approved" | "rejected";

export type StepStatuses = Record<VettingStep, StepStatus>;

/** Steps run in order: a step is actionable only when all prior steps passed. */
export function isStepActionable(steps: StepStatuses, step: VettingStep): boolean {
  const index = VETTING_STEPS.indexOf(step);
  return VETTING_STEPS.slice(0, index).every((s) => steps[s] === "passed");
}
