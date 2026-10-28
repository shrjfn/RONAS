# RONAS — Go + PostgreSQL roadmap

**As of:** 2026-10-26  
**Revised:** same day — Go 1.26, Gin, GORM, in-cluster nginx, JWT, and Stripe + PayPal.  
**Companion:** [CURRENT_STATE.md](CURRENT_STATE.md) is the inventory of the app before this refactor. [AI_PHASE_PROMPTS.md](AI_PHASE_PROMPTS.md) is what an agent runs, one phase at a time.

This refactor replaces the Next.js server (actions, route handlers, Drizzle, libSQL, Better Auth) with one Go service and PostgreSQL, then points the existing Next.js UI at that service in a single cut. The product behavior in `CURRENT_STATE.md` is the spec. A phase that "improves" a documented gap is wrong.

## 1. Decisions

| Decision | Choice |
| --- | --- |
| UI | Keep Next.js 16, next-intl, RTL, blog, and the design system |
| Cutover | Big-bang. The current app keeps Turso until phase 10. No dual-write, no per-domain proxy |
| Backend shape | One Go modular monolith. Not microservices |
| Database | PostgreSQL 16. Dev data is disposable. No Turso ETL |
| Ciphertext | Same `v1:` AES-256-GCM layout as `src/lib/crypto.ts`, so a later import can read old rows |
| Language | Go 1.26 |
| HTTP | Gin |
| Data access | GORM on Postgres. Schema changes are goose SQL files, not `AutoMigrate` |
| Auth | JWT access and refresh tokens. Passwords are argon2id hashes and never travel inside a token. Better Auth is not kept |
| Edge | One nginx inside Compose publishes a single port. The host's own nginx reverse-proxies to that port. Postgres and the app processes are not published |
| Payments | Multi-gateway from the first payment phase. Stripe and PayPal are both real implementations. Manual pay stays. An admin settings API and page choose the default and which gateways are on |
| Admin bypass | Not ported. `ADMIN_AUTH_DISABLED` stays a current-app quirk. The API requires `role=admin`. Seed creates that user |
| Integrations kept | Daily.co, Resend, Twilio, Anthropic, Google and Outlook calendar |
| Left out | PostHog, Sentry, jurisdiction filtering, wiring the unused email templates, Kubernetes |
| Hosting | Compose is the target of this refactor. EU Postgres (Neon or otherwise) is a later deploy step |

## 2. Target layout

Until phase 10 the Next app stays at the repository root. Moving it earlier only churns imports.

```text
apps/api/
  cmd/api/main.go
  cmd/seed/
  internal/platform/     config, logging, gorm, httpserver, crypto, jwt, authz
  internal/domain/       account, onboarding, matching, booking, payments,
                         messaging, progress, support, groups, vetting, video,
                         calendar, notify, settings
  internal/integrations/ stripe, paypal, daily, resend, twilio, anthropic, google, microsoft
  db/migrations/         goose SQL, source of truth for the schema
  go.mod                 go 1.26
apps/web/                created in phase 10 by moving the current Next app
deploy/
  docker-compose.yml
  nginx/nginx.conf       in-cluster edge. One listen port
  nginx/host.example.conf   sample for the nginx already on the host
  Dockerfile.api
  Dockerfile.web         added in phase 10
docs/refactor/
```

Domain packages own rules and use `internal/platform` for DB and HTTP. Integrations are interfaces the domain calls. Tests use fakes. Pure rule packages (phase 4) must not import Gin or GORM.

Go layout rules:

- `cmd/api` wires dependencies and starts the server. It does not contain business rules.
- Exported errors are sentinel or typed values the HTTP layer maps to the error strings in section 5.
- No `init()` that reads secrets. Configuration is loaded once in `main`.
- GORM models follow the goose migration. Do not call `AutoMigrate` at startup. A column that exists only in a struct and not in a migration is a bug.

## 3. Runtime

```mermaid
flowchart LR
  hostNginx[Host nginx]
  edge[Compose nginx]
  web[Next.js UI]
  api[Go API]
  pg[PostgreSQL 16]
  stripe[Stripe]
  paypal[PayPal]
  daily[Daily.co]
  mail[Resend and Twilio]
  ai[Anthropic]
  cal[Google and Outlook]
  hostNginx --> edge
  edge --> web
  edge --> api
  web -->|"Bearer JWT or forwarded cookie"| api
  api --> pg
  api --> stripe
  api --> paypal
  api --> daily
  api --> mail
  api --> ai
  api --> cal
```

Compose publishes one port, bound to localhost: `127.0.0.1:8080:8080`. Nothing else is published. Postgres stays on the Compose network. The API listens on `8090` inside that network. Next listens on `3000` inside that network from phase 10 on.

In-cluster nginx (`deploy/nginx/nginx.conf`):

- `GET /healthz` and `/api/*` proxy to `api:8090`
- every other path proxies to `web:3000` after phase 10; until then those paths return 404
- pass `Host`, `X-Forwarded-For`, and `X-Forwarded-Proto` through unchanged when the host nginx already set them
- do not buffer or rewrite webhook bodies (`/api/stripe/webhook`, `/api/paypal/webhook`)
- `client_max_body_size 2m`

The nginx already installed on the host is the TLS terminator. `deploy/nginx/host.example.conf` shows a server block that `proxy_pass`es to `http://127.0.0.1:8080` and sets `X-Forwarded-Proto` from `$scheme`. That file is an example. Compose does not install nginx on the host.

Split-port local dev (Go on `:8090`, `pnpm dev` on `:3000`) is allowed when `API_CORS_ORIGIN=http://localhost:3000`. Browsers then send `Authorization: Bearer`. Compose does not need CORS.

### Go stack

| Concern | Library |
| --- | --- |
| Language | Go 1.26 (`go 1.26` in `go.mod`) |
| Router | `github.com/gin-gonic/gin` |
| Postgres driver | `gorm.io/driver/postgres` |
| Queries | `gorm.io/gorm` |
| Migrations | `pressly/goose/v3`, SQL files. `AutoMigrate` is forbidden |
| Passwords | argon2id. The hash lives in `account.password`. It is not a JWT claim |
| Tokens | `github.com/golang-jwt/jwt/v5`, HMAC-SHA256 |
| TOTP | `pquerna/otp` |
| Stripe | `stripe-go` |
| PayPal | PayPal Orders v2 and Subscriptions REST. A small client is enough. No charge is a float |
| IDs | `google/uuid`, stored as Postgres `uuid` |
| Time zones | `time/tzdata` embedded, plus explicit zone conversion for slot math. Do not use raw `Add(7 * 24 * time.Hour)` for recurring local weeks |
| Validation | Gin's binding and the same limits as the zod table in `CURRENT_STATE.md` section 8 |
| Logging | `log/slog`. See section 5 |

