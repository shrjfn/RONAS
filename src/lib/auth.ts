import { betterAuth } from "better-auth";
import { drizzleAdapter } from "better-auth/adapters/drizzle";
import { nextCookies } from "better-auth/next-js";
import { twoFactor } from "better-auth/plugins";
import { db } from "@/db";
import * as schema from "@/db/schema";

const isDev = process.env.NODE_ENV !== "production";

// In dev, `next dev` falls back to another port when 3000 is busy, so a pinned
// BETTER_AUTH_URL would no longer match where the app is served — let Better
// Auth infer the base URL from the request instead. On Vercel, BETTER_AUTH_URL
// is often unset, so fall back to the deployment URL.
const baseURL = isDev
  ? undefined
  : (process.env.BETTER_AUTH_URL ??
    (process.env.VERCEL_URL ? `https://${process.env.VERCEL_URL}` : undefined));

export const auth = betterAuth({
  appName: "RONAS",
  baseURL,
  trustedOrigins: [
    // Any local dev port — `next dev` shifts ports when 3000 is occupied.
    ...(isDev ? ["http://localhost:*", "http://127.0.0.1:*"] : []),
    "https://*.vercel.app", // preview deployments
  ],
  database: drizzleAdapter(db, {
    provider: "sqlite",
    schema: {
      user: schema.user,
      session: schema.session,
      account: schema.account,
      verification: schema.verification,
      twoFactor: schema.twoFactor,
    },
  }),
  emailAndPassword: {
    enabled: true,
    minPasswordLength: 8,
  },
  user: {
    additionalFields: {
      role: {
        type: "string",
        defaultValue: "client",
        input: true, // set at sign-up (client vs therapist); admin is assigned manually
      },
    },
  },
  databaseHooks: {
    user: {
      create: {
        // Sign-up may only choose client or therapist; admin is assigned
        // manually in the database. Anything else is coerced to client.
        before: async (u) => {
          const role = (u as { role?: string }).role;
          return {
            data: { ...u, role: role === "therapist" ? "therapist" : "client" },
          };
        },
      },
    },
  },
  session: {
    expiresIn: 60 * 60 * 24 * 7, // 7 days
    updateAge: 60 * 60 * 24,
  },
  // TOTP 2FA — mandatory for therapist accounts (CLAUDE.md); enforced by
  // redirecting therapists without it to /security before dashboard use.
  plugins: [twoFactor(), nextCookies()],
});

export type Session = typeof auth.$Infer.Session;
