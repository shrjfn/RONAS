import { NextResponse } from "next/server";
import { cookies, headers } from "next/headers";
import { auth } from "@/lib/auth";
import { connectCalendar } from "@/lib/calendar-sync";

/** OAuth callback: validate state, exchange the code, store the connection. */
export async function GET(req: Request, ctx: { params: Promise<{ provider: string }> }) {
  const { provider } = await ctx.params;
  const origin = process.env.BETTER_AUTH_URL ?? "http://localhost:3000";
  const dashboard = new URL("/dashboard", origin);

  if (provider !== "google" && provider !== "outlook") {
    return NextResponse.json({ error: "unknown provider" }, { status: 404 });
  }
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) return NextResponse.redirect(new URL("/sign-in", origin));

  const url = new URL(req.url);
  const code = url.searchParams.get("code");
  const state = url.searchParams.get("state");
  const jar = await cookies();
  const expected = jar.get(`calsync_state_${provider}`)?.value;
  jar.delete(`calsync_state_${provider}`);

  if (!code || !state || !expected || state !== expected) {
    dashboard.searchParams.set("calendar", "error");
    return NextResponse.redirect(dashboard);
  }

  const ok = await connectCalendar({ userId: session.user.id, provider, code });
  dashboard.searchParams.set("calendar", ok ? "connected" : "error");
  return NextResponse.redirect(dashboard);
}