JSON over HTTP is the whole contract. Do not add gRPC.

## 4. Configuration

Environment names for the new process. Map current names rather than inventing a second concept for the same vendor.

| Name | Required | Purpose |
| --- | --- | --- |
| `DATABASE_URL` | yes | Postgres URL |
| `HTTP_ADDR` | no | Default `:8090` |
| `APP_BASE_URL` | yes in prod | Public origin behind the host nginx. Example `https://ronas.example` |
| `API_CORS_ORIGIN` | no | Set only for split-port dev |
| `JWT_ACCESS_SECRET`, `JWT_REFRESH_SECRET` | yes | Separate HMAC secrets. Access TTL default 15 minutes. Refresh TTL default 7 days |
| `DATA_ENCRYPTION_KEY` | yes in prod | Same meaning as today. Also encrypts gateway secrets saved from the admin settings screen |
| `CRON_SECRET` | yes for cron route | Bearer token. This is not a user JWT |
| `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, `STRIPE_CARE_PRODUCT_ID` | payments | Bootstrap fallback when the admin has not saved an override. Unset and disabled means that gateway is off |
| `PAYPAL_CLIENT_ID`, `PAYPAL_CLIENT_SECRET`, `PAYPAL_WEBHOOK_ID`, `PAYPAL_ENV` | payments | Same fallback rule. `PAYPAL_ENV` is `sandbox` or `live` |
| `DAILY_API_KEY` | video | Unset skips room creation in dev |
| `RESEND_API_KEY`, `RESEND_FROM` | email | Unset makes send a no-op that returns success to the caller, matching today's optional behavior |
| `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`, `TWILIO_FROM_NUMBER` | SMS | Same |
| `ANTHROPIC_API_KEY`, `MATCHING_MODEL`, `CLASSIFIER_MODEL` | optional | Defaults `claude-sonnet-5` and `claude-haiku-4-5` |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `MICROSOFT_CLIENT_ID`, `MICROSOFT_CLIENT_SECRET` | calendar | Buttons stay hidden in the UI when unset; API returns a clear `not_configured` |
| `MANUAL_PAYMENT_EMAIL`, `MANUAL_PAYMENT_WHATSAPP`, `MANUAL_PAYMENT_DETAILS` | manual pay | |
| `SUPPORT_EMAIL` | reports | |
| `SEED_ADMIN_EMAIL`, `SEED_ADMIN_PASSWORD` | seed only | Dev admin. Not a production backdoor |

Remove from the web app in phase 10: `TURSO_*`, `DATABASE_PATH`, `BETTER_AUTH_SECRET`, `BETTER_AUTH_URL`. The web app needs `API_INTERNAL_URL` (Compose: `http://api:8090`) so server components can forward the access-token cookie to Go without leaving the Docker network. The browser talks only to the published nginx port.

## 5. Logging, privacy, and errors

Logs may include request id, route, status, duration, and a stable error code. They must not include:

- intake notes, mood notes, goal titles, message bodies, report subject or body
- concerns, specialties, license numbers, gift codes
- email, phone, name, IP
- encryption keys, JWTs, OAuth tokens, Stripe secrets, PayPal secrets, TOTP secrets
- raw Stripe, PayPal, or Anthropic payloads

Ciphertext format, copied exactly:

1. Key = SHA-256(UTF-8 `DATA_ENCRYPTION_KEY`). Dev fallback key material is the string `roshan-dev-only-key` when the env var is empty and the process is not production.
2. 12-byte random IV, AES-256-GCM, 16-byte tag.
3. Stored string: `v1:` + base64(IV ‖ tag ‖ ciphertext). Base64 is standard encoding.
4. Decrypt rejects any string that does not start with `v1:`.

Production startup fails closed when `DATA_ENCRYPTION_KEY` is empty.

HTTP JSON shape, so the UI can keep branching on `error`:

```json
{ "ok": false, "error": "unauthorized" }
{ "ok": true }
```

Extra success fields are camelCase and match today's action return values (`bookingId`, `checkoutUrl`, `crisisFlagged`, `groupId`, …).

| Situation | HTTP | `error` |
| --- | --- | --- |
| Missing or expired JWT, wrong role, or missing therapist 2FA on a therapist route | 401 | `unauthorized` |
| Zod-equivalent validation failure | 400 | `invalid` |
| Profile row required and missing | 404 | `no_profile` |
| Gift or other domain lookup miss | 404 | `not_found` |
| Cap exceeded (time off, busy blocks, reports) | 409 | `too_many` |
| Gift preview while a credit already covers the session | 409 | `already_covered` |
| Stripe or PayPal call failed while creating a checkout | 502 | `payment_failed` |
| Named gateway is disabled or is not the configured default when the client sent no gateway | 400 | `gateway_unavailable` |
| Authenticated but not allowed to see that row | 404 | `not_found` (do not reveal existence) |

Stripe webhooks, PayPal webhooks, and the cron route do not use this envelope. They answer `2xx` on handled events and `400` on a bad signature or a bad cron bearer token.

`startsAtMs` stays epoch milliseconds in JSON. Timestamps the server returns (created at, period end, and so on) are RFC3339 in UTC. Money fields are JSON integers. Never a float.

## 6. Auth model

Passwords and JWTs are different things. A password is the secret the person knows. A JWT is the proof, after a successful check, that this request belongs to that person. The password hash is never a claim, and a token is never a password.

