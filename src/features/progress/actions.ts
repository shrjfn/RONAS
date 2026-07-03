"use server";

import { z } from "zod";
import { and, eq } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { clientProfiles, goals, moodEntries } from "@/db/schema";
import { encrypt } from "@/lib/crypto";

async function requireClient() {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") return null;
  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  return client ?? null;
}

const checkInSchema = z.object({
  score: z.number().int().min(1).max(5),
  note: z.string().trim().max(1000).optional(),
});

export async function checkInMood(input: z.infer<typeof checkInSchema>) {
  const client = await requireClient();
  if (!client) return { ok: false as const, error: "unauthorized" as const };
  const parsed = checkInSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  await db.insert(moodEntries).values({
    clientId: client.id,
    score: parsed.data.score,
    noteEncrypted: parsed.data.note ? encrypt(parsed.data.note) : null,
  });
  revalidatePath("/progress");
  return { ok: true as const };
}

const addGoalSchema = z.object({ title: z.string().trim().min(1).max(200) });

export async function addGoal(input: z.infer<typeof addGoalSchema>) {
  const client = await requireClient();
  if (!client) return { ok: false as const, error: "unauthorized" as const };
  const parsed = addGoalSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  await db.insert(goals).values({
    clientId: client.id,
    titleEncrypted: encrypt(parsed.data.title),
  });
  revalidatePath("/progress");
  return { ok: true as const };
}

const toggleGoalSchema = z.object({ goalId: z.string().uuid() });

export async function toggleGoal(input: z.infer<typeof toggleGoalSchema>) {
  const client = await requireClient();
  if (!client) return { ok: false as const, error: "unauthorized" as const };
  const parsed = toggleGoalSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const goal = await db.query.goals.findFirst({
    where: and(eq(goals.id, parsed.data.goalId), eq(goals.clientId, client.id)),
  });
  if (!goal) return { ok: false as const, error: "invalid" as const };

  const done = goal.status === "active";
  await db
    .update(goals)
    .set({ status: done ? "done" : "active", completedAt: done ? new Date() : null })
    .where(eq(goals.id, goal.id));
  revalidatePath("/progress");
  return { ok: true as const };
}

const sharingSchema = z.object({ share: z.boolean() });

/** Client-controlled sharing toggle (PRD 4.6) — off by default. */
export async function setProgressSharing(input: z.infer<typeof sharingSchema>) {
  const client = await requireClient();
  if (!client) return { ok: false as const, error: "unauthorized" as const };
  const parsed = sharingSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  await db
    .update(clientProfiles)
    .set({ shareProgressWithTherapist: parsed.data.share, updatedAt: new Date() })
    .where(eq(clientProfiles.id, client.id));
  revalidatePath("/progress");
  return { ok: true as const };
}
