# AI phase prompts

**As of:** 2026-10-26

Use these prompts one at a time, in order, in a fresh agent session that can edit this repository. Do not paste the next phase until the current phase's commands pass and `docs/refactor/PROGRESS.md` is updated.

Required context for every phase:

- [CURRENT_STATE.md](CURRENT_STATE.md) — what the app does today
- [ROADMAP.md](ROADMAP.md) — target layout, HTTP contract, parity rules
- This file — the phase you are running

How to run a phase: copy the prompt from `PROMPT START` through `PROMPT END` into the agent. Do not add "and also start the next phase".

Shared rules the prompts repeat on purpose:

- Behavior parity with `CURRENT_STATE.md`. Do not implement jurisdiction filtering. Do not send email templates the current app does not send. Do not copy `ADMIN_AUTH_DISABLED`.
- No logging of intake, mood, messages, reports, concerns, gift codes, emails, phones, names, tokens, or keys.
- Money is integer minor units. Time is UTC except therapist-local dates and minutes.
- Stop at the end of the phase even if the next step looks small.

---

## Phase 0 — Contract freeze

PROMPT START

You are implementing phase 0 of the RONAS Go + PostgreSQL refactor. Only this phase.

Read `docs/refactor/CURRENT_STATE.md` and `docs/refactor/ROADMAP.md` section 8 and section 10 (phase 0). Then open the source files those docs name and check the contract against the code.

Your job:

1. Write `docs/refactor/API_CONTRACT.md`.
2. Create `docs/refactor/PROGRESS.md`.
3. Change nothing else. No Go, no Docker, no edits under `src/`, no dependency changes.

`API_CONTRACT.md` must:

- List every endpoint in `ROADMAP.md` section 8.
- For each endpoint, name the current function or route it replaces, the auth rule, the request fields taken from the zod schema or route, the success JSON fields, and the error codes.
- Call out any place the roadmap and the source disagree, and follow the source. Record the correction in a "Corrections" section.
- Keep the endpoints that are new in `ROADMAP.md` and are not in the current source: `POST /api/v1/auth/refresh`, `POST /api/paypal/webhook`, `GET /api/v1/billing/gateways`, `GET` and `PUT /api/v1/admin/settings`, and the optional `gateway` field on checkout calls.
- State the intentional deltas in their own section: admin routes require `role=admin` (do not port `ADMIN_AUTH_DISABLED`); therapist routes require 2FA; auth is JWT with argon2id passwords, not a server session; Stripe and PayPal both sit behind the gateway registry; the admin settings screen is how gateways are turned on.
- Include the 38 server actions and all 7 current API route modules. Each appears once. A table of "source symbol → endpoint" is the checklist. `findMatches` is included even though it is not a server action.
- Repeat the parity gaps that must stay gaps: no jurisdiction filter; unwired email templates stay unwired.

`PROGRESS.md` must be a checklist of phases 0 through 11. Mark phase 0 done with today's date and a one-line note. Leave the rest unchecked.

Definition of done:

- `git status` shows only `docs/refactor/API_CONTRACT.md` and `docs/refactor/PROGRESS.md` (plus this prompt file and the other refactor docs if they were already committed).
- You can point at each of the 38 actions in the contract.
- You did not start phase 1.

Stop. Do not scaffold `apps/api`.

PROMPT END

---

## Phase 1 — Skeleton

PROMPT START

You are implementing phase 1 of the RONAS Go + PostgreSQL refactor. Only this phase.

Read `docs/refactor/ROADMAP.md` sections 2, 3, 4, 5, and phase 1. Read `docs/refactor/API_CONTRACT.md` only to confirm `/healthz` exists. Do not implement other endpoints.

Build:

- `apps/api` Go 1.26 module. `cmd/api/main.go` loads config, opens Postgres with GORM, and serves Gin.
- `GET /healthz` returns 200 when the database answers `SELECT 1` and 503 when it does not. No secrets in the body.
- A slog logger and a redaction helper. A unit test writes a log line that is given a fake intake sentence and asserts that sentence is absent from the log record.
- goose wired in, with a no-op first migration if you need the migrations directory to exist. Do not create product tables. Those are phase 2. Do not call `AutoMigrate`.
- `apps/api/.env.example` listing the variable names from roadmap section 4, empty values, with one-line comments. No real secrets. Include `JWT_ACCESS_SECRET`, `JWT_REFRESH_SECRET`, and the `PAYPAL_*` names.
- `deploy/Dockerfile.api` multi-stage build. The image uses a Go 1.26 toolchain.
- `deploy/docker-compose.yml` with `postgres:16`, `api`, and `nginx:1.27`. The only published port is `127.0.0.1:8080:8080`. Do not publish 5432, 8090, or 3000.
- `deploy/nginx/nginx.conf` proxies `/api/` and `/healthz` to `api:8090` and returns 404 for every other path. Pass `Host`, `X-Forwarded-For`, and `X-Forwarded-Proto` through.
- `deploy/nginx/host.example.conf` is a sample host-nginx site that proxies to `127.0.0.1:8080`. Do not start nginx on the host.
- `apps/api/README.md` with the commands to run tests, migrations, and compose. Include a `Makefile` at `apps/api/Makefile` or the repo root, documented in that README: `test`, `migrate`, `up`.