- `POST /api/v1/auth/sign-up` accepts `role` `client` or `therapist` only. Anything else is stored as `client`.
- Password minimum 8. Store argon2id in `account.password`. There is no import of Better Auth password hashes. Reset and change re-hash and revoke every refresh token for that user.
- Access JWT: HMAC-SHA256, `typ=access`, TTL 15 minutes. Claims are `sub` (user id), `role`, `twoFactor` (bool), `iat`, `exp`, `jti`. Nothing else.
- Refresh JWT: HMAC-SHA256 with a different secret, `typ=refresh`, TTL 7 days. The `jti` is stored hashed in `refresh_tokens`. Sign-out and password reset set `revoked_at`. A refresh whose `jti` is missing or revoked is rejected.
- Sign-in returns the access token in JSON and sets two HttpOnly cookies, `Path=/`, `SameSite=Lax`, `Secure` when the public origin is https: `ronas_access` (15 minutes) and `ronas_refresh` (7 days). Middleware accepts `Authorization: Bearer` first, then `ronas_access`. Server components forward whichever of those the browser sent. The refresh cookie is not readable by JavaScript. Do not put either token in `localStorage`.
- `POST /api/v1/auth/refresh` rotates the refresh token: the presented `jti` is revoked and a new pair is issued. Reuse of an already-rotated refresh token revokes the whole family for that user.
- If the user has verified TOTP, sign-in does **not** issue an access token. It returns `{ ok: true, twoFactorRequired: true, challengeToken }`. `challengeToken` is a 5-minute JWT with `typ=2fa` that is accepted only by `POST /api/v1/auth/two-factor/verify`. A valid TOTP code or unused backup code then issues the normal access and refresh pair.
- Email verification and password reset tokens live in `verification` (random secret hashed at rest, single use, expiry). They are not JWTs. Sign-in is **not** blocked on `emailVerified`, because the current app does not block it.
- TOTP: setup returns an otpauth URL; enable requires a valid code; backup codes are shown once, stored hashed. Disable requires a current code.
- Therapist-only routes return `unauthorized` when `twoFactor` is false, even if the UI also redirects. Sign-in, refresh, 2FA setup, sign-out, and `GET /api/v1/auth/session` stay available without 2FA.
- Admin routes require `role=admin` on an access token. No bypass flag, no header override.
- Cron continues to use `CRON_SECRET` as a bearer token. That secret is not signed as a JWT and is not accepted on `/api/v1` routes.

The Better Auth `session` table is not created. `refresh_tokens` replaces it.

## 7. PostgreSQL schema

Port every table in `CURRENT_STATE.md` section 6. Rules:

- `uuid` primary keys, generated in Go (`uuid.New()`), not by a database default the app then has to read back inconsistently. `user.id` is also `uuid`.
- `boolean` columns are real booleans.
- Instants are `timestamptz`.
- JSON arrays and curriculum are `jsonb`.
- Enum-like columns stay `text` with `CHECK` constraints using the value lists in the current-state doc. Do not use native `CREATE TYPE ... AS ENUM` (those are painful to alter). Add a comment naming the list.
- Unique and secondary indexes match the current names' intent (user email, calendar token, therapist user id, client user id, booking indexes, gift code, redemption booking id, membership pair, calendar connection pair, thread client id).
- `ON DELETE` matches today: cascade where the schema cascades, `SET NULL` on `client_reports.booking_id`, otherwise `RESTRICT`.
- Local dates stay `date` or `text` `yyyy-MM-dd`. Prefer `date` for `time_off` and `busy_blocks.date`, and document that the value is a therapist-local calendar date, not a UTC day.
- Minute columns stay `integer`.
- Money columns stay `integer` plus `currency text not null default 'USD'`.
- One goose migration series creates the schema. Do not translate `drizzle/0000_lethal_mandarin.sql`. Do not call GORM `AutoMigrate`.
- Do not create `session`. Add `refresh_tokens` (`id`, `user_id` cascade, `jti_hash` unique, `family_id`, `expires_at`, `revoked_at`, `created_at`).
- Add `system_settings` (`key` text primary key, `value_json` jsonb null, `value_encrypted` text null, `updated_at`, `updated_by` uuid null). Secret keys (gateway secrets) use `value_encrypted` only. Non-secrets use `value_json`. Never put a secret in `value_json`.
- On `bookings`, add `payment_provider` text `CHECK` in `stripe`, `paypal`, `manual`, `none` (default `none`), plus nullable `paypal_order_id` and `paypal_capture_id`. Keep the existing Stripe id columns.
- Add `payment_events` (`id`, `provider`, `external_id`, `created_at`, unique on `(provider, external_id)`) so Stripe and PayPal webhooks can both be replayed safely.

GORM models are introduced with the migration. A test fails if a model column has no matching migration column. Domain queries use GORM. Raw SQL is allowed inside a transaction when a conditional update needs it (the gift ledger). The gift ledger must not be a read-modify-write outside a transaction.

### Seed

Idempotent seed command (`go run ./cmd/seed` or a subcommand):

- The four therapists from `scripts/seed.ts`, `vetting_status=approved`, all three vetting steps `passed`, weekday windows Monday–Friday 09:00–13:00 and 15:00–18:00 (minutes 540–780 and 900–1080, weekdays 1–5) when that therapist has no availability rows.
- One admin: email and password from `SEED_ADMIN_EMAIL` / `SEED_ADMIN_PASSWORD`, `role=admin`, `two_factor_enabled=false`. Admin routes do not require 2FA. Therapist routes do.
- Seed users need a known dev password documented in `apps/api/README.md` (for example `password1234`) so phase 11 can sign in. Do not hard-code that password outside the seed.

## 8. HTTP contract

Prefix `/api/v1` unless noted. Auth is an access JWT (`Authorization: Bearer` or the `ronas_access` cookie) unless noted. "Therapist" means role therapist **and** 2FA enabled. "Approved therapist" also means `vetting_status=approved`.

Phase 0 writes this list into `docs/refactor/API_CONTRACT.md` after checking each row against the source file. If a row here and the source disagree, the source wins and the contract file records the correction. Do not add endpoints that no page needs.

### Public and identity

| Method | Path | Auth | Replaces |
| --- | --- | --- | --- |
| GET | `/healthz` | none | new. Body `{ "ok": true }`. Return 503 when the DB ping fails |
| POST | `/api/v1/auth/sign-up` | none | Better Auth sign-up. Returns an access token unless 2FA is already on |
| POST | `/api/v1/auth/sign-in` | none | Better Auth sign-in |
| POST | `/api/v1/auth/refresh` | refresh JWT | rotates the refresh token |
| POST | `/api/v1/auth/sign-out` | refresh JWT | revokes the refresh family and clears cookies |
| GET | `/api/v1/auth/session` | access JWT, optional | `getSession`: user id, role, name, email, twoFactorEnabled |
| POST | `/api/v1/auth/password/forgot` | none | always `{ ok: true }` so the route cannot enumerate emails |
| POST | `/api/v1/auth/password/reset` | none | token + new password. Revokes refresh tokens |
| POST | `/api/v1/auth/email/verify` | none | token |
| POST | `/api/v1/auth/two-factor/setup` | access JWT | start TOTP |
| POST | `/api/v1/auth/two-factor/enable` | access JWT | confirm code |
| POST | `/api/v1/auth/two-factor/verify` | `typ=2fa` JWT | complete sign-in |
| POST | `/api/v1/auth/two-factor/disable` | access JWT | code |
| POST | `/api/v1/auth/two-factor/backup-codes` | access JWT | regenerate, return codes once |

