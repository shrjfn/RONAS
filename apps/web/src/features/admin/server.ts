import "server-only";
import { cache } from "react";
import { apiFetch } from "@/lib/api";
import type { AdminOverview } from "./types";

/**
 * The cockpit's numbers, memoized per request so the shell (sidebar badges)
 * and the overview page share one call. `null` when the API could not answer —
 * callers show a calm error state, never a raw failure.
 */
export const getAdminOverview = cache(async (): Promise<AdminOverview | null> => {
  const res = await apiFetch<AdminOverview>("/api/v1/admin/overview");
  if (!res.ok) return null;
  const { accounts, therapists, bookings, care, billing } = res;
  return { accounts, therapists, bookings, care, billing };
});
