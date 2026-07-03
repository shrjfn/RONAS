import "server-only";
import { and, asc, count, desc, eq, gte } from "drizzle-orm";
import { db } from "@/db";
import {
  groupMemberships,
  groupSessions,
  therapyGroups,
  therapistProfiles,
  user,
} from "@/db/schema";

export type GroupListItem = {
  id: string;
  track: string;
  title: string;
  titleFa: string | null;
  description: string | null;
  descriptionFa: string | null;
  capacity: number;
  priceCents: number;
  currency: string;
  curriculum: { title: string; titleFa: string | null }[];
  memberCount: number;
  facilitatorName: string;
  facilitatorNameFa: string | null;
  isMember: boolean;
  nextSessionAt: Date | null;
};

/** Open groups with membership counts, flagged for the viewing client. */
export async function listOpenGroups(clientId: string | null): Promise<GroupListItem[]> {
  const groups = await db
    .select({
      group: therapyGroups,
      facilitatorName: user.name,
      facilitatorNameFa: therapistProfiles.nameFa,
    })
    .from(therapyGroups)
    .innerJoin(therapistProfiles, eq(therapistProfiles.id, therapyGroups.facilitatorId))
    .innerJoin(user, eq(user.id, therapistProfiles.userId))
    .where(eq(therapyGroups.isOpen, true))
    .orderBy(desc(therapyGroups.createdAt));

  return Promise.all(
    groups.map(async ({ group, facilitatorName, facilitatorNameFa }) => {
      const [{ memberCount }] = await db
        .select({ memberCount: count() })
        .from(groupMemberships)
        .where(eq(groupMemberships.groupId, group.id));
      const isMember = clientId
        ? Boolean(
            await db.query.groupMemberships.findFirst({
              where: and(
                eq(groupMemberships.groupId, group.id),
                eq(groupMemberships.clientId, clientId),
                eq(groupMemberships.status, "active")
              ),
            })
          )
        : false;
      const next = await db.query.groupSessions.findFirst({
        where: and(
          eq(groupSessions.groupId, group.id),
          eq(groupSessions.status, "scheduled"),
          gte(groupSessions.startsAt, new Date())
        ),
        orderBy: [asc(groupSessions.startsAt)],
      });
      return {
        id: group.id,
        track: group.track,
        title: group.title,
        titleFa: group.titleFa,
        description: group.description,
        descriptionFa: group.descriptionFa,
        capacity: group.capacity,
        priceCents: group.priceCents,
        currency: group.currency,
        curriculum: group.curriculum,
        memberCount,
        facilitatorName,
        facilitatorNameFa,
        isMember,
        nextSessionAt: next?.startsAt ?? null,
      };
    })
  );
}

export async function getGroup(groupId: string) {
  return db.query.therapyGroups.findFirst({ where: eq(therapyGroups.id, groupId) });
}

export async function getUpcomingGroupSessions(groupId: string, now = new Date()) {
  return db.query.groupSessions.findMany({
    where: and(
      eq(groupSessions.groupId, groupId),
      eq(groupSessions.status, "scheduled"),
      gte(groupSessions.startsAt, new Date(now.getTime() - 60 * 60 * 1000))
    ),
    orderBy: [asc(groupSessions.startsAt)],
  });
}

/** Active members only — pending (unpaid) enrollments don't grant access. */
export async function isGroupMember(groupId: string, clientId: string) {
  const row = await db.query.groupMemberships.findFirst({
    where: and(
      eq(groupMemberships.groupId, groupId),
      eq(groupMemberships.clientId, clientId),
      eq(groupMemberships.status, "active")
    ),
  });
  return Boolean(row);
}

export async function getGroupsFacilitatedBy(therapistId: string) {
  return db.query.therapyGroups.findMany({
    where: eq(therapyGroups.facilitatorId, therapistId),
    orderBy: [desc(therapyGroups.createdAt)],
  });
}

export async function getGroupSessionById(sessionId: string) {
  return db.query.groupSessions.findFirst({ where: eq(groupSessions.id, sessionId) });
}
