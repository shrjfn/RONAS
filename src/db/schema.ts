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
  // Better Auth twoFactor plugin; TOTP is mandatory for therapist accounts
  twoFactorEnabled: integer("two_factor_enabled", { mode: "boolean" })
    .notNull()
    .default(false),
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

// Better Auth twoFactor plugin storage (TOTP secret + backup codes, both
// encrypted by Better Auth itself).
export const twoFactor = sqliteTable("two_factor", {
  id: text("id").primaryKey(),
  secret: text("secret").notNull(),
  backupCodes: text("backup_codes").notNull(),
  verified: integer("verified", { mode: "boolean" }).notNull().default(false),
  failedVerificationCount: integer("failed_verification_count").notNull().default(0),
  userId: text("user_id")
    .notNull()
    .references(() => user.id, { onDelete: "cascade" }),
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
    // Overall status, derived from the three step columns below — never set
    // directly except through the vetting actions.
    vettingStatus: text("vetting_status", {
      enum: ["pending", "in_review", "approved", "rejected"],
    })
      .notNull()
      .default("pending"),
    // Multi-step vetting workflow (PRD 4.5): each step is admin-reviewed in
    // order; approval requires all three passed. Deterministic, never AI.
    vettingCredentials: text("vetting_credentials", {
      enum: ["pending", "passed", "failed"],
    })
      .notNull()
      .default("pending"),
    vettingCulturalReview: text("vetting_cultural_review", {
      enum: ["pending", "passed", "failed"],
    })
      .notNull()
      .default("pending"),
    vettingTrialSessions: text("vetting_trial_sessions", {
      enum: ["pending", "passed", "failed"],
    })
      .notNull()
      .default("pending"),
    // Client cancellation policy: full refund only up to this many hours
    // before the session start; later cancels forfeit the payment/credit.
    cancellationWindowHours: integer("cancellation_window_hours").notNull().default(24),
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
    // optional free-text intake note — encrypted at rest, crisis-screened
    // on save (fail open); never logged
    intakeNoteEncrypted: text("intake_note_encrypted"),
    intakeCrisisFlagged: integer("intake_crisis_flagged", { mode: "boolean" })
      .notNull()
      .default(false),
    // progress sharing is client-controlled and off by default (PRD 4.6)
    shareProgressWithTherapist: integer("share_progress_with_therapist", { mode: "boolean" })
      .notNull()
      .default(false),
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

// ---------- Progress tracking (PRD 4.6) ----------

// Mood check-ins. The free-text note is sensitive client content and is
// stored encrypted (see src/lib/crypto.ts); the numeric score stays plain
// so trends can be aggregated.
export const moodEntries = sqliteTable(
  "mood_entries",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    clientId: text("client_id")
      .notNull()
      .references(() => clientProfiles.id, { onDelete: "cascade" }),
    // 1 (very low) … 5 (very good)
    score: integer("score").notNull(),
    // encrypted at rest; never logged
    noteEncrypted: text("note_encrypted"),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [index("mood_entries_client_idx").on(t.clientId, t.createdAt)]
);

// Personal goals the client sets for themselves. Titles are client content
// and stored encrypted.
export const goals = sqliteTable(
  "goals",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    clientId: text("client_id")
      .notNull()
      .references(() => clientProfiles.id, { onDelete: "cascade" }),
    titleEncrypted: text("title_encrypted").notNull(),
    status: text("status", { enum: ["active", "done"] }).notNull().default("active"),
    completedAt: integer("completed_at", { mode: "timestamp_ms" }),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [index("goals_client_idx").on(t.clientId)]
);

// Every access to a client's records by someone other than the client is
// audit-logged (CLAUDE.md privacy rules). No content in here — refs only.
export const auditLogs = sqliteTable(
  "audit_logs",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    // who accessed
    actorUserId: text("actor_user_id")
      .notNull()
      .references(() => user.id),
    // e.g. "progress.view", "messages.read"
    action: text("action").notNull(),
    // whose record was accessed
    subjectClientId: text("subject_client_id")
      .notNull()
      .references(() => clientProfiles.id),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [index("audit_logs_subject_idx").on(t.subjectClientId, t.createdAt)]
);

// ---------- Group therapy & programs (PRD 4.7) ----------

export const therapyGroups = sqliteTable(
  "therapy_groups",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    // approved therapist who facilitates the group
    facilitatorId: text("facilitator_id")
      .notNull()
      .references(() => therapistProfiles.id, { onDelete: "cascade" }),
    // program track — same vocabulary as matching concerns
    track: text("track", {
      enum: ["anxiety", "depression", "relationships", "migration"],
    }).notNull(),
    title: text("title").notNull(),
    titleFa: text("title_fa"),
    description: text("description"),
    descriptionFa: text("description_fa"),
    capacity: integer("capacity").notNull().default(8),
    // one-time enrollment fee, minor units; 0 = free to join
    priceCents: integer("price_cents").notNull().default(0),
    currency: text("currency").notNull().default("USD"),
    // structured multi-week program outline, in order; empty = open-ended group
    curriculum: text("curriculum", { mode: "json" })
      .$type<{ title: string; titleFa: string | null }[]>()
      .notNull()
      .default([]),
    isOpen: integer("is_open", { mode: "boolean" }).notNull().default(true),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [index("therapy_groups_facilitator_idx").on(t.facilitatorId)]
);

export const groupMemberships = sqliteTable(
  "group_memberships",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    groupId: text("group_id")
      .notNull()
      .references(() => therapyGroups.id, { onDelete: "cascade" }),
    clientId: text("client_id")
      .notNull()
      .references(() => clientProfiles.id, { onDelete: "cascade" }),
    // paid groups: membership starts pending and activates via the Stripe
    // webhook; free groups activate immediately
    status: text("status", { enum: ["pending", "active"] }).notNull().default("active"),
    stripeCheckoutSessionId: text("stripe_checkout_session_id"),
    joinedAt: integer("joined_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [
    uniqueIndex("group_memberships_uq").on(t.groupId, t.clientId),
    index("group_memberships_client_idx").on(t.clientId),
  ]
);

// Concrete scheduled occurrences of a group; the facilitator schedules each
// one and a private multi-party Daily room is provisioned server-side.
export const groupSessions = sqliteTable(
  "group_sessions",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    groupId: text("group_id")
      .notNull()
      .references(() => therapyGroups.id, { onDelete: "cascade" }),
    // always UTC; render in each party's zone at the edge
    startsAt: integer("starts_at", { mode: "timestamp_ms" }).notNull(),
    durationMin: integer("duration_min").notNull().default(60),
    videoRoomUrl: text("video_room_url"),
    status: text("status", { enum: ["scheduled", "cancelled"] })
      .notNull()
      .default("scheduled"),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [index("group_sessions_group_idx").on(t.groupId, t.startsAt)]
);

// ---------- OAuth calendar sync (PRD 4.2) ----------

// One row per connected external calendar. Tokens are encrypted at rest
// (src/lib/crypto.ts) — they grant write access to the user's calendar.
export const calendarConnections = sqliteTable(
  "calendar_connections",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    userId: text("user_id")
      .notNull()
      .references(() => user.id, { onDelete: "cascade" }),
    provider: text("provider", { enum: ["google", "outlook"] }).notNull(),
    accessTokenEncrypted: text("access_token_encrypted").notNull(),
    refreshTokenEncrypted: text("refresh_token_encrypted"),
    // access-token expiry, UTC
    expiresAt: integer("expires_at", { mode: "timestamp_ms" }).notNull(),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [uniqueIndex("calendar_connections_user_provider_uq").on(t.userId, t.provider)]
);

// ---------- Supportive guidance messaging (PRD 4.8) ----------

// One thread per client with the care team. Explicitly not therapy and not
// crisis care — the UI states the scope and keeps emergency resources visible.
export const messageThreads = sqliteTable(
  "message_threads",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    clientId: text("client_id")
      .notNull()
      .references(() => clientProfiles.id, { onDelete: "cascade" }),
    // denormalized for the care-team inbox ordering
    lastMessageAt: integer("last_message_at", { mode: "timestamp_ms" }),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [uniqueIndex("message_threads_client_uq").on(t.clientId)]
);

export const messages = sqliteTable(
  "messages",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    threadId: text("thread_id")
      .notNull()
      .references(() => messageThreads.id, { onDelete: "cascade" }),
    senderRole: text("sender_role", { enum: ["client", "care_team"] }).notNull(),
    senderUserId: text("sender_user_id")
      .notNull()
      .references(() => user.id),
    // encrypted at rest; never logged
    bodyEncrypted: text("body_encrypted").notNull(),
    // set when the crisis classifier flagged this message (fail-open: also
    // set when classification was uncertain or errored)
    crisisFlagged: integer("crisis_flagged", { mode: "boolean" }).notNull().default(false),
    readAt: integer("read_at", { mode: "timestamp_ms" }),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [index("messages_thread_idx").on(t.threadId, t.createdAt)]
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
    // set when the client cancelled inside the therapist's cancellation
    // window: no refund, and a covered credit stays consumed
    lateCancelled: integer("late_cancelled", { mode: "boolean" }).notNull().default(false),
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

// External calendar events we created for a booking, so reschedule/cancel
// can update or remove them.
export const syncedCalendarEvents = sqliteTable(
  "synced_calendar_events",
  {
    id: text("id")
      .primaryKey()
      .$defaultFn(() => crypto.randomUUID()),
    bookingId: text("booking_id")
      .notNull()
      .references(() => bookings.id, { onDelete: "cascade" }),
    connectionId: text("connection_id")
      .notNull()
      .references(() => calendarConnections.id, { onDelete: "cascade" }),
    externalEventId: text("external_event_id").notNull(),
    createdAt: integer("created_at", { mode: "timestamp_ms" })
      .$defaultFn(() => new Date())
      .notNull(),
  },
  (t) => [index("synced_calendar_events_booking_idx").on(t.bookingId)]
);
