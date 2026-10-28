# RONAS — current state

**As of:** 2026-10-26  
**Scope:** the repository before the Go + PostgreSQL refactor. This file is an inventory of what the code does today. It is not a wishlist and it does not describe the target system. The target and the phase plan live in [ROADMAP.md](ROADMAP.md). That roadmap was revised to Go 1.26, Gin, GORM, in-cluster nginx, JWT, and Stripe plus PayPal. Those are not in the app yet.

RONAS is an online mental-health platform for the Persian-speaking diaspora: licensed Persian-speaking therapists, timezone-native scheduling, private video sessions, and payments. Product intent is in `prd.md`. What follows is the implemented app.

## 1. What runs today

| Layer | Implementation |
| --- | --- |
| App | Next.js 16.2.9 App Router, React 19.2.4, TypeScript, strict mode |
| UI | Tailwind CSS v4, custom components in `src/app/globals.css`. No shadcn/Radix in `package.json` |
| i18n | next-intl 4.13.1. Locales `fa` (default) and `en`. `dir` set in `src/app/[locale]/layout.tsx` |
| Data | Drizzle ORM 0.45.2 on libSQL (`@libsql/client`). Turso when `TURSO_DATABASE_URL` is set, otherwise a local SQLite file |
| Auth | Better Auth 1.6.23, email/password, TOTP plugin, Drizzle adapter `provider: "sqlite"` |
| Payments | Stripe 22.3.0 (Checkout, Billing, Connect). Optional in dev |
| Video | Daily.co. Server creates rooms (`src/lib/daily.ts`); the browser uses `@daily-co/daily-js` |
| Email / SMS | Resend and Twilio over raw HTTPS in `src/lib/notifications.ts` (no vendor SDK) |
| Matching / crisis model | `@anthropic-ai/sdk`. Optional. Deterministic code always runs first |
| Tests | Vitest 4.1.9, `pnpm test`. No Playwright, no `test:e2e` |
| Containers | None. No Dockerfile, no Compose file, no Go sources |

`CLAUDE.md` and `AGENTS.md` mention PostHog, Sentry, shadcn, and PostgreSQL on Neon. None of those are wired in application code. Production database target in the docs is Postgres; the code is SQLite.

Package manager is pnpm. Path alias `@/*` maps to `src/*`.

### Scripts (`package.json`)

`dev`, `build`, `start`, `lint` (eslint only), `typecheck`, `test`, `db:generate`, `db:migrate`, `db:push`, `db:seed`, `db:studio`, `email:export`, `email:logos`.

## 2. Repository layout

```text
src/app/            locale pages, layouts, globals.css, API routes
src/features/       14 feature folders (actions, queries, components, pure rules)
src/lib/            auth, stripe, daily, email, crypto, calendar, audit, notifications
src/db/             schema.ts, index.ts
src/i18n/           routing, request config, navigation
src/components/     marketing shell (header, footer, locale switcher)
src/proxy.ts        next-intl locale routing (Next 16 proxy; excludes /api)
messages/           fa.json, en.json
public/             logos, static HTML docs, exported email previews
drizzle/            one SQLite migration, behind the live schema
scripts/            seed.ts, email preview export
docs/               product-design-report.md, and this refactor folder
prd.md RULES.md SKILLS.md CLAUDE.md AGENTS.md
```

User pages are under `src/app/[locale]/`. API routes are not locale-prefixed.

There is no REST API for product CRUD. Server components call `queries.ts` and domain modules directly. Client components call server actions inside `useTransition`. The only browser HTTP clients for first-party backend behavior are Better Auth (`src/lib/auth-client.ts` → `/api/auth/[...all]`) and calendar-connect links.

## 3. Routes

### Pages

| Path | Role |
| --- | --- |
| `/` | Marketing landing |
| `/sign-in`, `/sign-up`, `/two-factor` | Auth. Sign-up accepts `?role=therapist` or client |
| `/onboarding`, `/onboarding/intro`, `/onboarding/therapist` | Client intake, intro-session offer, therapist application |
| `/matches` | Ranked therapists |
| `/book`, `/book/intro`, `/book/confirmed` | Booking, free intro, confirmation |
| `/plans`, `/pay` | Subscription entry, manual bank-transfer instructions |
| `/sessions/[id]` | 1:1 session join |
| `/dashboard`, `/dashboard/profile`, `/dashboard/settings`, `/dashboard/subscription`, `/dashboard/reports` | Account home and settings |
| `/progress` | Mood and goals |
| `/messages`, `/messages/[threadId]` | Client thread; admin inbox and thread |
| `/clients`, `/clients/[clientId]` | Therapist client list and shared progress |
| `/availability` | Weekly hours, time off, busy blocks, timezone, cancellation window |
| `/security` | TOTP setup |
| `/groups`, `/groups/[id]`, `/groups/sessions/[id]` | Group programs and group video |
| `/blog`, `/blog/[slug]` | Static articles |
| `/admin`, `/admin/vetting`, `/admin/gift-codes`, `/admin/marketing`, `/admin/docs`, `/admin/docs/[slug]` | Admin shell, vetting, gifts, static docs |

