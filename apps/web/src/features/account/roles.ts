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
