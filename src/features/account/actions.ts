"use server";

import { z } from "zod";
import { eq } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { clientProfiles, user } from "@/db/schema";
import { BUDGET_TIERS, CONCERNS, DIALECTS } from "@/features/onboarding/constants";

/*
  Client account self-service. Everything here is the client editing their own
  record: the session decides who that is, the client never names an id.

  Concerns and budget tier are intake answers — sensitive health data. They are
  validated against the fixed vocabularies and never logged.
*/

/** E.164, the only shape Twilio will accept for reminders. */
const E164 = /^\+[1-9]\d{7,14}$/;

const timezoneField = z
  .string()
  .min(1)
  .max(64)
  // Reject anything the platform can't resolve — session times are rendered in
  // this zone, so a bad value would show the client the wrong hour.
  .refine((tz) => {
    try {
      new Intl.DateTimeFormat("en-US", { timeZone: tz });
      return true;
    } catch {
      return false;
    }
  }, "unknown timezone");

const profileSchema = z.object({
  name: z.string().trim().min(1).max(80),
  // empty string clears the number; SMS reminders then stop
  phone: z
    .string()
    .trim()
    .max(20)
    .refine((v) => v === "" || E164.test(v), "invalid phone")
    .optional()
    .default(""),
  concerns: z.array(z.enum(CONCERNS)).min(1).max(CONCERNS.length),
  preferredDialect: z.enum(DIALECTS),
  budgetTier: z.enum(BUDGET_TIERS),
});

export type ClientProfileInput = z.input<typeof profileSchema>;

/**
 * Update the client's own profile. The budget tier is self-attested and takes
 * effect on the next charge — an existing Stripe subscription keeps its agreed
 * price until the client changes plan, which is why the UI says so.
 */
export async function updateClientProfile(input: ClientProfileInput) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = profileSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const profile = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!profile) return { ok: false as const, error: "no_profile" as const };

  await db
    .update(user)
    .set({
      name: parsed.data.name,
      phone: parsed.data.phone === "" ? null : parsed.data.phone,
      updatedAt: new Date(),
    })
    .where(eq(user.id, session.user.id));

  await db
    .update(clientProfiles)
    .set({
      concerns: parsed.data.concerns,
      preferredDialect: parsed.data.preferredDialect,
      budgetTier: parsed.data.budgetTier,
      updatedAt: new Date(),
    })
    .where(eq(clientProfiles.id, profile.id));

  revalidatePath("/dashboard");
  revalidatePath("/dashboard/profile");
  return { ok: true as const };
}

const preferencesSchema = z.object({
  timezone: timezoneField,
  preferredLocale: z.enum(["fa", "en"]),
  shareProgressWithTherapist: z.boolean(),
});

export type ClientPreferencesInput = z.infer<typeof preferencesSchema>;

/**
 * Display and privacy preferences. The timezone is the zone every session time
 * is rendered in; changing it never moves a booking — the agreed UTC instant is
 * what was booked, only its presentation follows the client.
 */
export async function updateClientPreferences(input: ClientPreferencesInput) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = preferencesSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const profile = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!profile) return { ok: false as const, error: "no_profile" as const };

  await db
    .update(clientProfiles)
    .set({
      timezone: parsed.data.timezone,
      preferredLocale: parsed.data.preferredLocale,
      shareProgressWithTherapist: parsed.data.shareProgressWithTherapist,
      updatedAt: new Date(),
    })
    .where(eq(clientProfiles.id, profile.id));

  revalidatePath("/dashboard");
  revalidatePath("/dashboard/settings");
  revalidatePath("/progress");
  return { ok: true as const };
}
