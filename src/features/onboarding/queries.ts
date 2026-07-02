import "server-only";
import { eq } from "drizzle-orm";
import { db } from "@/db";
import { clientProfiles, therapistProfiles } from "@/db/schema";

export async function getClientProfile(userId: string) {
  return db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, userId),
  });
}

export async function getTherapistProfile(userId: string) {
  return db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.userId, userId),
  });
}