Layouts that gate access:

- `src/app/[locale]/dashboard/layout.tsx` — session required; therapists without 2FA go to `/security`; incomplete profiles go to onboarding.
- `src/app/[locale]/admin/layout.tsx` — `hasAdminAccess`.

### API routes (7 modules)

| Route | Behavior |
| --- | --- |
| `src/app/api/auth/[...all]/route.ts` | Better Auth GET/POST |
| `src/app/api/stripe/webhook/route.ts` | Signature-checked Stripe events |
| `src/app/api/cron/reminders/route.ts` | `Authorization: Bearer CRON_SECRET`. 24h and 1h reminders, then auto-subscription sweep |
| `src/app/api/calendar/[token]/route.ts` | Personal ICS feed. Times and the title "RONAS session" only |
| `src/app/api/calendar-sync/[provider]/start/route.ts` | OAuth start, `google` or `outlook` |
| `src/app/api/calendar-sync/[provider]/callback/route.ts` | OAuth callback, tokens encrypted at rest |
| `src/app/api/dev/emails/route.ts` | Dev-only template gallery |

Stripe events handled: `checkout.session.completed`, `checkout.session.expired`, `customer.subscription.created`, `customer.subscription.updated`, `customer.subscription.deleted`, `account.updated`.

## 4. Feature modules

Pattern: `actions.ts` is `"use server"` and validates with zod. `queries.ts` is server-only reads. Pure rules sit in standalone `.ts` files with Vitest beside them. Components are mostly client forms.

**38 exported server actions** in 13 files:

| File | Actions | Who |
| --- | --- | --- |
| `src/features/account/actions.ts` | `updateClientProfile`, `updateClientPreferences` | client |
| `src/features/onboarding/actions.ts` | `saveClientIntake`, `chooseIntroSession`, `saveTherapistProfile` | client, client, therapist |
| `src/features/matching/actions.ts` | `selectTherapist`, `clearSelectedTherapist` | client |
| `src/features/booking/actions.ts` | `bookSession`, `bookIntroSession`, `saveAvailability`, `addTimeOff`, `removeTimeOff`, `addBusyBlock`, `removeBusyBlock`, `saveTherapistTimezone`, `saveCancellationPolicy`, `rescheduleBooking`, `cancelBooking` | client or therapist, per action |
| `src/features/payments/actions.ts` | `startSubscriptionCheckout`, `startMonthlyPlan`, `setAutoRenewPreference`, `openBillingPortal`, `startPayoutOnboarding` | client, except payouts (therapist) |
| `src/features/payments/gift-actions.ts` | `previewGiftCode`, `issueGiftCode`, `voidGiftCode` | client, admin, admin |
| `src/features/messaging/actions.ts` | `sendClientMessage`, `sendCareTeamReply` | client, admin |
| `src/features/progress/actions.ts` | `checkInMood`, `addGoal`, `toggleGoal`, `setProgressSharing` | client |
| `src/features/support/actions.ts` | `submitReport` | client |
| `src/features/groups/actions.ts` | `createGroup`, `scheduleGroupSession`, `joinGroup`, `leaveGroup` | approved therapist, or client for join/leave |
| `src/features/vetting/actions.ts` | `setVettingStep` | admin (`hasAdminAccess`) |
| `src/features/calendar-sync/actions.ts` | `disconnectCalendar` | signed-in owner |

2FA setup is not a server action. The browser talks to Better Auth from `src/features/security/components/two-factor-setup.tsx`.

Reads the UI depends on (these become GET endpoints in the new API):

- Account: `getAccountContext`, `getAccountDetails`
- Onboarding: `getClientProfile`, `getTherapistProfile`
- Booking: `getOpenSlots`, `getRecurringSeries`, `getRecurringSeriesBySlot`, `hasIntroSessionBooking`, `getTherapistAvailability`, `getUpcomingClientBookings`, `getUpcomingTherapistBookings`, `getTherapistEarnings`, `getBookingHistory`, `getBookingById`
- Payments: `getSubscriptionCredits`, `getPackageCredits`, `getDeliveredSessionCount`, `getSessionModelState`, `getAutoRenewOptIn`, `getClientSubscription`
- Progress: `getMoodEntries`, `getGoals`, `getSharedProgress` (writes an audit row), `getTherapistClients`
- Messaging: `getOrCreateThread`, `getThreadMessages`, `readThreadAsCareTeam` (audit + mark read), `listThreadsForCareTeam`
- Groups: `listOpenGroups`, `getGroup`, `getUpcomingGroupSessions`, `isGroupMember`, `getGroupsFacilitatedBy`, `getGroupSessionById`
- Support: `getClientReports`
- Calendar: `buildIcsFeed`, `getFeedBookings`, `ensureCalendarToken`
- Blog: `listPosts`, `getPost`, and related helpers in `src/features/blog/queries.ts` — **static TypeScript content, not the database**. Stays in Next.