### Client and therapist profile

| Method | Path | Auth | Replaces |
| --- | --- | --- | --- |
| GET | `/api/v1/me` | access JWT | `getAccountContext` + `getAccountDetails` |
| PATCH | `/api/v1/me/profile` | client | `updateClientProfile` |
| PATCH | `/api/v1/me/preferences` | client | `updateClientPreferences` |
| PUT | `/api/v1/me/intake` | client | `saveClientIntake`. Response includes `crisisFlagged` |
| POST | `/api/v1/me/intro-offer` | client | `chooseIntroSession` |
| PUT | `/api/v1/me/therapist-profile` | therapist | `saveTherapistProfile`. Resets vetting |
| GET | `/api/v1/me/intake` | client | profile fields the onboarding and dashboard pages read. Decrypt the note only for the owner |
| GET | `/api/v1/me/therapist-profile` | therapist | therapist profile read |

### Matching

| Method | Path | Auth | Replaces |
| --- | --- | --- | --- |
| GET | `/api/v1/matches` | client with intake | `findMatches` |
| POST | `/api/v1/matches/selection` | client | `selectTherapist` body `{ therapistId }` |
| DELETE | `/api/v1/matches/selection` | client | `clearSelectedTherapist` |

### Scheduling and bookings

| Method | Path | Auth | Replaces |
| --- | --- | --- | --- |
| GET | `/api/v1/therapists/{id}/slots` | client | `getOpenSlots` |
| GET | `/api/v1/therapists/{id}/recurring` | client | `getRecurringSeries` / by slot. Query `startsAtMs` |
| GET | `/api/v1/bookings` | client | upcoming + history. Query `scope=upcoming\|history` |
| GET | `/api/v1/bookings/{id}` | participant | `getBookingById` |
| POST | `/api/v1/bookings` | client | `bookSession`. Optional `gateway`: `stripe`, `paypal`, or `manual`. Omitted uses the admin default |
| POST | `/api/v1/bookings/intro` | client | `bookIntroSession` |
| POST | `/api/v1/bookings/{id}/reschedule` | client | `rescheduleBooking` |
| POST | `/api/v1/bookings/{id}/cancel` | client or that therapist | `cancelBooking` |
| GET | `/api/v1/therapist/bookings` | therapist | upcoming therapist list |
| GET | `/api/v1/therapist/earnings` | therapist | `getTherapistEarnings` |
| GET | `/api/v1/therapist/availability` | therapist | weekly windows, time off, busy blocks, timezone, cancellation hours |
| PUT | `/api/v1/therapist/availability` | therapist | `saveAvailability` |
| POST | `/api/v1/therapist/time-off` | therapist | `addTimeOff` |
| DELETE | `/api/v1/therapist/time-off/{id}` | therapist | `removeTimeOff` |
| POST | `/api/v1/therapist/busy-blocks` | therapist | `addBusyBlock`. Include the overlapping booking count in the success body |
| DELETE | `/api/v1/therapist/busy-blocks/{id}` | therapist | `removeBusyBlock` |
| PUT | `/api/v1/therapist/timezone` | therapist | `saveTherapistTimezone` |
| PUT | `/api/v1/therapist/cancellation-policy` | therapist | `saveCancellationPolicy` |

### Payments

| Method | Path | Auth | Replaces |
| --- | --- | --- | --- |
| GET | `/api/v1/billing` | client | credits, subscription, package, auto-renew flag, model state, and the enabled gateways |
| GET | `/api/v1/billing/gateways` | client | enabled gateways and the default. No secrets |
| POST | `/api/v1/billing/subscription-checkout` | client | `startSubscriptionCheckout`. Body may set `gateway`. Returns `{ checkoutUrl, gateway }` |
| POST | `/api/v1/billing/monthly-plan` | client | `startMonthlyPlan`. Same `gateway` field |
| PUT | `/api/v1/billing/auto-renew` | client | `setAutoRenewPreference` |
| POST | `/api/v1/billing/portal` | client | Stripe billing portal when the subscription's provider is Stripe. PayPal subscriptions return the PayPal manage URL |
| POST | `/api/v1/billing/payout-onboarding` | therapist | `startPayoutOnboarding`. Stripe Connect for now. Response `{ url, gateway: "stripe" }` |
| POST | `/api/v1/gift-codes/preview` | client | `previewGiftCode` |
| GET | `/api/v1/bookings/{id}/manual-payment` | client owner | manual reference and channel links |
| GET | `/api/v1/admin/settings` | admin | non-secret settings plus `secretSet: true/false` per secret key. Never returns a secret |
| PUT | `/api/v1/admin/settings` | admin | updates gateway flags, default gateway, and write-only secrets. Writes an audit row `settings.update` with the key names only |
| POST | `/api/stripe/webhook` | Stripe signature | current webhook. Raw body. Not under `/api/v1` |
| POST | `/api/paypal/webhook` | PayPal verify | new. Raw body. Not under `/api/v1` |
| GET | `/api/cron/reminders` | `Bearer CRON_SECRET` | current cron. Not under `/api/v1` |

Checkout return URLs use `APP_BASE_URL` + locale. The web app sends `locale` as `fa` or `en` on checkout calls (header `X-Locale` or JSON field). Invalid locale defaults to `fa`.

`bookSession` and the other checkout calls accept `gateway`. If it is omitted, the server uses `gateways.default` from settings. If that gateway is disabled, the response is `gateway_unavailable`. The browser never sends API secrets.

Group join uses the same `gateway` field when the group has a price. A price of 0 enrolls immediately and stores `payment_provider=none`.

### Care delivery

