"use client";

import { useCallback } from "react";
import { apiFetch } from "@/lib/api";
import { useLoader } from "@/lib/use-loader";

const NONE: string[] = [];

/**
 * The signed-in staff member's permission keys, from the same check the API
 * gates use. `canOverride` is true only for the super admin, whose grant
 * carries the `override` key; the API checks it again on every override.
 */
export function useAdminGrant() {
  const load = useCallback(async () => {
    const res = await apiFetch<{ permissions: string[] }>("/api/v1/admin/me/permissions");
    return res.ok ? (res.permissions ?? NONE) : NONE;
  }, []);
  const { data, loading } = useLoader(load, NONE);
  return { permissions: data, loading, canOverride: data.includes("override") };
}