## 5. Auth and roles

`src/lib/auth.ts`:

- Email and password, minimum length 8.
- Roles on `user.role`: `client` (default), `therapist`, `admin`.
- Sign-up may send `client` or `therapist`. Any other value is coerced to `client` in a database hook. Admin is assigned in the database, not at sign-up.
- Session length 7 days, refresh age 1 day.
- TOTP via the Better Auth `twoFactor()` plugin. Secrets live in `two_factor` and are encrypted by Better Auth, not by `src/lib/crypto.ts`.
- Therapist dashboard and availability pages redirect to `/security` when `twoFactorEnabled` is false. The API actions themselves mostly check `role === "therapist"`, not the 2FA flag. The gate is the layout.

`src/lib/admin-access.ts` sets `ADMIN_AUTH_DISABLED = true`. Vetting and gift-code issuance treat every signed-in session as admin while that flag is on. The care-team inbox (`/messages` for staff, `sendCareTeamReply`) still requires `role === "admin"`. This bypass is pre-release only. The Go API must not copy it.

## 6. Database

### Connection

`src/db/index.ts` uses `@libsql/client`. `TURSO_DATABASE_URL` + `TURSO_AUTH_TOKEN`, or `file:${DATABASE_PATH:-roshan.db}`.

`drizzle.config.ts` dialect is `turso` or `sqlite`. Schema dialect is `drizzle-orm/sqlite-core`. Better Auth adapter provider is `"sqlite"`.

### Migrations are stale

`drizzle/0000_lethal_mandarin.sql` is SQLite and creates 20 tables. `src/db/schema.ts` defines **26 tables** (~835 lines). Missing from the migration: `time_off`, `busy_blocks`, `session_packages`, `client_reports`, `gift_codes`, `gift_redemptions`, plus later columns on existing tables (`bookings.is_intro_session`, package and gift columns, intro and auto-renew columns on `client_profiles`). Day-to-day schema updates go through `pnpm db:push`. Do not treat `0000_lethal_mandarin.sql` as the Postgres source of truth. Port `schema.ts`.

### Conventions

- Primary keys are `text`. Most domain rows default to `crypto.randomUUID()`.
- Booleans are SQLite integers (`mode: "boolean"`).
- Instants are `integer` milliseconds (`mode: "timestamp_ms"`), meant as UTC.
- JSON is `text` (`mode: "json"`): concerns, specialties, dialects, group curriculum.
- Local calendar dates (`time_off`, `busy_blocks.date`) are `text` `yyyy-MM-dd` in the therapist's zone. Weekly availability is weekday (0 = Sunday … 6 = Saturday) plus minutes from local midnight.
- Timezone columns are IANA names on `client_profiles.timezone` and `therapist_profiles.timezone`.
- Money is integer minor units plus a `currency` text column, default `USD`. No floats.
- Drizzle `relations()` are not declared. Foreign keys are column `.references()`. Where `onDelete` is omitted, behavior is restrict / no action.

### Tables (26)

**Auth (Better Auth)**

- `user` — id, name, email (unique), emailVerified, image, role, phone (E.164), calendarToken (unique), twoFactorEnabled, createdAt, updatedAt
- `session` — id, expiresAt, token (unique), createdAt, updatedAt, ipAddress, userAgent, userId → user cascade
- `account` — id, accountId, providerId, userId cascade, accessToken, refreshToken, idToken, expiries, scope, password, timestamps
- `two_factor` — id, secret, backupCodes, verified, failedVerificationCount, userId cascade
- `verification` — id, identifier, value, expiresAt, createdAt, updatedAt

**Profiles**

- `therapist_profiles` — userId unique → user cascade; headline, bio, nameFa, headlineFa, bioFa; specialties, dialects (json); licenseCountry, licenseRegion, licenseNumber; sessionPriceCents default 5000; currency; timezone; stripeAccountId; payoutsEnabled; vettingStatus; vettingCredentials, vettingCulturalReview, vettingTrialSessions; cancellationWindowHours default 24; timestamps
- `client_profiles` — userId unique → user cascade; timezone; preferredLocale (`fa`|`en`); concerns (json); budgetTier; preferredDialect; stripeCustomerId; selectedTherapistId → therapist_profiles; intakeNoteEncrypted; intakeCrisisFlagged; introOfferAnsweredAt; introSessionOptIn; shareProgressWithTherapist; autoRenewOptIn; autoSubscriptionActivatedAt; timestamps

**Scheduling**

- `availability` — therapistId cascade, weekday, startMinute, endMinute. Index on therapistId
- `time_off` — therapistId cascade, startDate, endDate, note, createdAt
- `busy_blocks` — therapistId cascade, date, startMinute, endMinute, reason, note, createdAt. Index (therapistId, date)

**Bookings**

