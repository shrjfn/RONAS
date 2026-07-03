import "server-only";
import { and, desc, eq, gte } from "drizzle-orm";
import { db } from "@/db";
import { clientProfiles, goals, moodEntries, user } from "@/db/schema";
import { decrypt } from "@/lib/crypto";
import { recordAccess } from "@/lib/audit";

export type MoodPoint = { id: string; score: number; note: string | null; createdAt: Date };
export type Goal = { id: string; title: string; status: "active" | "done"; createdAt: Date };

const TREND_DAYS = 30;

export async function getMoodEntries(clientId: string): Promise<MoodPoint[]> {
  const since = new Date(Date.now() - TREND_DAYS * 24 * 60 * 60 * 1000);
  const rows = await db.query.moodEntries.findMany({
    where: and(eq(moodEntries.clientId, clientId), gte(moodEntries.createdAt, since)),
    orderBy: [desc(moodEntries.createdAt)],
    limit: 100,
  });
  return rows.map((r) => ({
    id: r.id,
    score: r.score,
    note: r.noteEncrypted ? decrypt(r.noteEncrypted) : null,
    createdAt: r.createdAt,
  }));
}

export async function getGoals(clientId: string): Promise<Goal[]> {
  const rows = await db.query.goals.findMany({
    where: eq(goals.clientId, clientId),
    orderBy: [desc(goals.createdAt)],
  });
  return rows.map((r) => ({
    id: r.id,
    title: decrypt(r.titleEncrypted),
    status: r.status,
    createdAt: r.createdAt,
  }));
}

/**
 * Therapist view of a client's progress (PRD 4.6). Returns null unless the
 * client selected this therapist AND opted into sharing. Every successful
 * read is audit-logged. Notes/goal titles are shared as entered — the client
 * controls sharing with a single explicit toggle.
 */
export async function getSharedProgress(opts: {
  therapistId: string;
  therapistUserId: string;
  clientId: string;
}) {
  const client = await db
    .select({ profile: clientProfiles, name: user.name })
    .from(clientProfiles)
    .innerJoin(user, eq(clientProfiles.userId, user.id))
    .where(eq(clientProfiles.id, opts.clientId))
    .then((r) => r[0]);

  if (
    !client ||
    client.profile.selectedTherapistId !== opts.therapistId ||
    !client.profile.shareProgressWithTherapist
  ) {
    return null;
  }

  await recordAccess({
    actorUserId: opts.therapistUserId,
    action: "progress.view",
    subjectClientId: opts.clientId,
  });

  return {
    clientName: client.name,
    moods: await getMoodEntries(opts.clientId),
    goals: await getGoals(opts.clientId),
  };
}

/** Clients of a therapist (accepted match), for the therapist's client list. */
export async function getTherapistClients(therapistId: string) {
  return db
    .select({
      clientId: clientProfiles.id,
      name: user.name,
      sharing: clientProfiles.shareProgressWithTherapist,
    })
    .from(clientProfiles)
    .innerJoin(user, eq(clientProfiles.userId, user.id))
    .where(eq(clientProfiles.selectedTherapistId, therapistId));
}
