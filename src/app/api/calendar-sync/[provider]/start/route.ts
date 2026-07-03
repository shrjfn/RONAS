import { NextResponse } from "next/server";
import { cookies, headers } from "next/headers";
import { auth } from "@/lib/auth";
import { buildAuthUrl, isProviderConfigured } from "@/lib/calendar-sync";

/** Kick off the OAuth consent flow for Google/Outlook calendar sync. */
export async function GET(_req: Request, ctx: { params: Promise<{ provider: string }> }) {
  const { provider } = await ctx.params;
  if (provider !== "google" && provider !== "outlook") {
    return NextResponse.json({ error: "unknown provider" }, { status: 404 });
  }
  if (!isProviderConfigured(provider)) {
    return NextResponse.json({ error: "not configured" }, { status: 503 });
  }
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) {
    return NextResponse.redirect(new URL("/sign-in", process.env.BETTER_AUTH_URL ?? "http://localhost:3000"));
  }

  const state = crypto.randomUUID();
  (await cookies()).set(`calsync_state_${provider}`, state, {
    httpOnly: true,
    sameSite: "lax",
    maxAge: 600,
    path: "/",
  });
  return NextResponse.redirect(buildAuthUrl(provider, state));
}