- `bookings` — clientId, therapistId, startsAt, durationMin default 50, format, status, priceCents, currency, isIntroSession, videoRoomUrl, paymentStatus, subscriptionId, packageId, stripeCheckoutSessionId, stripePaymentIntentId, stripeTransferId, giftCreditCents, platformFeeCents, therapistPayoutCents, lateCancelled, reminder24hSentAt, reminder1hSentAt, timestamps. Indexes on client, therapist, startsAt
- `synced_calendar_events` — bookingId cascade, connectionId cascade, externalEventId, createdAt

**Payments**

- `subscriptions` — clientId cascade, stripeSubscriptionId unique, stripeCustomerId, plan, status, sessionsPerPeriod, priceCents, currency, currentPeriodStart, currentPeriodEnd, timestamps
- `session_packages` — clientId cascade, therapistId, sessionsTotal, sessionPriceCents, priceCents, currency, status, autoRenew, stripe ids, expiresAt, timestamps
- `gift_codes` — code unique, amountCents, remainingCents, currency, recipientEmail, note, issuedByUserId → user, status, expiresAt, timestamps
- `gift_redemptions` — giftCodeId, clientId cascade, bookingId cascade unique, amountCents, status, timestamps

**Progress, messages, reports, audit**

- `mood_entries` — clientId cascade, score (1–5), noteEncrypted, createdAt
- `goals` — clientId cascade, titleEncrypted, status, completedAt, createdAt
- `message_threads` — clientId cascade unique, lastMessageAt, createdAt
- `messages` — threadId cascade, senderRole, senderUserId → user, bodyEncrypted, crisisFlagged, readAt, createdAt
- `client_reports` — clientId cascade, category, bookingId set null, subjectEncrypted, bodyEncrypted, crisisFlagged, status, timestamps
- `audit_logs` — actorUserId → user, action (`progress.view` | `messages.read`), subjectClientId → client_profiles, createdAt. References only, no content

**Groups and calendars**

- `therapy_groups` — facilitatorId cascade, track, title, titleFa, description, descriptionFa, capacity default 8, priceCents, currency, curriculum json, isOpen, createdAt
- `group_memberships` — groupId cascade, clientId cascade, status, stripeCheckoutSessionId, joinedAt. Unique (groupId, clientId)
- `group_sessions` — groupId cascade, startsAt, durationMin default 60, videoRoomUrl, status, createdAt
- `calendar_connections` — userId cascade, provider, accessTokenEncrypted, refreshTokenEncrypted, expiresAt, createdAt. Unique (userId, provider)

### Enums (text in SQLite, not native PG enums)

| Column | Values |
| --- | --- |
| user.role | client, therapist, admin |
| client_profiles.preferredLocale | fa, en |
| client_profiles.budgetTier | standard, reduced, sliding |
| therapist vettingStatus | pending, in_review, approved, rejected |
| vetting step columns | pending, passed, failed |
| busy_blocks.reason | own_client, other_clinic, other |
| subscriptions.plan | care_monthly |
| subscriptions.status | active, past_due, canceled, incomplete |
| session_packages.status | pending, active, cancelled, refunded |
| goals.status | active, done |
| therapy_groups.track | anxiety, depression, relationships, migration |
| group_memberships.status | pending, active |
| group_sessions.status | scheduled, cancelled |
| calendar_connections.provider | google, outlook |
| messages.senderRole | client, care_team |
| bookings.format | video, audio, chat |
| bookings.status | pending, confirmed, completed, cancelled_by_client, cancelled_by_therapist |
| bookings.paymentStatus | unpaid, paid, covered, refunded |
| client_reports.category | technical, billing, session, therapist, privacy, other |
| client_reports.status | open, in_review, resolved |
| gift_codes.status | active, void |
| gift_redemptions.status | held, consumed, released |

### Ciphertext

Application AES-256-GCM in `src/lib/crypto.ts`. Format: `v1:` + base64(12-byte IV ‖ 16-byte auth tag ‖ ciphertext). Key is SHA-256 of `DATA_ENCRYPTION_KEY`. In non-production, a missing key falls back to SHA-256 of the literal `roshan-dev-only-key`. Production throws if the env var is missing.

Encrypted by the app: `client_profiles.intakeNoteEncrypted`, `mood_entries.noteEncrypted`, `goals.titleEncrypted`, `messages.bodyEncrypted`, `client_reports.subjectEncrypted` and `bodyEncrypted`, `calendar_connections.accessTokenEncrypted` and `refreshTokenEncrypted`.