Constraints:

- Do not edit `src/`, `package.json`, or the Next app.
- Do not add auth or domain packages beyond `internal/platform` for config, logging, GORM, and the Gin server.
- Do not log database URLs.
- Module import path must be stable and written in the README. Use `github.com/ronas/api` unless the repo already has a Go module path.
- Router is Gin. Do not add chi. Queries are GORM. Do not add sqlc.

Definition of done:

- `go test ./...` from `apps/api` passes.
- `docker compose -f deploy/docker-compose.yml up -d --build` then `curl -sf http://127.0.0.1:8080/healthz` succeeds. Tear the stack down when you are finished if you started it, and say so.
- `docker compose ps` shows a single published port.
- `pnpm test` at the repo root still passes.
- Append a checked phase 1 line to `docs/refactor/PROGRESS.md`.

Stop. Do not create the product tables.

PROMPT END

---

## Phase 2 — Schema and seed

PROMPT START

You are implementing phase 2 of the RONAS Go + PostgreSQL refactor. Only this phase.

Read `docs/refactor/CURRENT_STATE.md` section 6 (every table, enum, FK, ciphertext note) and `docs/refactor/ROADMAP.md` section 7 and phase 2. Also read `src/db/schema.ts` and `scripts/seed.ts`. Ignore `drizzle/0000_lethal_mandarin.sql`. It is stale SQLite.

Build in `apps/api`:

- goose SQL migrations for every table in `CURRENT_STATE.md` section 6, with these deltas from `ROADMAP.md` section 7: do not create `session`; add `refresh_tokens`, `system_settings`, and `payment_events`; add `payment_provider`, `paypal_order_id`, and `paypal_capture_id` on `bookings`. The Better Auth tables you do create are `user`, `account`, `two_factor`, and `verification`.
- Postgres types: `uuid` primary keys, real `boolean`, `timestamptz`, `jsonb` for JSON arrays, group curriculum, and non-secret settings, `integer` money, `text` status columns with `CHECK` constraints using the value lists in the current-state doc. Do not create native Postgres enum types.
- Foreign keys and delete behavior: cascade where the Drizzle schema cascades, `ON DELETE SET NULL` for `client_reports.booking_id`, otherwise `RESTRICT`.
- Indexes matching the current unique keys and lookup indexes (email, calendar token, therapist user id, client user id, bookings by client, therapist, and starts_at, gift code, redemption booking id, group membership pair, calendar connection pair, message thread client id, refresh `jti_hash`, payment event provider + external id).
- GORM models that match the migration. A test fails if it can only succeed by calling `AutoMigrate`.
- `cmd/seed` idempotent seed: the four therapists from `scripts/seed.ts` (approved, all vetting steps passed, Monday–Friday availability 09:00–13:00 and 15:00–18:00 as minutes 540–780 and 900–1080 on weekdays 1–5, only if that therapist has no availability rows) and one admin from `SEED_ADMIN_EMAIL` and `SEED_ADMIN_PASSWORD`. Document the dev therapist password in `apps/api/README.md`. Use `password1234` for seeded therapists. Hash with argon2id even though sign-in is phase 3, so phase 3 does not have to rewrite the seed.
- Seed gateway settings: Stripe enabled, manual enabled, PayPal disabled, default `stripe`. No secrets in `value_json`.

Constraints:

- Do not add product HTTP routes. `/healthz` stays.
- Do not import Turso or run `pnpm db:push`.
- Do not log seed emails at info level in a way that would dump profiles; a count of inserted rows is enough.
- Local dates for time off are `date` columns meaning therapist-local calendar dates. Say that in a SQL comment.
- Do not call `AutoMigrate`. Do not add sqlc.

Definition of done:

- From a clean Postgres volume, migrate then seed, then seed again. Second run inserts zero duplicate users. A Go test asserts the four therapist profiles, one admin, and the default gateway row. Loading the GORM models does not alter the schema.
- `go test ./...` passes.
- Check phase 2 in `docs/refactor/PROGRESS.md`.

