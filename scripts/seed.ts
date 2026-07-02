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
    nameFa: "دکتر لیلا فراهانی",
    email: "leila.farahani@example.com",
    headline: "Anxiety & migration-adjustment specialist",
    headlineFa: "متخصص اضطراب و سازگاری با مهاجرت",
    bio: "Fifteen years supporting Iranians abroad through anxiety, homesickness, and the quiet grief of living between two homes. Warm, practical, CBT-informed.",
    bioFa: "پانزده سال همراهی ایرانیان خارج از کشور در مسیر اضطراب، دلتنگی برای وطن و سوگِ خاموشِ زندگی میان دو خانه. گرم، عمل‌گرا و مبتنی بر رفتاردرمانی شناختی.",
    specialties: ["anxiety", "migration", "stress"],
    dialects: ["farsi", "english"],
    licenseCountry: "DE",
    licenseRegion: "Berlin",
    sessionPriceCents: 5500,
    timezone: "Europe/Berlin",
  },
  {
    name: "Dr. Arman Rezaei",
    nameFa: "دکتر آرمان رضایی",
    email: "arman.rezaei@example.com",
    headline: "Relationships, family, and couples work",
    headlineFa: "روابط، خانواده و زوج‌درمانی",
    bio: "I work with couples and families navigating intergenerational expectations, marriage across cultures, and communication that heals rather than wounds.",
    bioFa: "با زوج‌ها و خانواده‌هایی کار می‌کنم که با انتظارات بین‌نسلی، ازدواج میان‌فرهنگی و گفت‌وگویی که التیام می‌بخشد — نه زخم می‌زند — دست‌وپنجه نرم می‌کنند.",
    specialties: ["relationships", "family", "identity"],
    dialects: ["farsi", "dari", "english"],
    licenseCountry: "GB",
    licenseRegion: "London",
    sessionPriceCents: 4800,
    timezone: "Europe/London",
  },
  {
    name: "Shirin Kaviani",
    nameFa: "شیرین کاویانی",
    email: "shirin.kaviani@example.com",
    headline: "Depression, grief, and finding light again",
    headlineFa: "افسردگی، سوگ و بازیافتن روشنایی",
    bio: "A gentle, depth-oriented space for sorrow that has no easy words — loss of loved ones, of homeland, of the person you once were.",
    bioFa: "فضایی ملایم و ژرف‌نگر برای اندوهی که واژه‌ی آسانی ندارد — از دست دادن عزیزان، وطن، و آن کسی که روزگاری بودید.",
    specialties: ["depression", "grief", "identity"],
    dialects: ["farsi"],
    licenseCountry: "US",
    licenseRegion: "CA",
    sessionPriceCents: 3900,
    timezone: "America/Los_Angeles",
  },
  {
    name: "Dr. Nadia Hosseini",
    nameFa: "دکتر نادیا حسینی",
    email: "nadia.hosseini@example.com",
    headline: "Stress, burnout, and high-achiever exhaustion",
    headlineFa: "استرس، فرسودگی شغلی و خستگیِ موفق‌ها",
    bio: "For professionals carrying two cultures' worth of expectations. Evidence-based tools for burnout, perfectionism, and sleep.",
    bioFa: "برای حرفه‌ای‌هایی که بارِ انتظاراتِ دو فرهنگ را به دوش می‌کشند. ابزارهای مبتنی بر شواهد برای فرسودگی، کمال‌گرایی و خواب.",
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
      // Backfill Persian profile fields on already-seeded therapists.
      await db
        .update(therapistProfiles)
        .set({ nameFa: t.nameFa, headlineFa: t.headlineFa, bioFa: t.bioFa })
        .where(eq(therapistProfiles.userId, existing.id));
      console.log(`updated fa fields (exists): ${t.email}`);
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
      nameFa: t.nameFa,
      headline: t.headline,
      headlineFa: t.headlineFa,
      bio: t.bio,
      bioFa: t.bioFa,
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
