"use server";

import { z } from "zod";
import { eq } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { getTranslations } from "next-intl/server";
import { clientProfiles, messages, messageThreads, user } from "@/db/schema";
import { encrypt } from "@/lib/crypto";
import { appUrl, renderEmail } from "@/lib/email";
import { sendEmail, sendSms } from "@/lib/notifications";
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

  await notifyClientOfReply(thread.clientId);

  revalidatePath("/messages");
  revalidatePath(`/messages/${thread.id}`);
  return { ok: true as const };
}

/**
 * Tell the client a care-team reply is waiting — email plus SMS when a phone
 * is on file. Content-free (CLAUDE.md: no health context in notification
 * bodies): just a localized nudge and a link. Best-effort, never throws.
 */
async function notifyClientOfReply(clientProfileId: string) {
  try {
    const row = await db
      .select({
        email: user.email,
        phone: user.phone,
        preferredLocale: clientProfiles.preferredLocale,
      })
      .from(clientProfiles)
      .innerJoin(user, eq(user.id, clientProfiles.userId))
      .where(eq(clientProfiles.id, clientProfileId))
      .then((r) => r[0]);
    if (!row) return;

    const t = await getTranslations({ locale: row.preferredLocale, namespace: "Messaging" });
    const link = appUrl(row.preferredLocale, "/messages");

    const email = renderEmail("new-message", {
      locale: row.preferredLocale,
      from: "care-team",
      messagesUrl: link,
    });
    await sendEmail({ to: row.email, subject: email.subject, text: email.text, html: email.html });
    if (row.phone) {
      await sendSms({ to: row.phone, body: `${t("replyNotificationBody")} ${link}` });
    }
  } catch {
    // Notification failures must not fail the reply. No details logged.
  }
}
