// Multi-step vetting workflow (PRD 4.5): credential verification →
// cultural-competency review → supervised trial sessions. Pure derivation
// logic, unit-tested; approval is deterministic code, never AI.

export const VETTING_STEPS = ["credentials", "culturalReview", "trialSessions"] as const;
export type VettingStep = (typeof VETTING_STEPS)[number];
export type StepStatus = "pending" | "passed" | "failed";
export type OverallStatus = "pending" | "in_review" | "approved" | "rejected";

export type StepStatuses = Record<VettingStep, StepStatus>;

/**
 * Overall status from step states: any failure rejects; all passed approves;
 * any progress means in review; untouched means pending.
 */
export function deriveOverallStatus(steps: StepStatuses): OverallStatus {
  const values = VETTING_STEPS.map((s) => steps[s]);
  if (values.includes("failed")) return "rejected";
  if (values.every((v) => v === "passed")) return "approved";
  if (values.some((v) => v !== "pending")) return "in_review";
  return "pending";
}

/** Steps run in order: a step is actionable only when all prior steps passed. */
export function isStepActionable(steps: StepStatuses, step: VettingStep): boolean {
  const index = VETTING_STEPS.indexOf(step);
  return VETTING_STEPS.slice(0, index).every((s) => steps[s] === "passed");
}
