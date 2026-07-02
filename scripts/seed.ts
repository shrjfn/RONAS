/**
 * Dev seed: a handful of approved therapists so matching has candidates.
 * Run with: pnpm db:seed  (idempotent — skips emails that already exist)
 */
import { eq } from "drizzle-orm";
import { db } from "../src/db";
import { user, therapistProfiles, availability } from "../src/db/schema";

const THERAPISTS = [
  {
    name: "Dr. Leila Farahani",
    email: "leila.farahani@example.com",
    headline: "Anxiety & migration-adjustment specialist",
    bio: "Fifteen years supporting Iranians abroad through anxiety, homesickness, and the quiet grief of living between two homes. Warm, practical, CBT-informed.",
    specialties: ["anxiety", "migration", "stress"],
    dialects: ["farsi", "english"],
    licenseCountry: "DE",
    licenseRegion: "Berlin",
    sessionPriceCents: 5500,
    timezone: "Europe/Berlin",
  },
  {
    name: "Dr. Arman Rezaei",
    email: "arman.rezaei@example.com",
    headline: "Relationships, family, and couples work",
    bio: "I work with couples and families navigating intergenerational expectations, marriage across cultures, and communication that heals rather than wounds.",
    specialties: ["relationships", "family", "identity"],
    dialects: ["farsi", "dari", "english"],
    licenseCountry: "GB",
    licenseRegion: "London",
    sessionPriceCents: 4800,
    timezone: "Europe/London",
  },
  {
    name: "Shirin Kaviani",
    email: "shirin.kaviani@example.com",
    headline: "Depression, grief, and finding light again",
    bio: "A gentle, depth-oriented space for sorrow that has no easy words — loss of loved ones, of homeland, of the person you once were.",
    specialties: ["depression", "grief", "identity"],
    dialects: ["farsi"],
    licenseCountry: "US",
    licenseRegion: "CA",
    sessionPriceCents: 3900,
    timezone: "America/Los_Angeles",
  },
  {
    name: "Dr. Nadia Hosseini",
    email: "nadia.hosseini@example.com",
    headline: "Stress, burnout, and high-achiever exhaustion",
    bio: "For professionals carrying two cultures' worth of expectations. Evidence-based tools for burnout, perfectionism, and sleep.",
    specialties: ["stress", "anxiety", "depression"],
    dialects: ["dari", "farsi", "english"],
    licenseCountry: "AE",
    licenseRegion: "Dubai",
    sessionPriceCents: 6000,
    timezone: "Asia/Dubai",
  },
] as const;

async function seed() {
  for (const t of THERAPISTS) {
    const existing = await db.query.user.findFirst({ where: eq(user.email, t.email) });
    if (existing) {
      console.log(`skip (exists): ${t.email}`);
      continue;
    }
    const userId = crypto.randomUUID();
    await db.insert(user).values({
      id: userId,
      name: t.name,
      email: t.email,
      emailVerified: true,
      role: "therapist",
    });
    await db.insert(therapistProfiles).values({
      userId,
      headline: t.headline,
      bio: t.bio,
      specialties: [...t.specialties],
      dialects: [...t.dialects],
      licenseCountry: t.licenseCountry,
      licenseRegion: t.licenseRegion,
      licenseNumber: `SEED-${userId.slice(0, 8)}`,
      sessionPriceCents: t.sessionPriceCents,
      currency: "USD",
      timezone: t.timezone,
      vettingStatus: "approved",
    });
    console.log(`seeded: ${t.name}`);
  }

  // Weekly availability (therapist-local): Mon–Fri 9:00–13:00 and 15:00–18:00
  // for every therapist that has none yet.
  const profiles = await db.query.therapistProfiles.findMany();
  for (const p of profiles) {
    const existing = await db.query.availability.findFirst({
      where: eq(availability.therapistId, p.id),
    });
    if (existing) continue;
    const rows = [];
    for (let weekday = 1; weekday <= 5; weekday++) {
      rows.push(
        { therapistId: p.id, weekday, startMinute: 9 * 60, endMinute: 13 * 60 },
        { therapistId: p.id, weekday, startMinute: 15 * 60, endMinute: 18 * 60 }
      );
    }
    await db.insert(availability).values(rows);
    console.log(`availability seeded for therapist ${p.id}`);
  }
}

seed().then(() => {
  console.log("done");
  process.exit(0);
});