Stop. Do not implement sign-in.

PROMPT END

---

## Phase 3 — Identity

PROMPT START

You are implementing phase 3 of the RONAS Go + PostgreSQL refactor. Only this phase.

Read `docs/refactor/ROADMAP.md` sections 5 and 6 and phase 3, plus `docs/refactor/API_CONTRACT.md` auth rows, plus `src/lib/auth.ts` and `src/lib/admin-access.ts`.

Implement in `apps/api`:

- Sign-up, sign-in, refresh, sign-out, `GET /api/v1/auth/session` on Gin.
- Password minimum 8. argon2id hashes in `account.password`. Sign-up `role` is `client` or `therapist`; any other value is stored as `client`. Admin cannot be chosen at sign-up. A test decodes the access JWT and fails if the payload contains the password or the hash.
- Access JWT HMAC-SHA256, 15 minutes, claims `sub`, `role`, `twoFactor`, `typ=access`, `iat`, `exp`, `jti`. Refresh JWT uses a different secret, `typ=refresh`, 7 days. Store only the hash of the refresh `jti` in `refresh_tokens`.
- Also set HttpOnly cookies `ronas_access` and `ronas_refresh` (`Path=/`, `SameSite=Lax`, `Secure` when the public origin is https). Middleware accepts `Authorization: Bearer` first, then the access cookie. Do not use a server session row. Do not create the `session` table.
- `POST /api/v1/auth/refresh` rotates the refresh token. Presenting an already-rotated refresh token revokes that family.
- If the user has verified TOTP, sign-in must not issue an access token. Return `{ "ok": true, "twoFactorRequired": true, "challengeToken" }` where the challenge is a 5-minute JWT `typ=2fa`. `POST /api/v1/auth/two-factor/verify` accepts a TOTP code or a backup code and then issues the normal pair.
- TOTP setup, enable, disable, and backup-code regeneration using `pquerna/otp`. Backup codes are returned once and stored hashed. A used backup code cannot be used again.
- Forgot-password always returns `{ "ok": true }` without revealing whether the email exists. Reset and email-verify tokens are random, stored hashed, single use, and expiring, in the `verification` table. They are not JWTs. Sign-in is not blocked when `emailVerified` is false. Password reset revokes every refresh token for that user.
- Middleware: missing or bad access token, or wrong role, returns 401 `{ "ok": false, "error": "unauthorized" }`. Therapist routes return 401 when `twoFactor` is false. Admin routes require `role=admin`.
- Add `GET /api/v1/admin/therapists` returning an empty list for a real admin, so the gate is testable. Do not implement vetting writes.
- Add one stub `GET /api/v1/therapist/bookings` that returns an empty list when authorized, so the 2FA gate has a target. Do not implement bookings.
- CORS credentials only when `API_CORS_ORIGIN` is set.

JSON errors follow roadmap section 5. Do not log passwords, tokens, TOTP secrets, or emails.

Tests against Postgres:

- Wrong password does not issue a token.
- Sign-up with `role=admin` stores `client`.
- User with TOTP does not receive an access token until verify.
- Backup code works once.
- Reusing a rotated refresh token revokes the family.
- Therapist without 2FA calling the therapist stub gets 401.
- Non-admin calling `GET /api/v1/admin/therapists` gets 401.
- Seeded admin can call that route.
- The access token payload has no password field.

Grep the module for `ADMIN_AUTH_DISABLED`. It must not appear.

Definition of done:

- `go test ./...` passes.
- Phase 3 checked in `docs/refactor/PROGRESS.md`.

Stop. Do not port scheduling or intake.

PROMPT END

---

## Phase 4 — Pure rules

PROMPT START

You are implementing phase 4 of the RONAS Go + PostgreSQL refactor. Only this phase.

Read `docs/refactor/CURRENT_STATE.md` section 7 and section 10, and `docs/refactor/ROADMAP.md` phase 4 and section 9. Then read these source files and their tests. The tests are the spec. Translate them. Do not invent tighter rules.

- `src/features/booking/slots.ts` and `slots.test.ts`
- `src/features/booking/policy.ts` and `policy.test.ts`
- `src/features/payments/fees.ts` and `fees.test.ts`
- `src/features/payments/pricing.ts` and `pricing.test.ts`
- `src/features/payments/packages.ts` and `packages.test.ts`
- `src/features/payments/gift-codes.ts` and `gift-codes.test.ts`
- `src/features/vetting/steps.ts` and `steps.test.ts`
- `src/features/onboarding/intro.ts` and `intro.test.ts`
- `src/features/onboarding/constants.ts` (`TIER_MAX_PRICE_CENTS` and the vocabularies)
- `src/features/messaging/crisis-keywords.ts`, `crisis.ts`, and their tests
- `src/features/matching/engine.ts` and `engine.test.ts` for the deterministic filter, score, and permutation check

