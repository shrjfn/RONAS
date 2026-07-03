import { createClient } from "@libsql/client";
import { drizzle } from "drizzle-orm/libsql";
import * as schema from "./schema";

// Production: Turso (TURSO_DATABASE_URL + TURSO_AUTH_TOKEN).
// Development: local SQLite file via the same libsql driver.
const client = createClient(
  process.env.TURSO_DATABASE_URL
    ? {
        url: process.env.TURSO_DATABASE_URL,
        authToken: process.env.TURSO_AUTH_TOKEN,
      }
    : { url: `file:${process.env.DATABASE_PATH ?? "roshan.db"}` }
);

export const db = drizzle(client, { schema });
