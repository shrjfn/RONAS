"use server";

import { z } from "zod";
import { and, eq, gte, count } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { bookings, clientProfiles, clientReports } from "@/db/schema";
import { encrypt } from "@/lib/crypto";
import { sendEmail } from "@/lib/notifications";
import { detectCrisisLanguage } from "@/features/messaging/crisis";
import { MAX_REPORTS_PER_DAY, REPORT_CATEGORIES } from "./constants";

const DAY_MS = 24 * 60 * 60 * 1000;

const reportSchema = z.object({
  category: z.enum(REPORT_CATEGORIES),
  subject: z.string().trim().min(3).max(120),
  body: z.string().trim().min(10).max(4000),
  // optional session the report is about; must belong to the reporter
  bookingId: z.string().uuid().optional(),
});

export type ReportInput = z.infer<typeof reportSchema>;

/**
 * A client files a report. The subject and body are client free-text, so they
 * are crisis-screened (fail open — a flag only ever adds the emergency-resources
 * banner, it never blocks the submission) and stored encrypted. Nothing the
 * client wrote is logged or put in the care-team notification.
 */
export async function submitReport(input: ReportInput) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = reportSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) return { ok: false as const, error: "no_profile" as const };

  const [{ value: recent }] = await db
    .select({ value: count() })
    .from(clientReports)
    .where(
      and(
        eq(clientReports.clientId, client.id),
        gte(clientReports.createdAt, new Date(Date.now() - DAY_MS))
      )
    );
  if (recent >= MAX_REPORTS_PER_DAY) {
    return { ok: false as const, error: "too_many" as const };
  }

  // A booking id from someone else's record is dropped rather than rejected —
  // the report itself is still worth filing.
  let bookingId: string | null = null;
  if (parsed.data.bookingId) {
    const owned = await db.query.bookings.findFirst({
      where: and(eq(bookings.id, parsed.data.bookingId), eq(bookings.clientId, client.id)),
      columns: { id: true },
    });
    bookingId = owned?.id ?? null;
  }

  const crisisFlagged = await detectCrisisLanguage(
    `${parsed.data.subject}\n${parsed.data.body}`
  );

  const [row] = await db
    .insert(clientReports)
    .values({
      clientId: client.id,
      category: parsed.data.category,
      bookingId,
      subjectEncrypted: encrypt(parsed.data.subject),
      bodyEncrypted: encrypt(parsed.data.body),
      crisisFlagged,
    })
    .returning({ id: clientReports.id });

  await notifyCareTeam({ reportId: row.id, category: parsed.data.category, crisisFlagged });

  revalidatePath("/dashboard/reports");
  return { ok: true as const, crisisFlagged };
}

/**
 * Tell the care team a report is waiting. Content-free by design (CLAUDE.md):
 * a reference, the category, and the crisis flag — never the client's words,
 * name, or email. Best-effort; a failed notification must not lose the report.
 */
async function notifyCareTeam(opts: {
  reportId: string;
  category: string;
  crisisFlagged: boolean;
}) {
  const to = process.env.SUPPORT_EMAIL;
  if (!to) return;
  try {
    await sendEmail({
      to,
      subject: `[RONAS] New client report (${opts.category})${opts.crisisFlagged ? " — crisis flag" : ""}`,
      text: `A client filed a report.\n\nReference: ${opts.reportId}\nCategory: ${opts.category}\nCrisis screen: ${opts.crisisFlagged ? "flagged" : "clear"}\n\nOpen the report in the admin tool to read it.`,
    });
  } catch {
    // Notification failures must not fail the submission. No details logged.
  }
}