Put pure code under `apps/api/internal/domain/...` packages that do not import Gin, GORM, or Stripe.

Constants to preserve exactly:

- Session 50 minutes, slot step 60, max 4 windows per weekday, horizon 14 days, lead time 2 hours, recurring 4 weeks.
- Recurring dates advance by local calendar weeks, not by adding `7 * 24 * time.Hour`.
- Cancellation window max 168 hours.
- Platform fee 2500 bps. Fee is floor division. Remainder goes to the therapist. Parts sum to the price.
- Sliding scale bps: standard 0, reduced 2000, sliding 4000. Discount rounds up (client favor). Package is a further 1000 bps off the scaled price, 4 sessions, 120-day fixed duration.
- Care plan 12900 cents, 4 sessions. List price 5000. Match caps 6500 / 5000 / 4000.
- Gift alphabet `ABCDEFGHJKMNPQRSTVWXYZ23456789`, length 12, rejection sampling, Persian and Arabic-Indic digit folding.
- `MIN_CHARGE_CENTS = 50`.
- Vetting step order and `deriveOverallStatus` / `isStepActionable`.
- Intro duration 15. Offer state functions match `intro.ts`.
- Crisis: keyword hit returns true. No API key returns false when keywords miss. Classifier error, empty content, or JSON without `crisis: false` returns true. Exact `{"crisis": false}` returns false. The function takes an interface; tests must not call the network.
- Matcher: approved + dialect + price cap, then score. A model id list is kept only when it is a permutation of the candidate ids.

Include DST cases for `America/Los_Angeles`, `Europe/London`, `Asia/Dubai`, and `Asia/Tehran` that already exist in `slots.test.ts`.

Gift ledger SQL tests stay in phase 7. If a current test is only meaningful with a database, say so next to a skipped test that names phase 7. Do not mark it passed.

Do not add HTTP handlers.

Definition of done:

- `go test ./...` passes.
- A reader can find a Go test named or commented with the Vitest file it came from.
- Phase 4 checked in `docs/refactor/PROGRESS.md`.

Stop.

PROMPT END

---

## Phase 5 — Onboarding, vetting, matching

PROMPT START

You are implementing phase 5 of the RONAS Go + PostgreSQL refactor. Only this phase.

Read `docs/refactor/API_CONTRACT.md` rows for profile, intake, intro, therapist profile, matches, and vetting. Read `docs/refactor/ROADMAP.md` phase 5 and section 9. Read `src/features/onboarding/actions.ts`, `src/features/account/actions.ts`, `src/features/matching/engine.ts`, `src/features/matching/actions.ts`, `src/features/vetting/actions.ts`, and `src/lib/crypto.ts`.

Implement the endpoints:

- `GET/PATCH /api/v1/me`, `PATCH /api/v1/me/profile`, `PATCH /api/v1/me/preferences`
- `PUT/GET /api/v1/me/intake`, `POST /api/v1/me/intro-offer`
- `PUT/GET /api/v1/me/therapist-profile`
- `GET /api/v1/matches`, `POST /api/v1/matches/selection`, `DELETE /api/v1/matches/selection`
- `GET /api/v1/admin/therapists` (replace the empty stub with the real queue), `POST /api/v1/admin/therapists/{id}/vetting`

Rules:

- Validate with the same limits as current-state section 8. IANA timezones must resolve. Phone is empty or E.164. `licenseCountry` is stored uppercased, length 2.
- Intake note encrypts with the `v1:` AES-256-GCM format from roadmap section 5. A round-trip test uses a known key and also a fixture ciphertext produced the same way as `src/lib/crypto.ts` (IV ‖ tag ‖ ciphertext, prefix `v1:`).
- Crisis detection uses the phase 4 function. `crisisFlagged` is returned and stored. A flag does not reject the save. Missing `ANTHROPIC_API_KEY` does not fail open after keywords miss.
- Therapist profile update sets all vetting steps and `vetting_status` back to pending.
- Vetting write uses the pure step functions. Non-pass resets later steps. Overall status is derived. Admin only.
- `selectTherapist` requires `vetting_status=approved`.
- `GET /matches` uses the phase 4 filter. Do not add a jurisdiction or license-country filter. Optional Anthropic reorder sits behind an interface. Tests cover: a permutation is applied; any other id list is ignored; a model error keeps deterministic order. The request to the model must not include the client's name, email, or phone.
- Decrypt intake notes only for the owning client.

