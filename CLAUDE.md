# CLAUDE.md — RONAS

RONAS is an online mental-health therapy platform for the Persian-speaking diaspora: licensed Persian-speaking therapists, timezone-native scheduling, encrypted (not end-to-end) video sessions that are never recorded, and GDPR-aligned privacy. Product requirements live in `prd.md` — read it before building any feature; the business plan source is `Online therapy.pdf`.

**Before writing any UI, read `RULES.md` (hard design invariants + pre-merge checks) and `SKILLS.md` (how to build a screen here).** The design system itself lives in `apps/web/src/app/globals.css`.

The Go + PostgreSQL refactor is finished. `docs/refactor/` holds its history: `ROADMAP.md` (decisions and parity rules), `API_CONTRACT.md` (every endpoint), `PROGRESS.md` (what each phase did and the smoke results), and `CURRENT_STATE.md` (the pre-refactor app, which is history and not a guide to the code today). `apps/api/README.md` has the API commands.

## Layout

```text
apps/web/     Next.js UI (App Router, next-intl, Tailwind). No database, no secrets, no business rules.
apps/api/     Go API. One modular monolith, JSON over HTTP. Owns every rule, the database, and every vendor call.
deploy/       Dockerfile.api, Dockerfile.web, docker-compose.yml, nginx/nginx.conf, nginx/host.example.conf
docs/refactor/
```

## Stack

- **API:** Go 1.26 (`go 1.26.0` in `apps/api/go.mod`), **Gin** for HTTP, **GORM** on **PostgreSQL 16**. The schema is owned by the `apps/api/internal/migrations` package. Migrations are versioned (`00001`, `00002`, ...) and recorded in the `schema_migrations` table; `Up` runs the missing ones in order, in one transaction under an advisory lock. A migration hands the GORM models in `internal/model` to `AutoMigrate`, then applies foreign keys, CHECK constraints, and comments with idempotent helpers. No other package may call `AutoMigrate`. It never drops anything or changes an existing constraint, so a removal, a rename, or a changed CHECK is a new migration, and a shipped migration is never edited. Model tags carry the column types, defaults, and indexes. IDs are `uuid`.
- **Auth:** **JWT** access tokens (15 min, HMAC-SHA256) and refresh tokens (7 days, a separate secret, rotated on every use, reuse revokes the family). Passwords are **argon2id** hashes in `account.password`; a hash or password never appears in a token. Tokens travel as the HttpOnly cookies `ronas_access` and `ronas_refresh` and as `Authorization: Bearer`. TOTP (`pquerna/otp`) with backup codes, each TOTP code accepted once (`two_factor.last_used_step`); **therapist and admin routes need a token with `twoFactor: true`** (a staff token without it gets 403 `two_factor_required`, and the web admin layout sends the caller to `/security`). Every admin route also names an ACL permission through `authz.RequirePermission` (keys seeded by migrations 00004 and 00008; the default `admin` role holds all of them, an assigned custom role holds exactly its own). Only `/admin/overview` and `/admin/me/permissions` are open to every two-factor staff token. Creating, changing, or deleting a staff account also needs `roles:manage`. There is no admin bypass. Routes any participant may call (one booking, a session token, groups, calendar) use `authz.RequireParticipant`, which still refuses a therapist token without `twoFactor`. Sign-in, password reset, and gift-code previews are throttled per account (`platform/ratelimit`, in memory, one API replica) and nginx limits auth POSTs per address.
- **Super admin:** one protected account (`role=super_admin`, at most one row, enforced by a partial unique index) created and kept in sync by the API at every startup from `SUPER_ADMIN_EMAIL` and `SUPER_ADMIN_PASSWORD` (`internal/superadmin`). It has the admin routes and nothing else. It enrols its own TOTP factor at `/security` like any account (admin routes need it), and startup keeps that factor; `SUPER_ADMIN_RESET_TWO_FACTOR=true` for one restart removes it and ends its sessions. Apart from two-factor, no route may change it, even for its own session: password reset and email verification, calendar feed and connections, and the profile routes all refuse it (`protected_account`, 403, through `authz.RequireUnprotected` and `roles.IsProtected`). Sign-up can never assign the role. Rotate it by changing the environment and restarting, which also ends its sessions. A new route that changes an account row must refuse a protected caller; `TestSuperAdminIsNotChangeableThroughAnyRoute` sweeps every route.
- **Web:** Next.js 16 (App Router) + React 19 + TypeScript strict, **Tailwind CSS v4**, **next-intl** (`fa`, `en`). Server components by default; client components only when interactive. All data comes from the API through `apps/web/src/lib/api.ts` (`apiFetch`). There are no server actions and no route handlers that touch data. `src/proxy.ts` refreshes the access cookie when only the refresh cookie is present.
- **Payments:** a **gateway registry** in `apps/api/internal/billing`. **Stripe** (`stripe-go`) and **PayPal** (Orders v2 and Subscriptions over plain REST) are real implementations beside **manual** bank transfer (the app shows the bank details from `payments.manual_details` and the booking reference; email for questions; no WhatsApp) and a **dev** gateway that only exists outside production. Booking code asks the registry for a gateway id and never imports Stripe or PayPal. Credentials resolve from `system_settings` (secrets are `v1:` AES-256-GCM) and then from the environment, at call time. Admins enable gateways, pick the default, and save secrets at `/[locale]/admin/settings`. `GET /api/v1/billing/gateways` lists what clients may use and never returns a secret. Webhooks (`/api/stripe/webhook`, `/api/paypal/webhook`) verify the signature on the raw body and are idempotent through `payment_events`.
- **Integrations (all behind interfaces, with fakes in tests):** Daily.co (rooms and tokens are created only in the API), Resend and Twilio (no-ops when unset), Anthropic (matching reorder with `claude-sonnet-5`, crisis classifier with `claude-haiku-4-5`), Google and Outlook calendars.
- **Edge:** Compose runs **nginx** inside the stack and publishes exactly one port, **`127.0.0.1:1090`** (nginx listens on 8080 inside the stack). `/api/*` and `/healthz` go to `api:8090`; everything else goes to `web:3000`. Postgres, the API, and Next are never published. The nginx already on the host terminates TLS and proxies to `127.0.0.1:1090` (`deploy/nginx/host.example.conf`). Do not publish 5432, 8090, or 3000; `TestComposePublishesOnlyTheLoopbackEdgePort` enforces it.

