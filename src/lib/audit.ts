import "server-only";
import { db } from "@/db";
import { auditLogs } from "@/db/schema";

/**
 * Record that someone other than the client accessed the client's records
 * (CLAUDE.md: access to client-therapist content requires an audit entry).
 * Refs only — never content.
 */
export async function recordAccess(opts: {
  actorUserId: string;
  action: "progress.view" | "messages.read";
  subjectClientId: string;
}) {
  await db.insert(auditLogs).values(opts);
}
