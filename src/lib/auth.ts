import { betterAuth } from "better-auth";
import { drizzleAdapter } from "better-auth/adapters/drizzle";
import { nextCookies } from "better-auth/next-js";
import { twoFactor } from "better-auth/plugins";
import { db } from "@/db";
import * as schema from "@/db/schema";

// On Vercel, BETTER_AUTH_URL is often unset — fall back to the deployment URL
// so the origin check matches where the app is actually served.
const baseURL =
  process.env.BETTER_AUTH_URL ??
  (process.env.VERCEL_URL ? `https://${process.env.VERCEL_URL}` : undefined);

export const auth = betterAuth({
  appName: "Roshan Mind",
  baseURL,
  trustedOrigins: [
    "http://localhost:3000",
    "http://127.0.0.1:3000",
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