Do not implement booking, Stripe, or messages.

Definition of done:

- Integration tests on Postgres cover the rules above.
- `go test ./...` passes.
- Phase 5 checked in `docs/refactor/PROGRESS.md`.

Stop.

PROMPT END

---

## Phase 6 — Scheduling and booking

PROMPT START

You are implementing phase 6 of the RONAS Go + PostgreSQL refactor. Only this phase.

Read `docs/refactor/API_CONTRACT.md` scheduling rows, `docs/refactor/ROADMAP.md` phase 6, and `src/features/booking/actions.ts`, `queries.ts`, `recurring.ts`, `slots.ts`. Use the phase 4 slot and policy packages. Do not reimplement the math inline in handlers.

Implement availability, time off, busy blocks, timezone, cancellation policy, open slots, recurring series, intro booking, `POST /api/v1/bookings`, reschedule, and cancel. Reads for client and therapist booking lists and earnings that do not need Stripe can land here.

Behavior to preserve:

- Client may book only `selected_therapist_id`. `startsAtMs` must be one of the recomputed open slots.
- Availability replace rejects overlaps and more than 4 windows on a weekday. It does not delete existing bookings.
- Time off max 40 ranges. Busy blocks max 200, at most 365 days ahead. Adding a busy block does not cancel bookings inside it; the response includes how many booked sessions overlap.
- Intro: 15 minutes, zero price, no payout, confirmed immediately, one live intro. A cancelled intro does not consume the offer.
- Credit order: subscription credit, else package credit, else charge. Gift codes are not combined with a package. The browser never supplies an amount.
- Define the `Gateway` interface from roadmap section 8.1, plus `GiftLedger` and `RoomProvider`. Register fakes for `dev`, `stripe`, and `paypal`. Booking calls the registry with the body's `gateway` or the settings default. It stores `payment_provider`. It must not import Stripe or PayPal SDKs. A disabled gateway returns `gateway_unavailable`.
- The dev gateway confirms without payment, matching today's missing-key path. Real Stripe and PayPal are phase 7.
- The room fake records create calls. Reschedule asks for a new room and clears reminder timestamps.
- Late client cancel sets `lateCancelled` and does not refund. Early client cancel and therapist cancel request a refund through the gateway and a gift release through the ledger.
- Checkout hold TTL is 30 minutes when the gateway returns a pending checkout.
- Earnings queries sum integer cents already stored on bookings. Do not recompute with floats.

Definition of done:

- Tests cover slot rejection, selected-therapist enforcement, single live intro, late vs early cancel, overlap rejection, time-off cap, busy-block non-cancellation, and a `gateway: "paypal"` request hitting the PayPal fake rather than the Stripe fake.
- `go test ./...` passes.
- Phase 6 checked in `docs/refactor/PROGRESS.md`.

Stop. Do not call the real Stripe or PayPal APIs.

PROMPT END

---

## Phase 7 — Payments

PROMPT START

You are implementing phase 7 of the RONAS Go + PostgreSQL refactor. Only this phase.

Read `docs/refactor/API_CONTRACT.md` payment rows, `docs/refactor/ROADMAP.md` phase 7 and section 8.1, and these files: `src/features/payments/actions.ts`, `gift-actions.ts`, `gift-ledger.ts`, `payouts.ts`, `auto-subscription.ts`, `manual.ts`, `customer.ts`, `src/app/api/stripe/webhook/route.ts`, `src/lib/stripe.ts`.

Implement the registry and both gateways. Booking code from phase 6 stays behind the interface.

- Resolve credentials from `system_settings` first, then environment variables.
- `GET /api/v1/billing/gateways` returns enabled ids and the default. No secrets.
- `GET` and `PUT /api/v1/admin/settings` follow roadmap section 8.1. Secrets are encrypted with the app cipher. GET returns `secretSet` and never the secret. A cleared secret falls back to env. Audit `settings.update` records key names only.
- Stripe, using stripe-go: checkout for a session, a package, a subscription, and a monthly plan; billing portal; Connect onboarding. Return URLs. Do not HTTP-redirect from the API.
- `POST /api/stripe/webhook` verifies the signature on the raw body before parsing. Handle `checkout.session.completed`, `checkout.session.expired`, `customer.subscription.created`, `customer.subscription.updated`, `customer.subscription.deleted`, and `account.updated` the way the current route does.
- PayPal Orders v2 for a single session, a package, and a priced group. PayPal Subscriptions for `care_monthly`, using the same integer sliding-scale price as Stripe. Convert to PayPal's decimal string only at the HTTP edge, and reject a value that is not an integer number of cents.
- `POST /api/paypal/webhook` verifies the transmission with the webhook id before it changes a row. Capture and subscription activation confirm the booking the same way Stripe completion does, including the payout split and the Daily room. Therapist payout for a PayPal charge is `owed`. Do not send that money through Stripe Connect. Do not implement PayPal Payouts.
- Idempotency for both providers uses `payment_events` on `(provider, external_id)`. Replaying one event does not create a second booking.
- Gift ledger in SQL: quote, hold, settle, refund. Conditional update on `remaining_cents` inside a transaction. Translate `gift-ledger.test.ts`. Never log the code. Issuance and void are admin-only. Gift credit does not reduce `therapistPayoutCents`.
- Package and subscription credit consumption, sliding scale, and `MIN_CHARGE_CENTS` use phase 4 functions.
- `sweepAutoSubscriptions` with the consent and delivered-session rules from `auto-subscription.ts`. The HTTP cron route waits until phase 9.
- Manual payment quote for the owning client. Settings override the manual-pay env vars when set.
- Bind Stripe, PayPal, manual, and dev into the phase 6 registry.

