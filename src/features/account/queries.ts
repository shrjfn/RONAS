import "server-only";
import { cache } from "react";
import { eq } from "drizzle-orm";
import { headers } from "next/headers";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { user } from "@/db/schema";
import { getClientProfile, getTherapistProfile } from "@/features/onboarding/queries";
import type { clientProfiles, therapistProfiles } from "@/db/schema";

type SessionUser = (typeof auth.$Infer.Session)["user"];

export type AccountContext =
  | { user: SessionUser; role: "client"; profile: typeof clientProfiles.$inferSelect }
  | { user: SessionUser; role: "therapist"; profile: typeof therapistProfiles.$inferSelect }
  /** signed in, but the intake/practice profile row doesn't exist yet */
  | { user: SessionUser; role: "onboarding"; profile: null };

/**
 * Who is looking at the dashboard, and their profile row. Memoized per request
 * so the shell layout and the page it wraps resolve the session once between
 * them instead of hitting the session store twice.
 */
export const getAccountContext = cache(async (): Promise<AccountContext | null> => {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) return null;

  if (session.user.role === "therapist") {
    const profile = await getTherapistProfile(session.user.id);
    return profile
      ? { user: session.user, role: "therapist", profile }
      : { user: session.user, role: "onboarding", profile: null };
  }

  const profile = await getClientProfile(session.user.id);
  return profile
    ? { user: session.user, role: "client", profile }
    : { user: session.user, role: "onboarding", profile: null };
});

/**
 * Account fields the session object doesn't carry (phone is stored on the user
 * row but isn't a Better Auth additional field).
 */
export const getAccountDetails = cache(async (userId: string) => {
  const rows = await db
    .select({
      name: user.name,
      email: user.email,
      emailVerified: user.emailVerified,
      phone: user.phone,
      image: user.image,
      twoFactorEnabled: user.twoFactorEnabled,
      createdAt: user.createdAt,
    })
    .from(user)
    .where(eq(user.id, userId))
    .limit(1);
  return rows[0] ?? null;
});
