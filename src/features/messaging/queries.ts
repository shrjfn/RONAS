import "server-only";
import { and, asc, desc, eq, isNull } from "drizzle-orm";
import { db } from "@/db";
import { clientProfiles, messages, messageThreads, user } from "@/db/schema";
import { decrypt } from "@/lib/crypto";
import { recordAccess } from "@/lib/audit";

export type ThreadMessage = {
  id: string;
  senderRole: "client" | "care_team";
  body: string;
  crisisFlagged: boolean;
  createdAt: Date;
};

export async function getOrCreateThread(clientId: string) {
  const existing = await db.query.messageThreads.findFirst({
    where: eq(messageThreads.clientId, clientId),
  });
  if (existing) return existing;
  const [created] = await db.insert(messageThreads).values({ clientId }).returning();
  return created;
}

export async function getThreadMessages(threadId: string): Promise<ThreadMessage[]> {
  const rows = await db.query.messages.findMany({
    where: eq(messages.threadId, threadId),
    orderBy: [asc(messages.createdAt)],
    limit: 200,
  });
  return rows.map((r) => ({
    id: r.id,
    senderRole: r.senderRole,
    body: decrypt(r.bodyEncrypted),
    crisisFlagged: r.crisisFlagged,
    createdAt: r.createdAt,
  }));
}

/**
 * Care-team (admin) read of a client thread — audit-logged, and unread
 * client messages are marked read.
 */
export async function readThreadAsCareTeam(threadId: string, actorUserId: string) {
  const thread = await db.query.messageThreads.findFirst({
    where: eq(messageThreads.id, threadId),
  });
  if (!thread) return null;

  await recordAccess({
    actorUserId,
    action: "messages.read",
    subjectClientId: thread.clientId,
  });
  await db
    .update(messages)
    .set({ readAt: new Date() })
    .where(
      and(eq(messages.threadId, threadId), eq(messages.senderRole, "client"), isNull(messages.readAt))
    );

  const client = await db
    .select({ name: user.name })
    .from(clientProfiles)
    .innerJoin(user, eq(user.id, clientProfiles.userId))
    .where(eq(clientProfiles.id, thread.clientId))
    .then((r) => r[0]);

  return {
    thread,
    clientName: client?.name ?? "",
    messages: await getThreadMessages(threadId),
  };
}

/** Care-team inbox: all threads, most recently active first. No content. */
export async function listThreadsForCareTeam() {
  return db
    .select({
      id: messageThreads.id,
      lastMessageAt: messageThreads.lastMessageAt,
      clientName: user.name,
    })
    .from(messageThreads)
    .innerJoin(clientProfiles, eq(clientProfiles.id, messageThreads.clientId))
    .innerJoin(user, eq(user.id, clientProfiles.userId))
    .orderBy(desc(messageThreads.lastMessageAt));
}