## Commands

```bash
# Whole stack (from the repo root)
docker compose -f deploy/docker-compose.yml up -d --build
curl -sf http://127.0.0.1:1090/healthz
# migrate and seed (Postgres is not published, so run the API image's binaries)
docker compose -f deploy/docker-compose.yml run --rm --no-deps --entrypoint /usr/local/bin/migrate api
docker compose -f deploy/docker-compose.yml run --rm --no-deps --entrypoint /usr/local/bin/seed \
  -e SEED_ADMIN_EMAIL -e SEED_ADMIN_PASSWORD api
docker compose -f deploy/docker-compose.yml down -v   # wipe the dev database
deploy/backup/pg-backup.sh backup   # encrypted pg_dump; see deploy/backup/README.md

# API (apps/api)
go test ./...          # integration tests start their own Postgres; needs no Compose
go run ./cmd/migrate   # needs DATABASE_URL
go run ./cmd/seed      # needs DATABASE_URL, SEED_ADMIN_EMAIL, SEED_ADMIN_PASSWORD

# Web (repo root; pnpm workspace)
pnpm dev
pnpm lint
pnpm typecheck
pnpm test              # vitest
pnpm build             # must pass before committing
```

Seed gives four approved therapists (dev password `password1234`, 2FA off), one admin from `SEED_ADMIN_*`, and the default gateway rows (Stripe and manual on, PayPal off, default `stripe`). With no Stripe key set, a Stripe-default booking confirms on the dev path with no charge.

Environment names are in `apps/api/.env.example` (the API) and `apps/web/.env.example` (`API_INTERNAL_URL`, and `SITE_URL` for the sitemap, robots, and canonical links). The API refuses to start without `DATABASE_URL`, and `JWT_ACCESS_SECRET` and `JWT_REFRESH_SECRET` (at least 32 characters, different). `APP_ENV=production` makes `DATA_ENCRYPTION_KEY` mandatory. `SUPER_ADMIN_EMAIL` and `SUPER_ADMIN_PASSWORD` (at least 12 characters) go together: both empty skips the super admin with a warning, and a bad value or an email that another account uses stops startup. Do not commit secrets; real `.env` files are ignored.

## Conventions

