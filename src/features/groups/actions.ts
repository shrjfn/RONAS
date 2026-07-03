"use server";

import { z } from "zod";
import { and, count, eq } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import {
  clientProfiles,
  groupMemberships,
  groupSessions,
  therapistProfiles,
  therapyGroups,
} from "@/db/schema";
import { createGroupRoom } from "@/lib/daily";

const GROUP_TRACKS = ["anxiety", "depression", "relationships", "migration"] as const;

async function requireApprovedTherapist() {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") return null;
  const therapist = await db.query.therapistProfiles.findFirst({
    where: and(
      eq(therapistProfiles.userId, session.user.id),
      eq(therapistProfiles.vettingStatus, "approved")
    ),
  });
  return therapist ?? null;
}

const createGroupSchema = z.object({
  track: z.enum(GROUP_TRACKS),
  title: z.string().trim().min(3).max(120),
  titleFa: z.string().trim().max(120).optional(),
  description: z.string().trim().max(1000).optional(),
  descriptionFa: z.string().trim().max(1000).optional(),
  capacity: z.number().int().min(2).max(12).default(8),
});

/** Only approved therapists facilitate groups (PRD 4.7). */
export async function createGroup(input: z.infer<typeof createGroupSchema>) {
  const therapist = await requireApprovedTherapist();
  if (!therapist) return { ok: false as const, error: "unauthorized" as const };
  const parsed = createGroupSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const [created] = await db
    .insert(therapyGroups)
    .values({
      facilitatorId: therapist.id,
      track: parsed.data.track,
      title: parsed.data.title,
      titleFa: parsed.data.titleFa || null,
      description: parsed.data.description || null,
      descriptionFa: parsed.data.descriptionFa || null,
      capacity: parsed.data.capacity,
    })
    .returning({ id: therapyGroups.id });

  revalidatePath("/groups");
  return { ok: true as const, groupId: created.id };
}

const scheduleSchema = z.object({
  groupId: z.string().uuid(),
  // UTC instant, epoch ms — the form converts from the facilitator's zone
  startsAtMs: z.number().int().positive(),
  durationMin: z.number().int().min(30).max(120).default(60),
});

export async function scheduleGroupSession(input: z.infer<typeof scheduleSchema>) {
  const therapist = await requireApprovedTherapist();
  if (!therapist) return { ok: false as const, error: "unauthorized" as const };
  const parsed = scheduleSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };
  if (parsed.data.startsAtMs <= Date.now()) {
    return { ok: false as const, error: "invalid" as const };
  }

  const group = await db.query.therapyGroups.findFirst({
    where: and(
      eq(therapyGroups.id, parsed.data.groupId),
      eq(therapyGroups.facilitatorId, therapist.id)
    ),
  });
  if (!group) return { ok: false as const, error: "unauthorized" as const };

  const startsAt = new Date(parsed.data.startsAtMs);
  let videoRoomUrl: string | null = null;
  try {
    const room = await createGroupRoom({ startsAt, durationMin: parsed.data.durationMin });
    videoRoomUrl = room?.url ?? null;
  } catch {
    // The session page explains when video is unavailable; never log details.
    videoRoomUrl = null;
  }

  await db.insert(groupSessions).values({
    groupId: group.id,
    startsAt,
    durationMin: parsed.data.durationMin,
    videoRoomUrl,
  });

  revalidatePath(`/groups/${group.id}`);
  revalidatePath("/groups");
  return { ok: true as const };
}

const joinSchema = z.object({ groupId: z.string().uuid() });

/** Join an open group; capacity is enforced here. Free at MVP. */
export async function joinGroup(input: z.infer<typeof joinSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = joinSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) return { ok: false as const, error: "no_profile" as const };

  const group = await db.query.therapyGroups.findFirst({
    where: and(eq(therapyGroups.id, parsed.data.groupId), eq(therapyGroups.isOpen, true)),
  });
  if (!group) return { ok: false as const, error: "invalid" as const };

  const [{ members }] = await db
    .select({ members: count() })
    .from(groupMemberships)
    .where(eq(groupMemberships.groupId, group.id));
  if (members >= group.capacity) return { ok: false as const, error: "full" as const };

  await db
    .insert(groupMemberships)
    .values({ groupId: group.id, clientId: client.id })
    .onConflictDoNothing();

  revalidatePath("/groups");
  revalidatePath(`/groups/${group.id}`);
  return { ok: true as const };
}

export async function leaveGroup(input: z.infer<typeof joinSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = joinSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) return { ok: false as const, error: "no_profile" as const };

  await db
    .delete(groupMemberships)
    .where(
      and(
        eq(groupMemberships.groupId, parsed.data.groupId),
        eq(groupMemberships.clientId, client.id)
      )
    );

  revalidatePath("/groups");
  revalidatePath(`/groups/${parsed.data.groupId}`);
  return { ok: true as const };
}