Dev with no enabled gateway still confirms bookings without a charge.

Definition of done:

- A Stripe webhook test and a PayPal webhook test each replay one event twice and assert one booking.
- A settings test shows a saved PayPal secret is absent from the GET body and from logs.
- Gift ledger tests pass on Postgres.
- A payout split test shows fee + therapist = price, including when gift credit covers part of the charge.
- `go test ./...` passes.
- Phase 7 checked in `docs/refactor/PROGRESS.md`.

Stop. Do not build the Next.js client yet. The settings page is phase 10.

PROMPT END

---

## Phase 8 — Care delivery

PROMPT START

You are implementing phase 8 of the RONAS Go + PostgreSQL refactor. Only this phase.

Read `docs/refactor/API_CONTRACT.md` care-delivery and admin-message rows, `docs/refactor/ROADMAP.md` phase 8, and the current feature files for messaging, progress, support, groups, plus `src/app/[locale]/sessions/[id]/page.tsx` and the group session page, `src/lib/daily.ts`, and `src/lib/audit.ts`.

Implement:

- `POST /api/v1/sessions/{bookingId}/token` and `POST /api/v1/group-sessions/{id}/token`.
- Join window: 15 minutes before start through 15 minutes after end. Outside it, 403 `outside_window`. Caller must be the client or the therapist on that booking, or a member or facilitator for a group session.
- `RoomProvider` can mint a token. Tests use a fake. Empty `DAILY_API_KEY` returns a dev payload the UI can detect, and does not call Daily. Do not log room URLs together with user emails.
- Messages: one thread per client, body encrypted, 1…4000 runes or the same max as the zod string max. Crisis flag stored, insert still commits. Client read returns decrypted bodies to the owner only.
- Care-team list and read are `role=admin` only. Read writes `audit_logs` action `messages.read` and marks unread messages read. Reply uses a `Notifier` interface. The test notifier must receive a payload with no message body. Sending the reply does not wait on a real email provider.
- Progress: mood 1…5, encrypted optional note; goals encrypted title; toggle; sharing flag. Therapist progress read requires the viewer to be `selected_therapist_id` and `share_progress_with_therapist=true`, then one `progress.view` audit row.
- Reports: encrypted subject and body, category list, daily cap 5, optional booking id must belong to the reporter, crisis flag does not reject. Notifier payload is a reference only.
- Groups: approved therapist creates; capacity 2…12; price 0 enrolls immediately with `payment_provider=none`; a pending paid membership holds a seat and uses the gateway registry from phase 7; leave releases it; schedule creates a group room through `RoomProvider`. Tracks are only `anxiety`, `depression`, `relationships`, `migration`.

Definition of done:

- Tests: non-participant token denied; outside-window denied; shared progress writes one audit row; sixth report returns `too_many`; crisis flag does not roll back the message insert; group at capacity rejects another active member.
- `go test ./...` passes.
- Phase 8 checked in `docs/refactor/PROGRESS.md`.

Stop.

PROMPT END

---

## Phase 9 — Outbound and calendars

PROMPT START

You are implementing phase 9 of the RONAS Go + PostgreSQL refactor. Only this phase.

Read `docs/refactor/ROADMAP.md` phase 9, `src/lib/notifications.ts`, `src/lib/email/index.ts`, `src/lib/calendar-sync.ts`, `src/features/booking/calendar.ts`, `src/app/api/cron/reminders/route.ts`, and `src/app/api/calendar-sync`.

Implement:

