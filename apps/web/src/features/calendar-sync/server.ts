import "server-only";
import { apiFetch } from "@/lib/api";
import { getPublicOrigin } from "@/lib/session";

export type CalendarProvider = "google" | "outlook";

/**
 * What the dashboard and settings pages show about calendars: the private ICS
 * feed address and which providers can be connected or already are.
 */
export async function loadCalendarPanel(): Promise<{
  feedUrl: string | null;
  available: CalendarProvider[];
  connected: CalendarProvider[];
}> {
  const [token, connections, origin] = await Promise.all([
    apiFetch<{ token: string }>("/api/v1/calendar/feed-token", { method: "POST" }),
    apiFetch<{ available: CalendarProvider[]; connected: CalendarProvider[] }>(
      "/api/v1/calendar/connections"
    ),
    getPublicOrigin(),
  ]);
  return {
    feedUrl: token.ok ? `${origin}/api/calendar/${token.token}` : null,
    available: connections.ok ? connections.available : [],
    connected: connections.ok ? connections.connected : [],
  };
}
