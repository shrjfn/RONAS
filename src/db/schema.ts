import { sqliteTable, text, integer, uniqueIndex, index } from "drizzle-orm/sqlite-core";

// ---------- Auth (Better Auth) ----------

export const user = sqliteTable("user", {
  id: text("id").primaryKey(),
  name: text("name").notNull(),
  email: text("email").notNull().unique(),
  emailVerified: integer("email_verified", { mode: "boolean" })
    .$defaultFn(() => false)
    .notNull(),
  image: text("image"),
  // "client" | "therapist" | "admin"
  role: text("role").notNull().default("client"),
  // E.164; optional — SMS reminders are sent only when present
  phone: text("phone"),
  // opaque token for the personal ICS calendar feed; rotatable
  calendarToken: text("calendar_token").unique(),
  createdAt: integer("created_at", { mode: "timestamp_ms" })
    .$defaultFn(() => new Date())
    .notNull(),
  updatedAt: integer("updated_at", { mode: "timestamp_ms" })
    .$defaultFn(() => new Date())
    .notNull(),
});

export const session = sqliteTable("session", {
  id: text("id").primaryKey(),
  expiresAt: integer("expires_at", { mode: "timestamp_ms" }).notNull(),
  token: text("token").notNull().unique(),
  createdAt: integer("created_at", { mode: "timestamp_ms" }).notNull(),
  updatedAt: integer("updated_at", { mode: "timestamp_ms" }).notNull(),
  ipAddress: text("ip_address"),
  userAgent: text("user_agent"),
  userId: text("user_id")
    .notNull()
    .references(() => user.id, { onDelete: "cascade" }),
});

export const account = sqliteTable("account", {
  id: text("id").primaryKey(),
  accountId: text("account_id").notNull(),
  providerId: text("provider_id").notNull(),
  userId: text("user_id")
    .notNull()
    .references(() => user.id, { onDelete: "cascade" }),
  accessToken: text("access_token"),
  refreshToken: text("refresh_token"),
  idToken: text("id_token"),
  accessTokenExpiresAt: integer("access_token_expires_at", { mode: "timestamp_ms" }),
  refreshTokenExpiresAt: integer("refresh_token_expires_at", { mode: "timestamp_ms" }),
  scope: text("scope"),
  password: text("password"),
  createdAt: integer("created_at", { mode: "timestamp_ms" }).notNull(),
  updatedAt: integer("updated_at", { mode: "timestamp_ms" }).notNull(),
});

export const verification = sqliteTable("verification", {
  id: text("id").primaryKey(),
  identifier: text("identifier").notNull(),
  value: text("value").notNull(),
  expiresAt: integer("expires_at", { mode: "timestamp_ms" }).notNull(),
  createdAt: integer("created_at", { mode: "timestamp_ms" }).$defaultFn(() => new Date()),
  updatedAt: integer("updated_at", { mode: "timestamp_ms" }).$defaultFn(() => new Date()),
});

// ---------- Domain ----------

