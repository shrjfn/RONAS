import "server-only";
import { cache } from "react";
import { headers } from "next/headers";
import { apiFetch } from "@/lib/api";
import type {
  AccountContext,
  AccountDetails,
  ClientProfile,
  SessionUser,
  TherapistProfile,
} from "@/features/account/types";

/**
 * Server-component reads of who is signed in. Each is memoized per request, so
 * a layout and the page it wraps resolve the account once between them.
 */

type MeBody = {
  user: SessionUser;
  account: AccountDetails;
  contextRole: "client" | "therapist" | "onboarding" | "admin";
  profile: ClientProfile | TherapistProfile | null;
};

export const getSessionUser = cache(async (): Promise<SessionUser | null> => {
  const res = await apiFetch<{ user: SessionUser | null }>("/api/v1/auth/session");
  return res.ok ? res.user : null;
});

/** Who is looking, and their profile row. `null` when signed out. */
export const getAccountContext = cache(async (): Promise<AccountContext | null> => {
  const res = await apiFetch<MeBody>("/api/v1/me");
  if (!res.ok) return null;
  return {
    user: res.user,
    account: res.account,
    role: res.contextRole,
    profile: res.profile,
  } as AccountContext;
});

/**
 * The public origin the browser used (nginx on 127.0.0.1:8080, or the host
 * nginx in front of it). Calendar feed URLs point at it.
 */
export async function getPublicOrigin(): Promise<string> {
  const h = await headers();
  const host = h.get("x-forwarded-host") ?? h.get("host") ?? "localhost:3000";
  const proto = h.get("x-forwarded-proto") ?? (host.startsWith("localhost") || host.startsWith("127.") ? "http" : "https");
  return `${proto}://${host}`;
}