- Resend and Twilio adapters behind the `Notifier` interface from phase 8. If the relevant env vars are empty, send is a no-op that the caller treats as success, matching today.
- Render `session-reminder` and `new-message`, and the content-free support notice. Port the other template names from `src/lib/email/index.ts` so a render test can build each one, but do not call them from booking, payment, vetting, or group flows. Templates must not contain health content, message excerpts, or the client's free text.
- `GET /api/cron/reminders` requires `Authorization: Bearer` equal to `CRON_SECRET`. Wrong or missing secret is 401. It sends the 24h and 1h reminders at most once per booking (the reminder timestamp columns) and then runs `sweepAutoSubscriptions`. Two calls in a row do not send duplicate reminders.
- ICS `GET /api/calendar/{token}` is `text/calendar`, summary exactly `RONAS session`, no clinical fields. `POST /api/v1/calendar/feed-token` returns the existing token or creates one.
- OAuth start and callback for `google` and `outlook`. Store access and refresh tokens with the same `v1:` cipher. Disconnect deletes that user's row for that provider. Event title on push is `RONAS session`. If client env vars are empty, start returns `not_configured` and does not redirect to the vendor.
- `GET /api/dev/emails` returns the gallery only when the process is not production. Production returns 404.

A test must pass a message body into the notifier and assert the recorded email/SMS does not contain it.

Definition of done:

- `go test ./...` passes, including cron idempotency and ICS privacy.
- Phase 9 checked in `docs/refactor/PROGRESS.md`.
- The Next app at the repo root is still unchanged and `pnpm test` still passes.

Stop. The UI cutover is phase 10. Do not move `src/` yet.

PROMPT END

---

## Phase 10 — UI cutover

PROMPT START

You are implementing phase 10 of the RONAS Go + PostgreSQL refactor. Only this phase. The Go API from phases 1–9 is the backend. This phase points the existing Next.js UI at it and deletes the old server backend.

Read `docs/refactor/ROADMAP.md` phase 10 and section 8, plus `docs/refactor/API_CONTRACT.md`. Read `RULES.md` before editing UI: logical CSS properties, next-intl for every user-visible string, RTL. Do not redesign screens. Do not rewrite Persian copy except where a string must move because a call site moved.

Do this:

1. Move the Next app into `apps/web`: `src/`, `messages/`, `public/`, Next and TS and eslint and postcss config, and the web scripts. Update workspace config. Do not leave a second `src/` at the repo root. Keep `docs/`, `deploy/`, and `apps/api` in place.
2. Add `apps/web/src/lib/api.ts`. Browser calls use `credentials: "include"` and may send `Authorization: Bearer` for an access token held in memory for the tab. Server components forward the request `Cookie` header to `API_INTERNAL_URL`. Send locale as `fa` or `en`. Parse `{ ok, error, ... }` and let callers branch on `error` the way they branched on server actions. Refresh goes to `POST /api/v1/auth/refresh`.
3. Replace Better Auth client calls and every server action with the endpoint in the contract. Checkout flows navigate to `checkoutUrl` or `url` from JSON and send the `gateway` the person picked. They no longer expect a server-action redirect.
4. Replace server-component reads (`queries.ts` and direct db imports) with `apiFetch`. Booking and plan screens load `GET /api/v1/billing/gateways` and offer every enabled gateway.
5. Keep the Daily browser SDK. Keep the blog as static content in the web app. Keep next-intl and both message catalogs.
6. Remove from `apps/web`: Drizzle, `@libsql/client`, `better-auth`, server-side Stripe SDK, Anthropic SDK, `src/db`, `src/lib/auth.ts`, `src/app/api` routes that now live in Go, and all `"use server"` action files. If a pure helper was only imported by deleted server code, delete it. If a test still locks a UI rule (i18n parity, blog slugs), keep it and fix imports.
7. Add `/[locale]/admin/settings` in the existing admin shell. It edits roadmap section 8.1 through `GET` and `PUT /api/v1/admin/settings`. Add the new labels to both `fa` and `en` catalogs. Secret fields are write-only and show only whether a secret is set.
8. Add `deploy/Dockerfile.web` using Next standalone output. Compose service `web`. Update `deploy/nginx/nginx.conf` so `/` proxies to `web:3000` and `/api/` plus `/healthz` still proxy to the API. Webhook locations must pass the raw body. Still publish only `127.0.0.1:8080:8080`.
9. Root `README.md`: how to copy `apps/api/.env.example`, start compose, open `http://127.0.0.1:8080`, and where the host-nginx example lives. Remove the create-next-app boilerplate if it is still the whole README, but do not write a marketing essay.
10. Web env is `API_INTERNAL_URL`. Prefer relative `/api/...` from the browser so the JWT cookies stay on the nginx origin.

Constraints:

