/**
 * TEMPORARY — pre-release only. While `ADMIN_AUTH_DISABLED` is true, the
 * admin panel and its server actions (vetting, gift codes) skip the
 * signed-in-admin check so the panel can be reviewed without an account.
 * Flip it to false at release to restore every guard at once.
 *
 * The care-team inbox (/messages) stays behind auth regardless — it holds
 * client message content, which is never exposed unauthenticated.
 */
export const ADMIN_AUTH_DISABLED = true;

type SessionLike = { user: { role: string } } | null | undefined;

export function hasAdminAccess(session: SessionLike): boolean {
  if (ADMIN_AUTH_DISABLED) return true;
  return !!session && session.user.role === "admin";
}
