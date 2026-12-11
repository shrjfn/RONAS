import "server-only";
import { apiFetch } from "@/lib/api";
import { getPublicOrigin } from "@/lib/session";

export type CalendarProvider = "google" | "outlook";

/**
 * What the dashboard and settings pages show about calendars: whether the
 * private ICS feed is on (its address is shown only once, when made), the
 * origin it lives at, and which providers can be connected or already are.
 */
export async function loadCalendarPanel(): Promise<{
  feedActive: boolean;
  origin: string;
  available: CalendarProvider[];
  connected: CalendarProvider[];
}> {
  const [token, connections, origin] = await Promise.all([
    apiFetch<{ active: boolean }>("/api/v1/calendar/feed-token"),
    apiFetch<{ available: CalendarProvider[]; connected: CalendarProvider[] }>(
      "/api/v1/calendar/connections"
    ),
    getPublicOrigin(),
  ]);
  return {
    feedActive: token.ok && token.active,
    origin,
    available: connections.ok ? connections.available : [],
    connected: connections.ok ? connections.connected : [],
  };
}