- No new UI strings hard-coded in components. New settings and gateway labels go through next-intl in both catalogs.
- No refresh token in `localStorage`. The access token may live in memory for the tab. The refresh token stays in the HttpOnly cookie.
- No `ADMIN_AUTH_DISABLED` in either app.
- Do not change Go domain rules in this phase except a bug that makes a contracted endpoint unusable. If you must change Go, add a test and describe it in `PROGRESS.md`.

Definition of done:

- `pnpm --dir apps/web typecheck`, `pnpm --dir apps/web test`, and `pnpm --dir apps/web build` pass.
- Search under `apps/web` finds no `drizzle-orm`, `better-auth`, or `@libsql/client`.
- `go test ./...` in `apps/api` still passes.
- Phase 10 checked in `docs/refactor/PROGRESS.md`.

Stop before the full manual smoke. That is phase 11.

PROMPT END

---

## Phase 11 — Prove it

PROMPT START

You are implementing phase 11 of the RONAS Go + PostgreSQL refactor. Only this phase. The code should already implement the API and the Next UI. This phase proves it and updates the docs future agents read.

Read `docs/refactor/ROADMAP.md` phase 11 and section 9. Read `CLAUDE.md` and `AGENTS.md`.

Do this:

1. From a clean Compose volume, start the stack, run migrations and seed, and confirm `http://127.0.0.1:8080/healthz`. Confirm Postgres, the API, and Next are not published on their own ports.
2. Run `go test ./...` in `apps/api` and `pnpm --dir apps/web test`, `typecheck`, and `build`.
3. Smoke the product through `http://127.0.0.1:8080` in both `fa` and `en`. Use the browser if one is available. Cover, at minimum:
   - client sign-up, intake, match list, select therapist, book on the dev path if no gateway is enabled, open the session page
   - a booking that selects `paypal` when sandbox keys are set returns a PayPal URL and does not create a Stripe session
   - therapist cannot use therapist routes until TOTP is enabled; after enable, availability loads
   - seeded admin can open vetting and set a step, issue a gift code the client can preview, and open `/admin/settings` to enable PayPal
   - after that save, the client gateway list includes PayPal and the settings response does not contain the secret
   - sign-out makes the previous refresh token fail
   - RTL: the `fa` document is `dir=rtl` and the locale switcher reaches `en`
4. If a smoke step fails because of a defect, fix it with the smallest change that restores parity, add or extend a test, and re-run the failed step. Do not add features.
5. Rewrite `CLAUDE.md` and `AGENTS.md` so they describe `apps/web`, `apps/api` on Go 1.26 with Gin and GORM, PostgreSQL 16, JWT access and refresh tokens, argon2id passwords, the Stripe and PayPal registry, and Compose nginx on `127.0.0.1:8080` behind the host nginx. Delete instructions that say to use Turso, `pnpm db:push`, Better Auth, server actions, chi, sqlc, or Caddy. Keep the product invariants: privacy, crisis fail-open, deterministic vetting, integer money, DST-safe scheduling, both locales.
6. Finish `docs/refactor/PROGRESS.md` with the commands you ran and the smoke results. If a step could not be clicked, say what blocked it. Do not claim a step passed if you did not see it.

Grep the repo for `ADMIN_AUTH_DISABLED`, `TURSO_DATABASE_URL` in application code, and `better-auth` in `apps/web`. Application code should not rely on them. Docs may mention them as the pre-refactor history in `docs/refactor/CURRENT_STATE.md` only.

Definition of done:

- Tests and web build pass.
- `PROGRESS.md` records the smoke, including both locales.
- `CLAUDE.md` and `AGENTS.md` match the new stack.
- You do not open a new feature phase.

Stop. The refactor plan is complete.

PROMPT END

---

## After the last phase

The running system is Compose with one published port, `127.0.0.1:8080`. In-cluster nginx routes to Next.js in `apps/web` and the Go API in `apps/api`. The host nginx, when you add TLS, proxies to that port. PostgreSQL is private to the Compose network. Auth is JWT. Passwords are argon2id. Stripe and PayPal are both behind the gateway registry, and `/admin/settings` turns them on. Turso, Drizzle, and Better Auth are gone from the web app. Product gaps that were true before the refactor are still true: matching does not filter by jurisdiction, and most email templates are rendered but not sent. PayPal Payouts to therapists are also still out of scope; PayPal charges record an owed therapist amount. Those are follow-up product work, not unfinished phases of this plan.

After phase 11, run the prompt in [AUDIT_PROMPT.md](AUDIT_PROMPT.md). It does not add a phase. It checks security, performance, structure, and that the running stack still matches `CLAUDE.md`.
