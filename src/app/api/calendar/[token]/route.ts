import { NextResponse } from "next/server";
import { eq } from "drizzle-orm";
import { db } from "@/db";
import { user } from "@/db/schema";
import { buildIcsFeed, getFeedBookings } from "@/features/booking/calendar";

/**
 * Personal ICS calendar feed, addressed by an opaque per-user token
 * (capability URL — the standard model for calendar subscriptions).
 * Contains times only; no names or health context.
 */
export async function GET(_req: Request, ctx: { params: Promise<{ token: string }> }) {
  const { token } = await ctx.params;
  if (!token || token.length < 32) return new NextResponse(null, { status: 404 });

  const owner = await db.query.user.findFirst({ where: eq(user.calendarToken, token) });
  if (!owner) return new NextResponse(null, { status: 404 });

  const items = await getFeedBookings(owner.id, owner.role);
  return new NextResponse(buildIcsFeed(items), {
    headers: {
      "Content-Type": "text/calendar; charset=utf-8",
      "Content-Disposition": 'attachment; filename="roshan-mind.ics"',
      "Cache-Control": "private, max-age=300",
    },
  });
}
