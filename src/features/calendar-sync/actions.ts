"use server";

import { z } from "zod";
import { and, eq } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { calendarConnections } from "@/db/schema";

const disconnectSchema = z.object({ provider: z.enum(["google", "outlook"]) });

/** Drop a calendar connection (tokens deleted; synced event rows cascade). */
export async function disconnectCalendar(input: z.infer<typeof disconnectSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) return { ok: false as const, error: "unauthorized" as const };
  const parsed = disconnectSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  await db
    .delete(calendarConnections)
    .where(
      and(
        eq(calendarConnections.userId, session.user.id),
        eq(calendarConnections.provider, parsed.data.provider)
      )
    );
  revalidatePath("/dashboard");
  return { ok: true as const };
}
