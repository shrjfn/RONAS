import "server-only";
import { desc, eq } from "drizzle-orm";
import { db } from "@/db";
import { clientReports } from "@/db/schema";
import { decrypt } from "@/lib/crypto";
import type { ReportCategory, ReportStatus } from "./constants";

export type ClientReport = {
  id: string;
  category: ReportCategory;
  subject: string;
  body: string;
  status: ReportStatus;
  crisisFlagged: boolean;
  createdAt: Date;
};

/**
 * The client's own reports, decrypted for display back to their author. Callers
 * must already have established that `clientId` is the viewer's own profile —
 * this is the only read path that returns report text without an audit entry.
 */
export async function getClientReports(clientId: string): Promise<ClientReport[]> {
  const rows = await db
    .select({
      id: clientReports.id,
      category: clientReports.category,
      subjectEncrypted: clientReports.subjectEncrypted,
      bodyEncrypted: clientReports.bodyEncrypted,
      status: clientReports.status,
      crisisFlagged: clientReports.crisisFlagged,
      createdAt: clientReports.createdAt,
    })
    .from(clientReports)
    .where(eq(clientReports.clientId, clientId))
    .orderBy(desc(clientReports.createdAt));

  return rows.map((r) => ({
    id: r.id,
    category: r.category,
    subject: decrypt(r.subjectEncrypted),
    body: decrypt(r.bodyEncrypted),
    status: r.status,
    crisisFlagged: r.crisisFlagged,
    createdAt: r.createdAt,
  }));
}
