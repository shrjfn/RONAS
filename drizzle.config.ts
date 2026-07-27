import { defineConfig } from "drizzle-kit";

// Next.js loads `.env.local` automatically; drizzle-kit does not. Without this
// a bare `pnpm db:push` silently falls through to the local SQLite file even
// when Turso credentials are configured, so the app and the CLI end up talking
// to different databases and the remote schema drifts.
try {
  process.loadEnvFile(".env.local");
} catch {
  // No .env.local — the local SQLite branch below is the intended target.
}

export default defineConfig(
  process.env.TURSO_DATABASE_URL
    ? {
        schema: "./src/db/schema.ts",
        out: "./drizzle",
        dialect: "turso",
        dbCredentials: {
          url: process.env.TURSO_DATABASE_URL,
          authToken: process.env.TURSO_AUTH_TOKEN,
        },
      }
    : {
        schema: "./src/db/schema.ts",
        out: "./drizzle",
        dialect: "sqlite",
        dbCredentials: {
          url: `file:${process.env.DATABASE_PATH ?? "roshan.db"}`,
        },
      }
);