| Method | Path | Auth | Replaces |
| --- | --- | --- | --- |
| POST | `/api/v1/sessions/{bookingId}/token` | participant, inside join window | Daily token mint on the session page |
| GET | `/api/v1/messages` | client | own thread, decrypted |
| POST | `/api/v1/messages` | client | `sendClientMessage` |
| GET | `/api/v1/progress` | client | mood entries (notes decrypted) and goals |
| POST | `/api/v1/progress/mood` | client | `checkInMood` |
| POST | `/api/v1/progress/goals` | client | `addGoal` |
| POST | `/api/v1/progress/goals/{id}/toggle` | client | `toggleGoal` |
| PUT | `/api/v1/progress/sharing` | client | `setProgressSharing` |
| GET | `/api/v1/reports` | client | `getClientReports` decrypted |
| POST | `/api/v1/reports` | client | `submitReport` |
| GET | `/api/v1/groups` | access JWT | `listOpenGroups` plus facilitated groups for a therapist |
| GET | `/api/v1/groups/{id}` | access JWT | detail, upcoming sessions, membership |
| POST | `/api/v1/groups` | approved therapist | `createGroup` |
| POST | `/api/v1/groups/{id}/sessions` | facilitating therapist | `scheduleGroupSession` |
| POST | `/api/v1/groups/{id}/join` | client | `joinGroup` |
| POST | `/api/v1/groups/{id}/leave` | client | `leaveGroup` |
| POST | `/api/v1/group-sessions/{id}/token` | member or facilitator, inside join window | group token |

### Therapist and admin reads of client content

| Method | Path | Auth | Replaces |
| --- | --- | --- | --- |
| GET | `/api/v1/therapist/clients` | therapist | `getTherapistClients` |
| GET | `/api/v1/therapist/clients/{clientId}/progress` | selected therapist, share flag on | `getSharedProgress` + audit `progress.view` |
| GET | `/api/v1/admin/threads` | admin | `listThreadsForCareTeam` |
| GET | `/api/v1/admin/threads/{id}` | admin | `readThreadAsCareTeam` + audit `messages.read` |
| POST | `/api/v1/admin/threads/{id}/replies` | admin | `sendCareTeamReply` |
| GET | `/api/v1/admin/therapists` | admin | vetting queue |
| POST | `/api/v1/admin/therapists/{id}/vetting` | admin | `setVettingStep` |
| POST | `/api/v1/admin/gift-codes` | admin | `issueGiftCode`. Response includes the code once |
| POST | `/api/v1/admin/gift-codes/{id}/void` | admin | `voidGiftCode` |

### Calendars and dev

| Method | Path | Auth | Replaces |
| --- | --- | --- | --- |
| POST | `/api/v1/calendar/feed-token` | access JWT | `ensureCalendarToken`. Returns the existing token or creates one |
| DELETE | `/api/v1/calendar/connections/{provider}` | access JWT | `disconnectCalendar` |
| GET | `/api/calendar-sync/{provider}/start` | access JWT | OAuth redirect |
| GET | `/api/calendar-sync/{provider}/callback` | access JWT + query state | OAuth callback, then redirect to the locale settings page |
| GET | `/api/calendar/{token}` | capability token | ICS body `text/calendar` |
| GET | `/api/dev/emails` | non-production only | dev gallery. 404 in production |

Join window: from 15 minutes before `startsAt` until 15 minutes after `startsAt + duration`. Outside it, token routes return `403` and `error: "outside_window"`.

## 8.1 Payment gateways and admin settings

The current app has one card gateway (Stripe) and a manual bank-transfer path. The new API has a registry from the first payment phase. Booking, packages, subscriptions, group enrollment, refunds, and webhooks all go through it. Adding a later gateway means a new implementation of the same interface plus a settings key. It does not mean a new booking flow.

```text
Gateway
  ID() string                         stripe | paypal | manual | dev
  Enabled(ctx) bool
  CreateCheckout(ctx, Checkout) (CheckoutResult, error)
  Refund(ctx, RefundRequest) error
  ParseWebhook(ctx, headers, rawBody) (Event, error)
```

`CheckoutResult` carries `checkoutUrl` and the provider id to store on the booking. Amounts are integer minor units. The PayPal client converts to PayPal's decimal string at the HTTP boundary and converts captures back with exact cent arithmetic. A value that is not an integer number of cents is an error, not a rounded float.

| Gateway | Client charge | Subscription | Refund | Webhook |
| --- | --- | --- | --- | --- |
| `dev` | confirms with no charge when no provider is configured | same | no-op | none |
| `manual` | pending booking plus the existing reference / mailto / WhatsApp instructions | not used for Care plan | marks the booking; an admin settles the bank transfer outside the app | none |
| `stripe` | Checkout, same events as today | Checkout subscription, Connect payouts | Stripe refund and transfer reversal | `POST /api/stripe/webhook` |
| `paypal` | Orders v2, capture on approval | PayPal Subscriptions for `care_monthly` | Captures refund API | `POST /api/paypal/webhook` |

Therapist payouts for a Stripe charge stay on Stripe Connect, which is what the app does today. A PayPal charge records the same `platform_fee_cents` and `therapist_payout_cents`, then sets payout state to `owed`. It does not call Stripe Connect with money that arrived in PayPal. The settings screen shows owed totals. A PayPal Payouts call is not part of this refactor.

Settings keys the admin can change:

| Key | Secret | Meaning |
| --- | --- | --- |
| `gateways.stripe.enabled` | no | bool |
| `gateways.paypal.enabled` | no | bool |
| `gateways.manual.enabled` | no | bool |
| `gateways.default` | no | `stripe`, `paypal`, or `manual` |
| `gateways.stripe.secret_key` | yes | overrides `STRIPE_SECRET_KEY` when set |
| `gateways.stripe.webhook_secret` | yes | overrides `STRIPE_WEBHOOK_SECRET` when set |
| `gateways.paypal.client_id` | no | overrides `PAYPAL_CLIENT_ID` when set |
| `gateways.paypal.client_secret` | yes | overrides `PAYPAL_CLIENT_SECRET` when set |
| `gateways.paypal.webhook_id` | yes | overrides `PAYPAL_WEBHOOK_ID` when set |
| `gateways.paypal.env` | no | `sandbox` or `live` |
| `payments.manual_email` | no | overrides `MANUAL_PAYMENT_EMAIL` |
| `payments.manual_whatsapp` | no | overrides `MANUAL_PAYMENT_WHATSAPP` |
| `payments.manual_details` | no | overrides `MANUAL_PAYMENT_DETAILS` |

