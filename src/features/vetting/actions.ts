"use server";

import { z } from "zod";
import { eq } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { hasAdminAccess } from "@/lib/admin-access";
import { db } from "@/db";
import { therapistProfiles } from "@/db/schema";
import {
  VETTING_STEPS,
  deriveOverallStatus,
  isStepActionable,
  type StepStatuses,
} from "./steps";

/**
 * Therapist vetting (PRD 4.5): credential verification → cultural-competency
 * review → supervised trial sessions. Steps are reviewed in order by an
 * admin; the overall status is derived, never set directly. Approval is
 * deterministic and admin-only — never automated or AI-decided (CLAUDE.md).
 */

const stepSchema = z.object({
  therapistId: z.string().uuid(),
  step: z.enum(VETTING_STEPS),
  outcome: z.enum(["passed", "failed", "pending"]), // pending = re-open the step
});

export async function setVettingStep(input: z.infer<typeof stepSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!hasAdminAccess(session)) {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = stepSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.id, parsed.data.therapistId),
  });
  if (!therapist) return { ok: false as const, error: "invalid" as const };

  const steps: StepStatuses = {
    credentials: therapist.vettingCredentials,
    culturalReview: therapist.vettingCulturalReview,
    trialSessions: therapist.vettingTrialSessions,
  };
  if (!isStepActionable(steps, parsed.data.step)) {
    return { ok: false as const, error: "step_locked" as const };
  }

  steps[parsed.data.step] = parsed.data.outcome;
  // Re-opening an earlier step invalidates everything after it.
  const idx = VETTING_STEPS.indexOf(parsed.data.step);
  if (parsed.data.outcome !== "passed") {
    for (const later of VETTING_STEPS.slice(idx + 1)) steps[later] = "pending";
  }

  await db
    .update(therapistProfiles)
    .set({
      vettingCredentials: steps.credentials,
      vettingCulturalReview: steps.culturalReview,
      vettingTrialSessions: steps.trialSessions,
      vettingStatus: deriveOverallStatus(steps),
      updatedAt: new Date(),
    })
    .where(eq(therapistProfiles.id, therapist.id));

  revalidatePath("/admin/vetting");
  return { ok: true as const };
}