- Package manager is **pnpm**, Node 22+. Path alias `@/*` → `apps/web/src/*`. Web feature folders are `apps/web/src/features/<feature>/components`; logic that is a rule lives in Go, not in the web app.
- Go layout: `cmd/*` wires dependencies and contains no rules. `internal/domain/*` are pure rule packages (no Gin, no GORM). `internal/platform/*` is config, logging, database, HTTP, crypto, JWT, authz. No `init()` that reads secrets. Exported errors are sentinel or typed values that the HTTP layer maps to the response strings.
- HTTP shape: `{ "ok": true, ...camelCase fields }` or `{ "ok": false, "error": "<code>" }`. The UI branches on `error` (`unauthorized`, `invalid`, `no_profile`, `not_found`, `too_many`, `already_covered`, `payment_failed`, `gateway_unavailable`, and so on), not on the status code. A row the caller may not see is `not_found`. Webhooks and the cron route do not use this envelope.
- Every request body is validated in the API with the limits in `API_CONTRACT.md`. Never trust client input, and mirror the limits in the web form only for friendlier errors.
- All timestamps are stored UTC in `timestamptz`. Slot and recurring math uses the therapist's IANA zone, and a recurring step is **local +7 days**, never `+168h`. JSON carries `startsAtMs` as epoch milliseconds and other times as RFC3339 UTC. Convert for display with `Intl` only at the edge.
- Money is **integer minor units** with an explicit currency column. Never a float, in Go, SQL, JSON, or TypeScript. PayPal's decimal string is built only at the HTTP edge. The platform fee is 2500 bps and the parts sum to the price (the admin pricing screen shows it read-only). Gift credit does not reduce the therapist's share.
- One price source: RONAS sets the session price (the active single-session plan); a therapist's own `session_price_cents` is only a fallback. Tier discounts and match caps come from `pricing.Tiers` (`internal/pricing`, the admin settings over the defaults), and every charge, quote, and the matching filter must use it, never `ApplySlidingScale` or a constant, so the price shown is the price charged. The package discount is the active package plan's `discount_bps`.
- Logging is `log/slog` with the redaction handler. Log request id, route, status, duration, and a stable error code only. Ten or more 5xx answers in 5 minutes log an `alert` line and email `OPS_ALERT_EMAIL` (or `SUPPORT_EMAIL`) with route patterns and codes only, at most every 30 minutes (`platform/alerting`). The web app logs one JSON `request_error` line per server error (`src/instrumentation.ts`: route pattern and digest, never the path or message), and `[locale]/error.tsx` shows the digest as the reference.

## i18n & RTL — Persian is a first-class locale, not a translation

