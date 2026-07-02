"use server";

import { z } from "zod";
import { eq } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { therapistProfiles } from "@/db/schema";

/**
 * Therapist vetting (PRD 4.5): credential verification → cultural-competency
 * review → approval. Transitions are deterministic and admin-only; approval
 * is never automated or AI-decided (see CLAUDE.md licensing rules).
 */

const VETTING_TRANSITIONS: Record<string, readonly string[]> = {
  pending: ["in_review"],
  in_review: ["approved", "rejected"],
  // re-open either terminal state for a fresh review
  approved: ["in_review"],
  rejected: ["in_review"],
};

const vettingSchema = z.object({
  therapistId: z.string().uuid(),
  status: z.enum(["pending", "in_review", "approved", "rejected"]),
});

export async function setVettingStatus(input: z.infer<typeof vettingSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "admin") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = vettingSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.id, parsed.data.therapistId),
  });
  if (!therapist) return { ok: false as const, error: "invalid" as const };
  if (!VETTING_TRANSITIONS[therapist.vettingStatus]?.includes(parsed.data.status)) {
    return { ok: false as const, error: "invalid_transition" as const };
  }

  await db
    .update(therapistProfiles)
    .set({ vettingStatus: parsed.data.status, updatedAt: new Date() })
    .where(eq(therapistProfiles.id, therapist.id));

  revalidatePath("/admin");
  return { ok: true as const };
}
