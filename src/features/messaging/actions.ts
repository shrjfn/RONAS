"use server";

import { z } from "zod";
import { eq } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { clientProfiles, messages, messageThreads } from "@/db/schema";
import { encrypt } from "@/lib/crypto";
import { detectCrisisLanguage } from "./crisis";
import { getOrCreateThread } from "./queries";

const sendSchema = z.object({ body: z.string().trim().min(1).max(4000) });

/**
 * Client sends a supportive-guidance message to the care team (PRD 4.8).
 * Crisis detection runs on every client message; a flag surfaces emergency
 * resources in the UI but never blocks sending.
 */
export async function sendClientMessage(input: z.infer<typeof sendSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = sendSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) return { ok: false as const, error: "no_profile" as const };

  const thread = await getOrCreateThread(client.id);
  const crisisFlagged = await detectCrisisLanguage(parsed.data.body);

  await db.insert(messages).values({
    threadId: thread.id,
    senderRole: "client",
    senderUserId: session.user.id,
    bodyEncrypted: encrypt(parsed.data.body),
    crisisFlagged,
  });
  await db
    .update(messageThreads)
    .set({ lastMessageAt: new Date() })
    .where(eq(messageThreads.id, thread.id));

  revalidatePath("/messages");
  return { ok: true as const, crisisFlagged };
}

const replySchema = z.object({
  threadId: z.string().uuid(),
  body: z.string().trim().min(1).max(4000),
});

/** Care-team (admin) reply into a client thread. */
export async function sendCareTeamReply(input: z.infer<typeof replySchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "admin") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = replySchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const thread = await db.query.messageThreads.findFirst({
    where: eq(messageThreads.id, parsed.data.threadId),
  });
  if (!thread) return { ok: false as const, error: "invalid" as const };

  await db.insert(messages).values({
    threadId: thread.id,
    senderRole: "care_team",
    senderUserId: session.user.id,
    bodyEncrypted: encrypt(parsed.data.body),
  });
  await db
    .update(messageThreads)
    .set({ lastMessageAt: new Date() })
    .where(eq(messageThreads.id, thread.id));

  revalidatePath("/messages");
  revalidatePath(`/messages/${thread.id}`);
  return { ok: true as const };
}