Empty secret means "use the environment variable". Environment is the bootstrap so the stack runs before anyone opens the settings page. Seed sets Stripe and manual enabled, PayPal disabled, default `stripe`, until the admin turns PayPal on. That matches today's behavior on a fresh database.

`GET /api/v1/admin/settings` returns booleans, the default, PayPal client id, manual details, and `secretSet` for each secret. `PUT` accepts a partial object. A secret field omitted is left unchanged. A secret field set to empty string clears the override and falls back to env. The audit row lists key names and not values.

The admin UI is a page at `/[locale]/admin/settings` in the existing admin shell, added in phase 10. It is not a separate app. Strings go through next-intl in both `fa` and `en`. The page can toggle each gateway, choose the default, paste PayPal and Stripe secrets (write-only inputs), and edit the manual-pay instructions. It loads and saves only through the admin settings endpoints.

## 9. Parity rules (every phase)

1. Integer money. Currency column on every charge. No floats.
2. UTC in `timestamptz`. Slot and recurring math uses the therapist's IANA zone. Recurring step is local +7 days.
3. Platform fee 2500 bps, remainder to the therapist, parts sum to the price.
4. Sliding scale and package discounts round in the client's favor, in the order documented in `pricing.ts`.
5. Crisis: keywords first; missing API key means keywords only (return false if they miss); classifier errors and uncertainty return true; never block the write.
6. Matching: approved, dialect, price cap, then optional permutation reorder. No jurisdiction filter.
7. Vetting order and derived status stay pure functions. Profile edit resets vetting.
8. Gift codes: alphabet, normalization including Persian digits, ledger idempotency, never logged.
9. Notifications and calendar events: time and link only. Summary `RONAS session`.
10. Audit on therapist progress read and care-team thread read.
11. Daily rooms created only on the server.
12. Intro: 15 minutes, one live booking, cancel does not burn it, zero price.
13. Do not send email templates that the current app does not send.
14. Do not copy `ADMIN_AUTH_DISABLED`.
15. Tests that exist for a ported function are translated, not summarized. A skipped test is a failed phase.
16. Checkout goes through the gateway registry. A test that calls Stripe or PayPal by name from the booking service, skipping the registry, fails review.

Constants to copy literally are listed in `CURRENT_STATE.md` section 7. If this file and that section disagree, that section wins until phase 0 records a source correction.

## 10. Phases

Each phase ends with the commands in its section passing, a short note in `docs/refactor/PROGRESS.md` (created by phase 0, appended by every phase), and a stop. The agent does not start the next phase. The Next app at the repo root keeps working on Turso through phase 9.

### Phase 0 — Contract freeze

**Owns:** `docs/refactor/API_CONTRACT.md`, `docs/refactor/PROGRESS.md`.  
**Does not own:** Go code, Docker, schema SQL, edits under `src/`.

Read every action and route named in `CURRENT_STATE.md`. Write `API_CONTRACT.md` as the endpoint list in section 8, corrected where the source disagrees, with request fields, success fields, and error codes taken from the zod and return values. Keep the endpoints that do not exist today: refresh, PayPal webhook, `GET /api/v1/billing/gateways`, and the admin settings pair. They are specified in this roadmap, not in the current source. Note the intentional deltas: no admin bypass, therapist routes require 2FA, JWT instead of Better Auth sessions, `gateway` on checkout calls, PayPal beside Stripe. Initialize `PROGRESS.md` with a phase checklist, all unchecked except phase 0.

**Done when:** every one of the 38 actions and 7 route modules appears exactly once in the contract, and `git diff` shows no changes outside `docs/refactor/`.

### Phase 1 — Skeleton

**Owns:** `apps/api` module, `deploy/Dockerfile.api`, `deploy/docker-compose.yml`, `deploy/nginx/nginx.conf`, `deploy/nginx/host.example.conf`, `apps/api/README.md`.  
**Does not own:** domain tables, auth, the Next app.

Deliver:

