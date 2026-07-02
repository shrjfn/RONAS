"use server";

import { z } from "zod";
import { and, eq } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { clientProfiles, therapistProfiles } from "@/db/schema";

const selectSchema = z.object({ therapistId: z.string().uuid() });

export async function selectTherapist(input: z.infer<typeof selectSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = selectSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  // The selection must be an approved therapist — never trust client input.
  const therapist = await db.query.therapistProfiles.findFirst({
    where: and(
      eq(therapistProfiles.id, parsed.data.therapistId),
      eq(therapistProfiles.vettingStatus, "approved")
    ),
  });
  if (!therapist) return { ok: false as const, error: "invalid" as const };

  await db
    .update(clientProfiles)
    .set({ selectedTherapistId: therapist.id, updatedAt: new Date() })
    .where(eq(clientProfiles.userId, session.user.id));

  revalidatePath("/matches");
  revalidatePath("/dashboard");
  return { ok: true as const };
}

// Rematch is one click and penalty-free: clear the selection and browse again.
export async function clearSelectedTherapist() {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  await db
    .update(clientProfiles)
    .set({ selectedTherapistId: null, updatedAt: new Date() })
    .where(eq(clientProfiles.userId, session.user.id));

  revalidatePath("/matches");
  revalidatePath("/dashboard");
  return { ok: true as const };
}
