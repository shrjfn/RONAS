import type { SessionUser } from "./types";

type Role = SessionUser["role"];

/**
 * Presentation helpers only. The API decides what each role may do and
 * re-checks it on every call; these just pick which page to show.
 */

/** Admins and the super admin share the admin area. */
export function isStaff(role: Role | undefined): boolean {
  return role === "admin" || role === "super_admin";
}

/** The super admin is managed through the API environment, never in the UI. */
export function isProtected(role: Role | undefined): boolean {
  return role === "super_admin";
}

/**
 * Where a signed-in person lands. Sign-in is one form for everyone, so this is
 * the single place the role is read to pick a home: staff open the admin
 * cockpit, clients and therapists open their dashboard. A client or therapist
 * who has not finished their profile is sent on to it from the dashboard shell;
 * staff have no profile and are never sent to an onboarding screen.
 */
export function landingFor(role: Role | undefined): "/admin" | "/dashboard" {
  return isStaff(role) ? "/admin" : "/dashboard";
}