export const therapistProfiles = sqliteTable(
  "therapist_profiles",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    userId: text("user_id")
      .notNull()
      .references(() => user.id, { onDelete: "cascade" }),
    headline: text("headline"),
    bio: text("bio"),
    // Persian-language profile content — Persian is a first-class locale,
    // not a translation; fall back to the English fields when absent.
    nameFa: text("name_fa"),
    headlineFa: text("headline_fa"),
    bioFa: text("bio_fa"),
    // e.g. ["anxiety", "depression", "relationships", "migration-adjustment"]
    specialties: text("specialties", { mode: "json" }).$type<string[]>().notNull().default([]),
    // e.g. ["farsi", "dari", "english"]
    dialects: text("dialects", { mode: "json" }).$type<string[]>().notNull().default([]),
    // ISO 3166-1 alpha-2 of licensing jurisdiction — bookings are jurisdiction-checked
    licenseCountry: text("license_country"),
    licenseRegion: text("license_region"),
    licenseNumber: text("license_number"),
    // money in minor units, never floats
    sessionPriceCents: integer("session_price_cents").notNull().default(5000),
    currency: text("currency").notNull().default("USD"),
    // IANA tz, e.g. "Europe/Berlin" — availability is defined in this zone
    timezone: text("timezone").notNull().default("UTC"),
    // Stripe Connect (Express) — payouts flow to this account with the
    // platform fee withheld; null until the therapist starts onboarding
    stripeAccountId: text("stripe_account_id"),
    payoutsEnabled: integer("payouts_enabled", { mode: "boolean" }).notNull().default(false),
    vettingStatus: text("vetting_status", {
      enum: ["pending", "in_review", "approved", "rejected"],
    })
      .notNull()
      .default("pending"),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
    updatedAt: integer("updated_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [uniqueIndex("therapist_profiles_user_id_uq").on(t.userId)]
);

export const clientProfiles = sqliteTable(
  "client_profiles",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    userId: text("user_id")
      .notNull()
      .references(() => user.id, { onDelete: "cascade" }),
    // IANA tz detected at onboarding
    timezone: text("timezone").notNull().default("UTC"),
    preferredLocale: text("preferred_locale", { enum: ["fa", "en"] }).notNull().default("fa"),
    // intake answers — treated as sensitive; never logged
    concerns: text("concerns", { mode: "json" }).$type<string[]>().notNull().default([]),
    budgetTier: text("budget_tier", { enum: ["standard", "reduced", "sliding"] })
      .notNull()
      .default("standard"),
    // preferred dialect for sessions, e.g. "farsi" | "dari" | "english"
    preferredDialect: text("preferred_dialect").notNull().default("farsi"),
    // Stripe customer — created lazily on first checkout/subscription
    stripeCustomerId: text("stripe_customer_id"),
    // therapist the client accepted from matching; null = not yet chosen
    selectedTherapistId: text("selected_therapist_id").references(() => therapistProfiles.id),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
    updatedAt: integer("updated_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [uniqueIndex("client_profiles_user_id_uq").on(t.userId)]
);

// Weekly recurring availability, defined in the therapist's local timezone.
// Concrete UTC slots are computed per-date at booking time (DST-safe).
export const availability = sqliteTable(
  "availability",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    therapistId: text("therapist_id")
      .notNull()
      .references(() => therapistProfiles.id, { onDelete: "cascade" }),
    // 0 = Sunday … 6 = Saturday, in the therapist's timezone
    weekday: integer("weekday").notNull(),
    // minutes from local midnight, e.g. 9:30am = 570
    startMinute: integer("start_minute").notNull(),
    endMinute: integer("end_minute").notNull(),
  },
  (t) => [index("availability_therapist_idx").on(t.therapistId)]
);

// Client subscription plans (Stripe Billing). One row per Stripe subscription;
// lifecycle is driven by webhooks, never by client input.
export const subscriptions = sqliteTable(
  "subscriptions",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    clientId: text("client_id")
      .notNull()
      .references(() => clientProfiles.id, { onDelete: "cascade" }),
    stripeSubscriptionId: text("stripe_subscription_id").notNull(),
    stripeCustomerId: text("stripe_customer_id").notNull(),
    plan: text("plan", { enum: ["care_monthly"] }).notNull().default("care_monthly"),
    status: text("status", {
      enum: ["active", "past_due", "canceled", "incomplete"],
    })
      .notNull()
      .default("incomplete"),
    // sessions included per billing period; unused credits do not roll over
    sessionsPerPeriod: integer("sessions_per_period").notNull(),
    // charged amount after sliding-scale discount, minor units
    priceCents: integer("price_cents").notNull(),
    currency: text("currency").notNull().default("USD"),
    // current billing period, UTC — credits are counted within this window
    currentPeriodStart: integer("current_period_start", { mode: "timestamp_ms" }).notNull(),
    currentPeriodEnd: integer("current_period_end", { mode: "timestamp_ms" }).notNull(),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
    updatedAt: integer("updated_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [
    uniqueIndex("subscriptions_stripe_id_uq").on(t.stripeSubscriptionId),
    index("subscriptions_client_idx").on(t.clientId),
  ]
);

export const bookings = sqliteTable(
  "bookings",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    clientId: text("client_id")
      .notNull()
      .references(() => clientProfiles.id),
    therapistId: text("therapist_id")
      .notNull()
      .references(() => therapistProfiles.id),
    // always UTC; render in each party's zone at the edge
    startsAt: integer("starts_at", { mode: "timestamp_ms" }).notNull(),
    durationMin: integer("duration_min").notNull().default(50),
    format: text("format", { enum: ["video", "audio", "chat"] }).notNull().default("video"),
    status: text("status", {
      enum: ["pending", "confirmed", "completed", "cancelled_by_client", "cancelled_by_therapist"],
    })
      .notNull()
      .default("pending"),
    priceCents: integer("price_cents").notNull(),
    currency: text("currency").notNull().default("USD"),
    // Daily.co room URL, created server-side at confirmation time
    videoRoomUrl: text("video_room_url"),
    // ---- payments (Stripe pay-per-session or subscription-covered) ----
    // "covered" = paid for by an active subscription credit, no direct charge
    paymentStatus: text("payment_status", {
      enum: ["unpaid", "paid", "covered", "refunded"],
    })
      .notNull()
      .default("unpaid"),
    // set when the booking consumed a subscription credit
    subscriptionId: text("subscription_id").references(() => subscriptions.id),
    stripeCheckoutSessionId: text("stripe_checkout_session_id"),
    stripePaymentIntentId: text("stripe_payment_intent_id"),
    // Stripe transfer that paid the therapist for a subscription-covered
    // session (pay-per-session payouts ride on the destination charge instead)
    stripeTransferId: text("stripe_transfer_id"),
    // payout split, minor units; platformFee + therapistPayout === price
    platformFeeCents: integer("platform_fee_cents").notNull().default(0),
    therapistPayoutCents: integer("therapist_payout_cents").notNull().default(0),
    // reminder bookkeeping — set once per window so cron retries stay idempotent
    reminder24hSentAt: integer("reminder_24h_sent_at", { mode: "timestamp_ms" }),
    reminder1hSentAt: integer("reminder_1h_sent_at", { mode: "timestamp_ms" }),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
    updatedAt: integer("updated_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [
    index("bookings_client_idx").on(t.clientId),
    index("bookings_therapist_idx").on(t.therapistId),
    index("bookings_starts_at_idx").on(t.startsAt),
  ]
);