- `go.mod` with `go 1.26`. Module path `github.com/ronas/api` (or the repo's actual module path if one is chosen in the README; stay consistent).
- `cmd/api` uses Gin and serves `GET /healthz`. 200 when Postgres answers `SELECT 1`, otherwise 503.
- Config loader, slog logger with a redaction helper and a test that a sample intake sentence is not present in log output.
- GORM opens the database. goose is wired. An empty first migration is fine; real tables are phase 2. Do not call `AutoMigrate`.
- Multi-stage Dockerfile. Compose: postgres 16, api, and `nginx:1.27`. The only published port is `127.0.0.1:8080:8080`.
- nginx proxies `/api/` and `/healthz` to `api:8090`. Every other path returns 404 until phase 10.
- `host.example.conf` is a commented host-nginx server block that proxies to `127.0.0.1:8080` and sets `X-Forwarded-Proto`. Compose does not start the host nginx.
- `.env.example` at `apps/api/.env.example` with the names from section 4, no values.
- `Makefile` or documented commands: `make test`, `make migrate`, `make up`.

**Done when:** `go test ./...` passes and `curl -sf http://127.0.0.1:8080/healthz` returns ok against Compose. Root `pnpm test` still passes. No files under `src/` change. `docker compose ps` shows one published port.

### Phase 2 — Schema and seed

**Owns:** `apps/api/db/migrations`, GORM models, `cmd/seed`.  
**Does not own:** HTTP routes other than health.

Create the full schema from section 7, including `refresh_tokens`, `system_settings`, `payment_events`, and the PayPal columns on `bookings`. Do not create `session`. GORM models match the migration. Seed is idempotent and tested against Postgres (Compose or a throwaway database). Seed also writes the default gateway settings from section 8.1: Stripe and manual on, PayPal off, default `stripe`.

**Done when:** migrate + seed from a clean volume creates the four therapists and one admin, a second seed run does not duplicate them, and a test loads every GORM model against the migrated database without `AutoMigrate`.

### Phase 3 — Identity

**Owns:** `internal/platform` JWT auth, auth HTTP routes in section 6 and the identity rows of section 8.  
**Does not own:** profiles, bookings, Stripe, PayPal.

Deliver sign-up, sign-in, refresh, sign-out, access-token middleware, forgot/reset, email verify token, TOTP setup/enable/verify/disable, backup codes, role coercion, therapist-2FA gate, admin gate. Integration tests use Postgres. Password hashes are argon2id. A decoded access token from a test must not contain the password or the hash. Refresh rotation and reuse detection are tested.

**Done when:** tests cover wrong password, role coercion, 2FA challenge before an access token, backup code single use, refresh reuse revoking the family, therapist route without 2FA returns 401, non-admin on `/api/v1/admin/therapists` returns 401. That admin route may return an empty list; the vetting body lands in phase 5. It exists now so the gate is testable. Add one stub `GET /api/v1/therapist/bookings` that returns an empty list when authorized.

### Phase 4 — Pure rules

**Owns:** Go packages with no database and no HTTP, plus tests translated from the Vitest files named below.  
**Does not own:** handlers.

Port, with the same numbers:

- slots, recurring local weeks, busy-block intervals, cancellation policy (`slots.test.ts`, `policy.test.ts`, the pure parts of `date-format` only if a Go caller needs them; week-start for `fa` can wait for the web if it is display-only — check the test, port it if it encodes a booking rule)
- fees, pricing, packages, gift-code math (`fees`, `pricing`, `packages`, `gift-codes` tests)
- gift ledger **state machine** as a pure function if the current tests allow it; DB CAS stays for phase 7. If a test needs SQL, leave a failing `t.Skip` comment pointing at phase 7 rather than faking a pass. Prefer porting the pure parts now.
- vetting steps, intro offer state
- crisis keywords and the classifier decision function with an injected client (no network): keyword hit, missing key, error, uncertain JSON, exact `{"crisis": false}`
- deterministic matcher given an in-memory candidate list: filter, score, reject a non-permutation, accept a permutation

Use table-driven tests. Include `America/Los_Angeles`, `Europe/London`, `Asia/Dubai`, and `Asia/Tehran` cases from the existing slot tests, including a DST transition.

**Done when:** `go test ./...` covers those cases without a database, except ledger tests explicitly deferred to phase 7.

### Phase 5 — Onboarding, vetting, matching

**Owns:** profile, intake, intro offer, therapist profile, vetting admin endpoints, `GET /matches` and selection.  
**Does not own:** booking writes.

Encrypt the intake note. Run crisis detection. Reset vetting on therapist profile update. `GET /matches` calls the phase 4 matcher and, when configured, the Anthropic reorder behind an interface. Tests use a fake model.

**Done when:** integration tests cover intake encryption round-trip, crisis flag, vetting derivation including a failed step, match filtering (approved, dialect, price), and a model response that is not a permutation being ignored.

### Phase 6 — Scheduling and booking

**Owns:** availability, time off, busy blocks, slots from the database, intro book, book, cancel, reschedule.  
**Does not own:** live Stripe or PayPal. Use the `Gateway` interface from section 8.1. The dev implementation confirms the way today's missing `STRIPE_SECRET_KEY` path does. Stripe and PayPal implementations are phase 7. The booking service calls the registry with the requested or default gateway id and stores `payment_provider`. It does not import the Stripe or PayPal SDKs.

Daily is an interface. Tests use a fake that records `createRoom` calls. Credit order is implemented against package and subscription tables: if no credit row exists, the registry is asked to charge. Gift hold may call into the ledger; if phase 7 owns the ledger SQL, booking in this phase accepts an optional `GiftLedger` interface with a fake, and the real ledger is bound in phase 7.

**Done when:** tests cover slot rejection, selected-therapist enforcement, one live intro, late vs early cancel flags, availability overlap rejection, time-off cap, "bookings inside a new busy block are not cancelled", and a checkout that names `paypal` calling the fake registered as `paypal` rather than the Stripe fake.

### Phase 7 — Payments

**Owns:** the gateway registry, Stripe, PayPal, both webhooks, admin settings API, billing endpoints, gift ledger SQL, packages, subscriptions, manual payment quote, auto-renew sweep function (the cron route can call it in phase 9; the function and its tests land here).

Registry:

- Resolve credentials from `system_settings`, then from the environment.
- `GET /api/v1/billing/gateways` lists enabled ids and the default, with no secrets.
- `GET` and `PUT /api/v1/admin/settings` follow section 8.1. A test asserts a saved PayPal secret is absent from the GET body and from logs.
- Disabling the current default without choosing a new one returns `invalid`.

Stripe:

- Checkout, billing portal, Connect onboarding, and the current webhook events.
- Verify the signature on the raw body before JSON parse.
- Idempotent on the Stripe id via `payment_events`.

PayPal:

- Orders v2 for a single session, a package, and a priced group enrollment.
- Subscriptions for `care_monthly`, priced with the same sliding-scale integer the Stripe plan uses.
- `POST /api/paypal/webhook` verifies the PayPal transmission using the webhook id before it changes a booking.
- Capture and subscription activation confirm the same way a Stripe checkout completion does: one booking, payout split, Daily room, gift settle. A second delivery of the same PayPal id does not create a second booking.
- Refund uses the PayPal refund API. Therapist payout for a PayPal charge stays `owed`. It is not sent through Stripe Connect.

Payout split is written on the booking with `computePayoutSplit`. Gift credit does not reduce the therapist's share.

Dev with no enabled gateway still confirms bookings without a charge.

**Done when:** Stripe and PayPal webhook tests each replay one event twice without duplicating a booking; a settings test hides secrets; gift hold/settle/refund tests from `gift-ledger.test.ts` pass against Postgres; a fee test still sums to the price.

### Phase 8 — Care delivery

**Owns:** session token routes, messaging, progress, reports, groups.

Enforce the join window and participant checks. Encrypt message, mood, goal, and report fields. Audit on the two read paths. Report daily cap. Group capacity and pending-seat behavior. Care-team reply calls the notifier interface (phase 9 binds Resend/Twilio; tests use a fake and assert the payload has no message body).

**Done when:** a non-participant cannot mint a token; a shared-progress read writes exactly one audit row; a sixth report inside 24 hours returns `too_many`; crisis flag does not roll back the insert.

### Phase 9 — Outbound and calendars

**Owns:** Resend, Twilio, template renderer, ICS, OAuth start/callback, encrypted tokens, `GET /api/cron/reminders`, dev email gallery outside production.

Port the template **content rules** (no health context) and the two templates that send, plus the content-free support notice. Move the other template builders so `render` tests still cover every name in `src/lib/email/index.ts`, but do not call them from product flows.

Cron: bearer secret required; missing or wrong secret is 401; sends the 24h and 1h reminders once (columns `reminder24hSentAt` / `reminder1hSentAt`); then runs the auto-subscription sweep.

Calendar event title is exactly `RONAS session`.

**Done when:** a test feeds a message body into the notifier fake and asserts it does not appear; ICS output contains no clinical fields; cron is idempotent across two calls.

### Phase 10 — UI cutover

**Owns:** moving the Next app to `apps/web`, replacing server data access with the API client, Compose `web` service, deleting server-only backend deps from the web package.  
**Does not own:** new visual design, new copy, blog rewrites.

Steps:

1. Move `src/`, `messages/`, `public/`, Next config, `tsconfig`, eslint, postcss, and the web-related scripts into `apps/web`. Leave `docs/`, `deploy/`, `apps/api` where they are. Update `pnpm-workspace.yaml` if used.
2. Add `apps/web/src/lib/api.ts`: `apiFetch(path, init)` that attaches `X-Locale`. In the browser it sends `credentials: "include"` and, when an access token is held in memory for the tab, `Authorization: Bearer`. On the server it forwards the incoming `Cookie` header to `API_INTERNAL_URL`. Refresh uses `POST /api/v1/auth/refresh`.
3. Replace `auth-client` usage with the auth endpoints. Keep the same forms and i18n keys. Do not store the refresh token in `localStorage`.
4. Replace each server action call with the matching endpoint. Keep branching on `error`. Booking and plan screens send `gateway` from `GET /api/v1/billing/gateways` and offer every enabled gateway, not only Stripe.
5. Replace server-component query imports with `apiFetch` reads.
6. Delete from the web app: `src/db`, `src/lib/auth.ts`, `src/lib/stripe.ts`, `src/lib/daily.ts` server helpers, Drizzle, libSQL, Better Auth, the Stripe and Anthropic SDKs, server actions, and `src/app/api` routes that moved to Go. The Daily **browser** SDK stays. Blog content stays.
7. Add `/[locale]/admin/settings` to the existing admin shell. It edits the keys in section 8.1 through the admin settings API. Both message catalogs gain the new labels. Secret inputs are write-only. The page shows whether a secret is set. It never displays the stored secret.
8. `next.config` must allow the app to be served behind nginx (no hard requirement on port 3000 for browser URLs). Links use relative paths.
9. Dockerfile.web uses Next standalone output. nginx's `/` location proxies to `web:3000`. Compose still publishes only `127.0.0.1:8080`.
10. Root README gets a short "Run with Docker" section: copy env example, `docker compose up`, open `http://127.0.0.1:8080`, and the host-nginx example path.

Do not leave a second copy of `src/` at the repo root.

**Done when:** `pnpm --dir apps/web typecheck` and `pnpm --dir apps/web test` pass (i18n parity, blog, and any tests that remain UI-side). `pnpm --dir apps/web build` passes. No import of `drizzle-orm`, `better-auth`, or `@libsql/client` remains under `apps/web`.

### Phase 11 — Prove it

**Owns:** smoke evidence, doc updates, cleanup of stale root scripts.  
**Does not own:** new features.

- `docker compose up` from a clean volume, migrate, seed.
- `go test ./...` and the web test/build commands.
- Manual or scripted smoke, both `fa` and `en`, through `http://127.0.0.1:8080`:
  - client sign-up, intake, matches, select therapist, book (dev no-pay path is acceptable if no gateway is enabled), session page
  - with PayPal sandbox keys, a booking that selects `paypal` returns a PayPal approval URL and does not call Stripe
  - therapist sign-up blocked from therapist routes until TOTP is enabled
  - admin seed user opens vetting and sets a step
  - the same admin opens `/admin/settings`, enables PayPal, and the client billing gateways list updates
  - a gift code issued by that admin previews for the client
  - sign-out rejects the previous refresh token
- Update `CLAUDE.md` and `AGENTS.md` so they describe Go 1.26, Gin, GORM, PostgreSQL, JWT, the Stripe and PayPal registry, in-cluster nginx on `127.0.0.1:8080`, and `apps/web` + `apps/api`. Remove instructions that say the app 500s without `pnpm db:push` to Turso.
- Write the smoke notes into `PROGRESS.md`, including anything that could not be clicked and why.

**Done when:** those commands pass and the two agent docs no longer tell a future reader to use Better Auth, Drizzle, Turso, chi, sqlc, or Caddy.

## 11. Out of scope

- Migrating rows out of Turso.
- Jurisdiction and licensing filters beyond today's approved/dialect/price check.
- Sending the email templates that are preview-only today.
- PostHog, Sentry, Kubernetes, a separate worker service.
- Rewriting the visual design, the blog, or the message catalogs except where a call site must change.
- Neon, production DNS, and live Stripe or PayPal keys checked into the repo.
- PayPal Payouts as the therapist payout rail. Owed amounts are recorded; sending them is later work.
- Changing the platform fee, session length, package size, or Care plan price.

## 12. Risks the agent must not paper over

| Risk | What to do |
| --- | --- |
| Slot DST bugs | Port the existing tests before writing SQL that "fixes" slots |
| Webhook double delivery | Idempotency row in `payment_events` for both Stripe and PayPal, tested by replaying the fixture |
| Gift ledger races | Use a transaction and a conditional update on `remaining_cents`, same idea as `gift-ledger.ts` |
| JWT stuck in localStorage | Access token may be in memory for the tab. Refresh token is the HttpOnly cookie only. Server components forward `Cookie` to `API_INTERNAL_URL` |
| Password inside a token | Reject any claim set that includes `password` or `passwordHash` |
| Admin bypass copied by habit | Grep the Go module for `ADMIN_AUTH_DISABLED` and fail the phase if it appears |
| Logging a request body | Log route and status only. Do not log JSON bodies on intake, message, report, gift, or settings routes |
| Stale Drizzle migration used as DDL | Generate SQL from `CURRENT_STATE.md` section 6 and section 7 of this file, never from `0000_lethal_mandarin.sql` |
| GORM AutoMigrate in production | Startup must not call it. Schema changes are goose files |
| Host nginx bypassed | Compose binds `127.0.0.1:8080` only. Do not publish 8090, 3000, or 5432 |