Not encrypted by the app: Better Auth `two_factor.secret` and `backupCodes`; OAuth tokens on `account` (plain text, Better Auth's storage).

Plain but sensitive, and must not be logged: `concerns`, specialties, license numbers, gift codes, phone, email.

### Seed

`scripts/seed.ts` (`pnpm db:seed`) inserts four approved therapists if the email is new, backfills Persian fields, and seeds Monday–Friday 09:00–13:00 and 15:00–18:00 availability when a therapist has none.

| Email | Zone | License | Price (cents) |
| --- | --- | --- | --- |
| leila.farahani@example.com | Europe/Berlin | DE / Berlin | 5500 |
| arman.rezaei@example.com | Europe/London | GB / London | 4800 |
| shirin.kaviani@example.com | America/Los_Angeles | US / CA | 3900 |
| nadia.hosseini@example.com | Asia/Dubai | AE / Dubai | 6000 |

No admin user is seeded. There is no production ETL. Dev data is disposable.

## 7. Domain rules (port these, do not redesign them)

Constants below are the ones tests lock in. If a Go port disagrees with a test, the current test wins.

### Scheduling — `src/features/booking/slots.ts`

- `SESSION_DURATION_MIN = 50`, slot step 60 minutes, `MAX_WINDOWS_PER_DAY = 4`, `BOOKING_HORIZON_DAYS = 14`, `MIN_LEAD_TIME_MS` = 2 hours, `RECURRING_WEEKS = 4`.
- Open slots come from weekly windows in the therapist's IANA zone, minus bookings, whole-day time off, and busy blocks.
- Recurring occurrences step **local calendar +7 days**, not `+ 604_800_000` ms. That is the DST rule.
- `busyBlockToUtcInterval` converts a local date plus minutes through the zone.
- Availability replace is all-or-nothing for that therapist. Overlapping windows on one weekday are rejected. Existing bookings are not deleted when availability changes.
- Time off: inclusive `yyyy-MM-dd`, max 40 ranges, note max 80. Does not auto-cancel bookings inside the range.
- Busy blocks: one local date, max 200, at most 365 days ahead, reasons `own_client | other_clinic | other`. Returns how many already-booked sessions sit inside the new block. Does not cancel them.
- Cancellation window: integer hours, 0…168 (`MAX_CANCELLATION_WINDOW_HOURS`). Default on the profile is 24. `isLateCancellation` is in `src/features/booking/policy.ts`.

### Booking — `src/features/booking/actions.ts`, `recurring.ts`

- A client can book only `client_profiles.selectedTherapistId`.
- The slot is recomputed server-side. A `startsAtMs` that is not an open slot is rejected.
- Checkout hold TTL is 30 minutes (`CHECKOUT_TTL_MIN`).
- Payment order when booking: subscription credit, else package credit, else charge. A gift code is not combined with a package. A gift is re-quoted on the server; the browser never sends an amount.
- Full gift coverage confirms immediately (Daily room + payout). Partial gift leaves a Stripe (or dev no-pay) remainder. `MIN_CHARGE_CENTS = 50` in `gift-codes.ts`: a remainder below that is treated as covered.
- Intro session: 15 minutes (`INTRO_SESSION_DURATION_MIN`), price 0, no payout, no Stripe, confirmed immediately, one live intro per client. A cancelled intro does not consume the offer (`hasIntroSessionBooking`).
- `chooseIntroSession` only stamps opt-in and `introOfferAnsweredAt`. Skipping does not burn the entitlement.
- Reschedule: confirmed future booking, same therapist, new open slot, new Daily room, reminder timestamps cleared, calendars resynced. Payment is unchanged.
- Cancel by client inside the window: `lateCancelled`, no refund, credit still consumed (`creditConsumed` in payment queries).
- Cancel by client outside the window, or cancel by therapist: refund Stripe and release gift credit.
- `createSettledBooking` / `fulfillRecurringPlan` create the Daily room, write the payout split, and sync calendars. Monthly plan reserves the same local weekday and time for 4 weeks after payment, not before (webhook), unless the client already has credits.
- Dev with no `STRIPE_SECRET_KEY`: bookings can confirm without payment. Preserve a dev bypass; do not invent a second payment provider.

### Money — `src/features/payments/`

- `PLATFORM_FEE_BPS = 2500`. `computePayoutSplit`: platform fee is `floor(price * bps / 10000)`, remainder to the therapist. The two parts sum to the price. Rejects non-integer or negative price, and fee bps outside 0…10000.
- Sliding scale (`pricing.ts`), applied before the payout split, round in the client's favor (`ceil` on the discount): standard 0, reduced 2000 bps, sliding 4000 bps.
- List session price and schema default: 5000 cents. Therapist-set price on save: 1000…50000 integer cents.
- Match caps (`TIER_MAX_PRICE_CENTS`): standard 6500, reduced 5000, sliding 4000. This cap is not the same number as the sliding-scale discount.
- Care plan: id `care_monthly`, 12900 cents, USD, 4 sessions per period. Unused credits do not roll over. `subscriptionPriceForTier` applies sliding scale to 12900.
- Package: 4 sessions, extra 1000 bps off the already-scaled session price, 120-day expiry as a fixed millisecond duration (not a calendar add). `autoRenew` consent is explicit, never defaulted on.
- Auto-subscription (`auto-subscription.ts`): only after a full package is delivered, only with prior consent, claim must be race-safe. Cron calls `sweepAutoSubscriptions`.
- Gift codes: 12 characters from `ABCDEFGHJKMNPQRSTVWXYZ23456789`, rejection-sampled. `normalizeGiftCode` folds Persian and Arabic-Indic digits, uppercases, strips separators. Display form is groups of four. Codes are bearer secrets: never log them. Ledger operations in `gift-ledger.ts` (`quote`, `hold`, `settle`, `refund`) are idempotent. Statuses `held | consumed | released`. Issuance amount 100…500000 cents. Therapist is paid their full share of the session price; the gift is platform-funded, not a discount of the therapist.
- Manual pay (`manual.ts`, `/pay`): reference string plus mailto / WhatsApp from `MANUAL_PAYMENT_EMAIL`, `MANUAL_PAYMENT_WHATSAPP`, `MANUAL_PAYMENT_DETAILS`. Channels hide when unset.
- Group join can start a Stripe destination charge. Capacity is enforced. A pending membership holds a seat. Leave releases it. Price 0 enrolls immediately.

### Matching — `src/features/matching/engine.ts`

Deterministic filter, in order:

1. `vettingStatus === "approved"`.
2. Therapist `dialects` includes the client's `preferredDialect`.
3. `sessionPriceCents <= TIER_MAX_PRICE_CENTS[budgetTier]`.

Score: shared specialties, timezone match bonus, price bonus. Sort descending.

Optional Claude re-rank (`MATCHING_MODEL`, default `claude-sonnet-5`) runs only when `ANTHROPIC_API_KEY` is set and there are at least two candidates. The prompt gets concerns and truncated bios, not client identity. The returned id list is accepted only when it is an exact permutation of the candidate ids. Any error or any other list falls back to the deterministic order.

**Documented gap, do not "fix" during the port:** comments and `prd.md` say licensing and jurisdiction are filtered in code. `findMatches` and `bookSession` do **not** compare the client's country to `licenseCountry`. Approved + dialect + price is the real filter. Keep that behavior. `licenseCountry` is stored and uppercased on save.

`selectTherapist` requires the therapist to be approved.

### Vetting — `src/features/vetting/steps.ts`

Steps in order: `credentials`, `culturalReview`, `trialSessions`. A step is actionable only when every earlier step passed. Any `failed` → overall `rejected`. All `passed` → `approved`. Any non-pending progress → `in_review`. All pending → `pending`. Setting a step to something other than passed resets later steps to pending. Saving a therapist profile resets every step and `vettingStatus` to pending. Overall status is derived, never posted as a raw field. Not an AI decision.

Groups can be created only by an approved therapist.

### Crisis — `src/features/messaging/crisis.ts`

`detectCrisisLanguage`:

1. `matchesCrisisKeywords` (Persian and English) → `true`.
2. No `ANTHROPIC_API_KEY` → `false` (keywords already ran; absence of the model is not fail-open).
3. Classifier (`CLASSIFIER_MODEL`, default `claude-haiku-4-5`), max 16 tokens, text truncated to 2000 characters. Reply must be JSON `{"crisis": true|false}`. Missing block, unparsable output, `crisis` omitted, or any thrown error → `true`.
4. A `true` result sets a flag and the UI shows emergency resources. It never rejects the write.

Used on intake notes, client messages, and reports. Empty intake note does not call the classifier.

### Progress, messages, reports

- Mood score 1…5, optional note max 1000, encrypted.
- Goal title 1…200, encrypted. Toggle flips active/done.
- `shareProgressWithTherapist` defaults false. `getSharedProgress` requires the viewer to be the selected therapist and the flag to be true, then `recordAccess` with action `progress.view`.
- One message thread per client. Body 1…4000, encrypted. Care-team reply requires `role === "admin"` (not the admin bypass) and sends `new-message` email plus optional SMS. Notification has no message body.
- Reports: categories in `src/features/support/constants.ts`, subject 3…120, body 10…4000, both encrypted, optional `bookingId` must belong to the reporter, max 5 per trailing 24 hours. Email to `SUPPORT_EMAIL` is a reference only. Status workflow beyond `open` is stored and not implemented in actions.

### Video — `src/lib/daily.ts` and session pages

Rooms are created on the server (private, no recording by default). Meeting tokens are minted at join time. Join window is 15 minutes before `startsAt` through 15 minutes after the session end, for 1:1 and group sessions. Participant checks apply. Empty `DAILY_API_KEY` skips video in dev.

### Calendars

ICS and Google/Outlook events use the summary `RONAS session` only. OAuth tokens are encrypted with the app cipher. Disconnect deletes the connection row for that user and provider.

### Email

Registry in `src/lib/email/index.ts`. Templates must not include health content, client names, or message previews.

**Actually sent today:**

- `session-reminder` from the cron (about 24h and about 1h before start).
- `new-message` when care team replies.
- A raw, content-free mail from `submitReport` when `SUPPORT_EMAIL` is set.

**Rendered for preview / dev gallery, not sent by product flows:** `verify-email`, `password-reset`, `password-changed`, `new-device-sign-in`, `two-factor-enabled`, `welcome`, `matches-ready`, `intake-abandoned`, `booking-confirmed`, `booking-cancelled`, `booking-rescheduled`, `session-no-show`, `payment-receipt`, `payment-failed`, `subscription-renewing`, `subscription-cancelled`, `payout-sent`, `booking-new-therapist`, `application-approved`, `application-rejected`, `licence-expiring`, `group-enrolled`, `group-session-starting`, `group-waitlist-open`.

Better Auth may send its own auth mail outside this registry. Do not invent send-sites for the unwired templates during the port. Move the renderer so they still exist.

### Audit

`recordAccess` in `src/lib/audit.ts` inserts actor, action, subject client id, and time. No payload.

## 8. Action inputs (zod boundaries)

These are the fields the new API must accept. Session identity comes from the cookie, never from the body.

| Action | Body |
| --- | --- |
| `updateClientProfile` | name 1…80; phone empty or E.164 `+[1-9]\d{7,14}`; concerns (min 1); preferredDialect; budgetTier |
| `updateClientPreferences` | IANA timezone (must resolve in `Intl`); preferredLocale `fa`\|`en`; shareProgressWithTherapist |
| `saveClientIntake` | concerns min 1; preferredDialect; budgetTier; timezone; preferredLocale; optional note max 2000 |
| `chooseIntroSession` | optIn boolean |
| `saveTherapistProfile` | headline 1…120; bio 1…2000; optional nameFa, headlineFa, bioFa; specialties min 1; dialects min 1; licenseCountry length 2; optional licenseRegion max 64; licenseNumber 1…64; sessionPriceCents 1000…50000; timezone |
| `selectTherapist` | therapistId uuid |
| `clearSelectedTherapist` | none |
| `bookSession` | therapistId; startsAtMs; format default video; payWith `single`\|`package` default single; autoRenew default false; optional giftCode max 32 |
| `bookIntroSession` | therapistId; startsAtMs; format |
| `saveAvailability` | windows[{weekday 0…6, startMinute, endMinute}], max 4 per day, no overlaps, start < end |
| `addTimeOff` | startDate, endDate `yyyy-MM-dd`, start ≤ end, optional note max 80 |
| `removeTimeOff` | id |
| `addBusyBlock` | date, startMinute, endMinute, reason default other, optional note max 80 |
| `removeBusyBlock` | id |
| `saveTherapistTimezone` | timezone |
| `saveCancellationPolicy` | windowHours 0…168 |
| `rescheduleBooking` | bookingId, startsAtMs |
| `cancelBooking` | bookingId |
| `startSubscriptionCheckout` | none (redirects) |
| `startMonthlyPlan` | startsAtMs, format |
| `setAutoRenewPreference` | enabled boolean |
| `openBillingPortal` | none (redirects) |
| `startPayoutOnboarding` | none (redirects) |
| `previewGiftCode` | code 1…32 |
| `issueGiftCode` | amountCents 100…500000; currency 3 letters; optional recipientEmail; optional note max 120; optional expiry date |
| `voidGiftCode` | id |
| `sendClientMessage` | body 1…4000 |
| `sendCareTeamReply` | threadId, body 1…4000 |
| `checkInMood` | score 1…5; optional note max 1000 |
| `addGoal` | title 1…200 |
| `toggleGoal` | goalId |
| `setProgressSharing` | share boolean |
| `submitReport` | category; subject 3…120; body 10…4000; optional bookingId |
| `createGroup` | track; title 3…120; optional titleFa, description, descriptionFa; capacity 2…12 default 8; priceCents 0…50000 default 0; curriculum max 16 |
| `scheduleGroupSession` | groupId; startsAtMs; durationMin 30…120 default 60 |
| `joinGroup` / `leaveGroup` | groupId |
| `setVettingStep` | therapistId; step; outcome `passed`\|`failed`\|`pending` |
| `disconnectCalendar` | provider `google`\|`outlook` |

Concerns and specialties: `anxiety`, `depression`, `relationships`, `family`, `migration`, `identity`, `grief`, `stress`. Dialects: `farsi`, `dari`, `english`.

Typical error codes returned as `{ ok: false, error }`: `unauthorized`, `invalid`, `no_profile`, `payment_failed`, `too_many`, `not_found`, `already_covered`, plus gift-ledger reasons. Success is `{ ok: true, ... }` and sometimes a redirect (Stripe). The UI branches on `error`, not on HTTP status, because these are server actions.

## 9. External configuration

Names only. Values stay in `.env.local` / the host. Never commit them. Never log them.

| Name | Used for |
| --- | --- |
| `BETTER_AUTH_SECRET`, `BETTER_AUTH_URL` | Better Auth. Dev ignores a pinned base URL so `next dev` can change ports |
| `TURSO_DATABASE_URL`, `TURSO_AUTH_TOKEN`, `DATABASE_PATH` | Database |
| `DATA_ENCRYPTION_KEY` | App AES-GCM. Required in production |
| `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, `STRIPE_CARE_PRODUCT_ID` | Stripe. Product id is read in code, not listed in `.env.example` |
| `DAILY_API_KEY` | Daily |
| `RESEND_API_KEY`, `RESEND_FROM` | Email |
| `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`, `TWILIO_FROM_NUMBER` | SMS |
| `ANTHROPIC_API_KEY`, `MATCHING_MODEL`, `CLASSIFIER_MODEL` | Optional models. Not in `.env.example` |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `MICROSOFT_CLIENT_ID`, `MICROSOFT_CLIENT_SECRET` | Calendar OAuth |
| `MANUAL_PAYMENT_EMAIL`, `MANUAL_PAYMENT_WHATSAPP`, `MANUAL_PAYMENT_DETAILS` | Manual pay page |
| `SUPPORT_EMAIL` | Report notification |
| `CRON_SECRET` | Reminder route |
| `VERCEL_URL` | Auth base URL fallback |

## 10. Tests that encode behavior

27 files under `src/`. Roughly 438 `it` / `test` calls. `AGENTS.md` says ~970; that count is stale. There is no `vitest.config.*`. Some tests avoid the `@/` alias because Vitest does not load it.

| File | What it locks |
| --- | --- |
| `src/features/booking/slots.test.ts` | DST, horizon, lead time, time off, busy blocks, recurring local weeks |
| `src/features/booking/recurring.test.ts` | Plan fulfillment, late webhook, idempotency |
| `src/features/booking/policy.test.ts` | Late-cancel window |
| `src/features/booking/calendar.test.ts` | ICS shape and privacy |
| `src/features/booking/date-format.test.ts` | Locale calendar keys (`fa` week starts Saturday) |
| `src/features/payments/fees.test.ts` | 25% split and rounding |
| `src/features/payments/payouts.test.ts` | Covered-booking payout (Stripe mocked) |
| `src/features/payments/pricing.test.ts` | Sliding scale, package, Care plan, schema default 5000 |
| `src/features/payments/packages.test.ts` | Delivered sessions, auto-sub eligibility |
| `src/features/payments/gift-codes.test.ts` | Normalize, settle, minimum charge |
| `src/features/payments/gift-ledger.test.ts` | Hold, settle, refund, idempotency |
| `src/features/payments/auto-subscription.test.ts` | Consent, claim race, sweep |
| `src/features/payments/manual.test.ts` | References, WhatsApp normalize |
| `src/features/matching/engine.test.ts` | Filter, score, Claude permutation and fallback |
| `src/features/messaging/crisis-keywords.test.ts` | Keyword hits |
| `src/features/messaging/crisis.test.ts` | Fail-open classifier |
| `src/features/vetting/steps.test.ts` | Order and derived status |
| `src/features/onboarding/constants.test.ts` | Tier caps, integer money |
| `src/features/onboarding/intro.test.ts` | Intro offer state |
| `src/features/account/account.test.ts` | Profile zod, timezone, E.164 |
| `src/features/progress/progress.test.ts` | Encrypt round-trip, sharing, audit |
| `src/features/groups/groups.test.ts` | Capacity, Stripe amounts, seat rollback |
| `src/features/support/constants.test.ts` | Categories and daily cap |
| `src/features/calendar-sync/calendar-sync.test.ts` | Disconnect auth |
| `src/features/blog/content.test.ts` | Slug invariants |
| `src/lib/email/render.test.ts` | Every template renders |
| `src/lib/i18n-parity.test.ts` | `fa` / `en` key parity, including crisis copy |

Zones the scheduling tests care about: `America/Los_Angeles`, `Europe/London`, `Asia/Dubai`, `Asia/Tehran`.

## 11. Privacy and safety invariants already in code

- Do not log session content, mood, intake answers, message bodies, report text, gift codes, or anything derived from them.
- Email, SMS, ICS, and external calendar events carry time and a link, not clinical content.
- Reading another person's progress or care-team messages writes `audit_logs`.
- Crisis UI (`CrisisNotice`) stays reachable on free-text surfaces. The classifier fails open when it runs and is unsure. It does not block the save.
- Vetting and the match filter are deterministic. The model may only reorder an already-legal candidate list.
- Video rooms are created on the server. No recording by default.
- Money stays integer minor units with an explicit currency.
- Instants are UTC. Zone math goes through a timezone library, not raw `Date` arithmetic, at the scheduling edge.
- UI strings go through next-intl. Layout uses CSS logical properties so `fa` mirrors.

## 12. What is deliberately absent

- Docker, Go, Postgres driver, Neon client.
- End-to-end tests.
- A jurisdiction check in matching or booking.
- Send-sites for most email templates.
- PostHog and Sentry instrumentation.
- An admin UI for report status transitions.
- A data migration from Turso. The checked-in SQL migration is not the live schema.

The Next.js UI, message catalogs, blog posts, design system, and marketing pages are the frontend that the refactor keeps. Server actions, Drizzle, libSQL, and Better Auth are the backend it replaces, in one cut, after the Go API is complete.