- Every user-facing string goes through `next-intl` message catalogs (`apps/web/messages/fa.json` and `en.json`). No hardcoded UI strings, including aria-labels and error messages. `i18n-parity.test.ts` fails when the catalogs drift.
- The browser gets only the messages its route's client components use: the root layout ships `PUBLIC_NAMESPACES`, and each route folder's `layout.tsx` wraps its pages in `<ScopedMessages route="...">` (`src/i18n/client-messages.ts`). An entry is a namespace or a key path (`Landing.pricing`); public pages ship only the keys the header, menu, and pricing cards call (under 6 KB, tested). A client component always names its namespace (`useTranslations("X")`) and should call literal keys: `client-messages.test.ts` walks every page's imports and fails when a called key is not shipped, and a key it cannot read (built from a variable, or `t` passed to a helper) needs the whole namespace. A new route folder with client components gets a layout and an entry. The localized 404 is embedded in every page's React payload, so keep it light (no footer).
- Show dates and times only through `dateFormatter` / `formatDate` (`src/lib/dates.ts`): `Intl`'s Persian data reverses a weekday-plus-year date and joins with a Latin comma. A test fails on `new Intl.DateTimeFormat(locale` anywhere else. Admin enum values render through `enumLabel` (`features/admin/enum-labels.ts`), never raw.
- Public pages set a title (the root layout's template adds the brand) and `localizedAlternates` (`src/lib/metadata.ts`); signed-in route layouts export `PRIVATE_METADATA` (noindex). `app/sitemap.ts` lists the public paths; `app/robots.ts` disallows the signed-in ones. Unknown paths render the localized `[locale]/not-found.tsx`.
- Use **CSS logical properties** (`ms-*`, `me-*`, `ps-*`, `text-start`) — never `ml-*`/`mr-*`/`left`/`right` — so layouts mirror under `dir="rtl"`. The `fa` document is `dir="rtl"`.
- Persian text renders in **Vazirmatn**; format dates and numbers with `Intl` under the active locale (Persian digits).
- Test both locales when touching UI; RTL breakage is a release blocker.

## Privacy & safety — treat every client record as sensitive health data

- **Never log** session content, mood entries, intake answers, message or report bodies, gift codes, emails, phone numbers, IPs, tokens, or any secret. Notifications carry times, links, and references only. Calendar events and the ICS feed are titled exactly `RONAS session` and carry no clinical field. The feed token is stored only as a SHA-256 hash (`user.calendar_token_hash`), shown once when made, replaceable and revocable, and a password reset turns it off.
- Client-therapist content (intake note, messages, mood, goals, reports) is encrypted at rest with the `v1:` AES-256-GCM layout. Therapist reads of shared progress and care-team thread reads write an audit-log row.
- Video: no recording by default; Daily rooms are private, tokenized, and created server-side only. A session token is minted only for a participant, inside the join window.
- **Crisis scope:** the platform is not a crisis service. Any surface accepting free-text from clients keeps the localized emergency-resources component reachable (`CrisisNotice`, which shows the country's emergency number and crisis lines from `features/safety/crisis-resources.ts`; every number there needs clinical sign-off). Crisis detection **fails open**: keywords first; no API key means keywords only; a classifier error or uncertainty returns true; a crisis flag never blocks or rolls back the write. Every flag opens a safety follow-up (`internal/safety`, `/admin/safety`, permissions `safety:read` and `safety:manage`) and sends staff a content-free alert; that step's own failure is only logged.
- **Consent and data rights:** sign-up needs `terms` and `age_18` consent (`internal/consent`, table `consent_events`, append-only, stamped with `consent.Version`); a client's health-data writes need a current `health_data` consent (`RequireHealthData`, 403 `consent_required`). Clients withdraw or give it, download everything (`GET /me/export`), and delete the account (`POST /me/delete`, `internal/privacy`) under Settings → Your data. `DELETE /admin/users/:id` runs the same erasure (`privacy.EraseAccount`) for any role: personal data goes, bookings, payments, and audit rows stay. Never hard-delete a `user` row. A new route that stores client health content must sit behind the consent gate and be added to the export and the deletion. The privacy notice, terms, and imprint (`features/legal/content`) are drafts: operator details and open decisions are placeholders in `operator.ts`, and the draft banner stays until counsel sets `LEGAL_REVIEWED`. Bump `consent.Version` when the texts change materially.
- Therapy approaches (`onboarding.Approaches`, max 6) are listed by therapists and shown to clients with plain-language explanations (`Onboarding.approaches` in the catalogs); those explanations, like the crisis numbers, need clinical sign-off. Approaches are never scored or sent to the model.
- **Vetting and licensing rules are deterministic code, never AI decisions.** Vetting steps and the derived status are pure functions, and a therapist profile edit (or an admin change to the licence fields) resets vetting. Credentials pass only with a licence document on file (`internal/documents`, encrypted, every reviewer read audited), and final approval needs a second reviewer (`vetting.CheckDecision`). No route or form sets a vetting status directly.
- **Admin audit:** `audit.Mutations` records every successful admin change (method, route pattern, record id, actor; never the body); the log is at `/admin/audit` (`audit:read`). A new admin route is covered automatically if it lives under `/api/v1/admin/`. The Claude matching step only reorders therapists that already passed the approved, dialect, and price filter, and a model answer that is not an exact permutation is ignored.
- No client PII to third-party analytics.

## Testing expectations

- API: `go test ./...` must pass. Scheduling logic is tested against DST transitions and cross-timezone cases (Los Angeles, London, Dubai, Tehran). Stripe and PayPal flows run against fake HTTP servers and replay each webhook twice to prove one booking. Payout-split, pricing, package, and gift-ledger math have dedicated tests, and a test that skips the gateway registry fails review. Do not skip a test to make a phase pass.
- Web: `pnpm test`, `pnpm typecheck`, and `pnpm build` pass.
- CI (`.github/workflows/ci.yml`) runs gofmt, vet, and `go test`, migrations twice on an empty Postgres 16, web typecheck, lint, vitest, and build, and `nginx -t`. Lint blocks: a client screen that loads data on mount uses `useLoader` (`src/lib/use-loader.ts`) rather than calling a setState-ing fetch from an effect (`react-hooks/set-state-in-effect`).
- E2E automation is **not set up** (no Playwright). Until then, verify flows by smoke-testing the Compose stack through `http://127.0.0.1:1090` in both `fa` and `en`. The last recorded smoke is in `docs/refactor/PROGRESS.md`.
