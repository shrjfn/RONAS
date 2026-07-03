"use server";

import { z } from "zod";
import { eq } from "drizzle-orm";
import { headers } from "next/headers";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { clientProfiles, therapistProfiles } from "@/db/schema";
import { encrypt } from "@/lib/crypto";
import { detectCrisisLanguage } from "@/features/messaging/crisis";
import { CONCERNS, DIALECTS, BUDGET_TIERS } from "./constants";

// Intake answers are sensitive health data: validated at the boundary,
// stored in the profile row, and never logged.

const clientIntakeSchema = z.object({
  concerns: z.array(z.enum(CONCERNS)).min(1).max(CONCERNS.length),
  preferredDialect: z.enum(DIALECTS),
  budgetTier: z.enum(BUDGET_TIERS),
  timezone: z.string().min(1).max(64),
  preferredLocale: z.enum(["fa", "en"]),
  // optional free-text — crisis-screened on save (PRD 5), encrypted at rest
  note: z.string().trim().max(2000).optional(),
});

export type ClientIntakeInput = z.infer<typeof clientIntakeSchema>;

export async function saveClientIntake(input: ClientIntakeInput) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }

  const parsed = clientIntakeSchema.safeParse(input);
  if (!parsed.success) {
    return { ok: false as const, error: "invalid" as const };
  }

  // Crisis screening on intake free-text (fail-open — flags on uncertainty
  // so the emergency resources are surfaced immediately).
  const note = parsed.data.note || null;
  const crisisFlagged = note ? await detectCrisisLanguage(note) : false;

  const values = {
    userId: session.user.id,
    concerns: parsed.data.concerns,
    preferredDialect: parsed.data.preferredDialect,
    budgetTier: parsed.data.budgetTier,
    timezone: parsed.data.timezone,
    preferredLocale: parsed.data.preferredLocale,
    intakeNoteEncrypted: note ? encrypt(note) : null,
    intakeCrisisFlagged: crisisFlagged,
    updatedAt: new Date(),
  };

  const existing = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (existing) {
    await db.update(clientProfiles).set(values).where(eq(clientProfiles.id, existing.id));
  } else {
    await db.insert(clientProfiles).values(values);
  }
  return { ok: true as const, crisisFlagged };
}

const therapistProfileSchema = z.object({
  headline: z.string().min(1).max(120),
  bio: z.string().min(1).max(2000),
  nameFa: z.string().max(120).optional(),
  headlineFa: z.string().max(120).optional(),
  bioFa: z.string().max(2000).optional(),
  specialties: z.array(z.enum(CONCERNS)).min(1),
  dialects: z.array(z.enum(DIALECTS)).min(1),
  licenseCountry: z.string().length(2),
  licenseRegion: z.string().max(64).optional(),
  licenseNumber: z.string().min(1).max(64),
  sessionPriceCents: z.number().int().min(1000).max(50000),
  timezone: z.string().min(1).max(64),
});

export type TherapistProfileInput = z.infer<typeof therapistProfileSchema>;

export async function saveTherapistProfile(input: TherapistProfileInput) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") {
    return { ok: false as const, error: "unauthorized" as const };
  }

  const parsed = therapistProfileSchema.safeParse(input);
  if (!parsed.success) {
    return { ok: false as const, error: "invalid" as const };
  }

  const values = {
    userId: session.user.id,
    headline: parsed.data.headline,
    bio: parsed.data.bio,
    nameFa: parsed.data.nameFa || null,
    headlineFa: parsed.data.headlineFa || null,
    bioFa: parsed.data.bioFa || null,
    specialties: parsed.data.specialties,
    dialects: parsed.data.dialects,
    licenseCountry: parsed.data.licenseCountry.toUpperCase(),
    licenseRegion: parsed.data.licenseRegion ?? null,
    licenseNumber: parsed.data.licenseNumber,
    sessionPriceCents: parsed.data.sessionPriceCents,
    currency: "USD",
    timezone: parsed.data.timezone,
    updatedAt: new Date(),
  };

  const existing = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.userId, session.user.id),
  });
  if (existing) {
    // Profile edits re-enter review from the first step; approval is never
    // self-service.
    await db
      .update(therapistProfiles)
      .set({
        ...values,
        vettingStatus: "pending",
        vettingCredentials: "pending",
        vettingCulturalReview: "pending",
        vettingTrialSessions: "pending",
      })
      .where(eq(therapistProfiles.id, existing.id));
  } else {
    await db.insert(therapistProfiles).values(values);
  }
  return { ok: true as const };
}
