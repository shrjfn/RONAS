# Post-refactor audit

Run this once, after phases 0–11, in a fresh agent session. Copy from `PROMPT START` through `PROMPT END`.

The audit writes `docs/refactor/AUDIT.md`. It does not add product features, and it does not reopen gaps the refactor deliberately left in place.

PROMPT START

You are auditing the finished RONAS refactor. Phases 0 through 11 are already done. Your job is to prove the system is safe, fast enough for this product, structurally sound, and actually works. You are not here to redesign it.

## Authority

When two documents disagree, use this order:

1. The code and the tests that lock it.
2. `CLAUDE.md` and `AGENTS.md` (the shipped rules).
3. `docs/refactor/API_CONTRACT.md` (the HTTP contract).
4. `docs/refactor/PROGRESS.md` (what was claimed; a claim is not evidence).
5. `docs/refactor/ROADMAP.md` and `docs/refactor/CURRENT_STATE.md`.

`CURRENT_STATE.md` describes the old Next.js monolith. Do not treat it as the target. `ROADMAP.md` still says `AutoMigrate` is forbidden. That sentence is stale. The shipped rule, in `CLAUDE.md`, is: only `apps/api/internal/migrations` may call `AutoMigrate`; a migration never drops a column or edits a constraint that already shipped; a new change is a new migration. Judge the tree against the shipped rule.

## How to work

- Read `CLAUDE.md`, `docs/refactor/API_CONTRACT.md`, and `docs/refactor/PROGRESS.md` before you grep.
- Every finding needs a file path, and a command, test name, or request that shows it. "Looks fine" is not a result.
- Run the commands. If a command cannot be run, record that as a finding with severity `blocked`, not as a pass.
- Fix a defect only when it breaks a rule in this prompt. The fix is the smallest change that restores the rule, plus a test that fails without the fix. Do not widen the product. Re-run the failed check after the fix.
- Do not log or paste secrets, tokens, gift codes, intake text, message bodies, or passwords into `AUDIT.md` or into the chat. Refer to them as "the configured access secret" or "a fixture ciphertext".
- Known gaps are not failures. List them under Accepted, and do not "fix" them:
  - Matching does not filter by client jurisdiction or `licenseCountry`.
  - Email templates other than `session-reminder`, `new-message`, and the content-free support notice are rendered and not sent.
  - PayPal charges record the therapist share as `owed`. There is no PayPal Payouts call.
  - There is no Playwright suite. The smoke in this audit is the end-to-end check.
  - A therapist application draft may sit in `sessionStorage` for that tab. Tokens, passwords, and gift codes may not.

## Report

Write `docs/refactor/AUDIT.md` with:

- Date, git revision (`git rev-parse --short HEAD`), and the commands you ran.
- A table: `id`, `severity` (`blocker`, `high`, `medium`, `note`), `area`, `evidence`, `status` (`open`, `fixed`, `accepted`).
- A short "What passed" section. Name the check, not a feeling.
- Accepted gaps, copied from the list above, plus any you confirmed still hold.
- If you fixed something, the test name that now covers it.

`blocker` means a privacy leak, an auth bypass, money that does not add up, a published database port, or a flow a signed-in user cannot finish. `high` means a rule in `CLAUDE.md` is broken but the happy path still runs. `medium` means a real gap a later change could trip over. `note` means something a reader should know that is not a defect.

## 1. Gates

From the repo root, with `go` on `PATH` and pnpm via `corepack pnpm` if `pnpm` is missing:

- `go test -count=1 ./...` in `apps/api`. A cached pass does not count. `-count=1` is required.
- `corepack pnpm --dir apps/web test`, `typecheck`, `lint`, and `build`.
- `go vet ./...` in `apps/api`.
- Confirm `apps/api/go.mod` says `go 1.26`. The router imports are Gin. The database handle is GORM. There is no `sqlc` and no chi router in `apps/api`.

A failing test is a `blocker` until it is fixed or you show it is an intentional `t.Skip` with a reason that matches an accepted gap. A skipped business-rule test is a `high` finding.

## 2. Edge

Read `deploy/docker-compose.yml`, `deploy/nginx/nginx.conf`, and `deploy/nginx/host.example.conf`.

- The only published port is `127.0.0.1:8080:8080` on the nginx service. `5432`, `8090`, and `3000` are not in any `ports:` list. If `docker compose ps` is available, confirm the running project matches the file. A published Postgres port is a `blocker`.
- nginx sends `/healthz` and `/api/` to `api:8090`, and `/` to `web:3000`.
- `/api/stripe/webhook` and `/api/paypal/webhook` set `proxy_request_buffering off` and do not rewrite the body or the URI.
- `client_max_body_size` is 2m. `server_tokens` is off.
- The host example proxies to `127.0.0.1:8080` and sets `X-Forwarded-Proto`. Compose does not install host nginx.
- `APP_ENV=production` refuses to start without `DATA_ENCRYPTION_KEY`. JWT access and refresh secrets are required, at least 32 characters, and different from each other. Dev defaults in the compose file are obvious local strings; they must not be used when `APP_ENV=production`. A production path that accepts the compose dev secrets is a `blocker`.

Bring the stack up from a clean volume only if it is not already healthy (`docker compose -f deploy/docker-compose.yml up -d --build`). `curl -sf http://127.0.0.1:8080/healthz` returns `{"ok":true}`. Then prove `127.0.0.1:5432`, `:8090`, and `:3000` refuse a TCP connection.

## 3. Identity

Read `apps/api/internal/auth`, `apps/api/internal/platform/jwt`, `apps/api/internal/platform/password`, and `apps/api/internal/platform/authz`.

- Passwords are argon2id (`$argon2id$`) in `account.password`. A decoded access JWT, refresh JWT, and `typ=2fa` challenge contain `sub`, `role` or `typ`, `exp`, `jti`, and for access tokens `twoFactor`. They do not contain a password, a hash, an email, a phone, or a name.
- Access TTL is 15 minutes. Refresh TTL is 7 days. Challenge TTL is 5 minutes. Access and refresh use different HMAC secrets. `alg` is HMAC-SHA256. A token with `alg=none`, a wrong secret, or the wrong `typ` is rejected.
- Refresh rotation revokes the presented `jti`. Presenting that `jti` again revokes the family. Sign-out and password reset revoke refresh tokens for that user.
- Cookies `ronas_access` and `ronas_refresh` are `HttpOnly`, `Path=/`, `SameSite=Lax`, and `Secure` when the public origin is https. The refresh token is not in `localStorage` or `sessionStorage`. Grep `apps/web` for both.
- Therapist routes reject an access token whose `twoFactor` claim is false, even if `two_factor_enabled` is true on the row and the UI would have redirected. Admin routes accept `role=admin` and `role=super_admin` only. There is no `ADMIN_AUTH_DISABLED` under `apps/` or `deploy/`.
- Sign-up cannot store `role=admin` or `role=super_admin`. A caller-supplied role other than `therapist` becomes `client`.
- Forgot-password and reset use the same error code for unknown and expired tokens. Reset tokens are stored hashed, single use, and are not JWTs.
- `GET /api/cron/reminders` compares `CRON_SECRET` in constant time. An empty secret rejects every caller. A user JWT is not a cron credential.
- The web proxy (`apps/web/src/proxy.ts`) refreshes when `ronas_refresh` is present and `ronas_access` is not, single-flight per refresh token, and writes both `Set-Cookie` values onto the response. A bug that drops one `Set-Cookie` will revoke the refresh family on the next request. Trace that path.

## 4. Super admin

Read `apps/api/internal/superadmin` and `apps/api/internal/domain/roles`.

- At most one `role=super_admin`, enforced by a partial unique index, not only by application code.
- The account is created and updated only from `SUPER_ADMIN_EMAIL` and `SUPER_ADMIN_PASSWORD` at startup. Both empty skips it. A bad value or an email that belongs to someone else stops startup and does not promote that user.
- Password minimum 12. Changing it revokes that account's refresh tokens.
- No route, including ones the super admin calls, may change that account: password reset, email verification, two-factor, calendar, profile. The response is `protected_account` / 403 via `RequireUnprotected`. `TestSuperAdminIsNotChangeableThroughAnyRoute` still sweeps the routes. If a new mutating route is missing from that sweep, that is a `high` finding; add it to the sweep rather than inventing a new feature.
- The super admin can call admin routes and cannot book, message as a client, or open therapist tools.

## 5. Authorization sweep

Walk every Gin route registered from `apps/api/cmd/api`. For each route record: method, path, who may call it, and the test that proves a stranger gets `unauthorized` or `not_found`.

Pay particular attention to:

- A client can book only `selected_therapist_id`, and only an open slot the server recomputes.
- Booking, message, progress, and report ids from another user are `not_found`, not `forbidden`, so existence does not leak.
- Session and group-session tokens require the participant check and the join window (15 minutes before start through 15 minutes after end).
- Shared progress requires the selected therapist and `share_progress_with_therapist=true`, and writes one `progress.view` audit row.
- Care-team thread reads require admin or super admin, write one `messages.read` row, and mark read in the same transaction.
- `GET /api/v1/admin/settings` never returns a secret. `PUT` encrypts secrets with the `v1:` layout. The audit row `settings.update` stores key names only.
- `GET /api/v1/billing/gateways` returns ids and the default only.
- Calendar OAuth tokens and the ICS feed: the feed title is exactly `RONAS session` and the body has no clinical field. Disconnect deletes only the caller's row.

A route with no negative test is a `medium` finding unless the handler is obviously public (`/healthz`, webhook signature checks, ICS by unguessable token).

## 6. Privacy and crypto

- Grep API logs and the slog redaction handler. A test or a manual request that posts an intake note, a message, a gift code, and an email must not leave those strings in log output. Webhook handlers must not log the raw body.
- Ciphertext for intake, mood, goals, messages, reports, calendar tokens, and gateway secrets is `v1:` plus base64(12-byte IV, 16-byte tag, ciphertext), AES-256-GCM, key = SHA-256 of `DATA_ENCRYPTION_KEY`. Decrypt rejects any other prefix.
- Notifications (Resend, Twilio, ICS, Google, Outlook) carry time, a link, or a reference. A reflection or payload test fails if a message body field is added to a notifier struct.
- The dev email gallery is 404 when `APP_ENV=production`.
- `apps/web` has no `DATABASE_URL`, Stripe secret, PayPal secret, or `DATA_ENCRYPTION_KEY`. Its env example contains `API_INTERNAL_URL` only.
- Search `apps/web` for `drizzle-orm`, `better-auth`, `@libsql/client`, `"use server"`, and `src/app/api`. None of those belong in the web app.

## 7. Money and gateways

Read `apps/api/internal/billing` and `apps/api/internal/integrations`.

- Booking, package, subscription, and group-join code call the registry. They do not import `stripe-go` or the PayPal client. A test that bypasses the registry is a `high` finding.
- Amounts are integers. There is no `float32` or `float64` holding money. PayPal's decimal string is built at the HTTP edge and rejected when it is not a whole number of cents.
- Platform fee is 2500 bps, `floor`, remainder to the therapist, and `fee + payout = price`, including when a gift covers part of the charge. The gift does not reduce the therapist share.
- Stripe and PayPal webhooks verify the signature on the raw body before any row changes. Replaying the same event id does not create a second booking (`payment_events`).
- A PayPal-funded therapist share stays `owed` and is not sent through Stripe Connect.
- `dev` is not registered when `APP_ENV=production`.
- Seed defaults: Stripe and manual on, PayPal off, default `stripe`, until an admin changes settings.
- Gift codes use the alphabet and Persian-digit folding from the domain package, are never logged, and the ledger updates `remaining_cents` with a conditional write inside a transaction.

## 8. Clinical safety

- Crisis detection: keywords first; no API key means keywords only (a miss returns false); classifier error, empty content, or uncertain JSON returns true; a true flag does not roll back the write.
- Vetting order and derived status are pure functions. Saving a therapist profile resets vetting. The model does not approve anyone.
- Matching keeps a model id list only when it is a permutation of the already-filtered candidates. The filter is approved, dialect, and price cap. No jurisdiction filter (accepted gap). The prompt to the model has no client name, email, or phone.
- Free-text client surfaces in the web app still render the crisis notice in both locales. `i18n-parity` covers the keys.

## 9. Performance and data integrity

This product is a therapy practice, not a feed. Judge queries against that. A missing index on a table that is read per booking or per message thread is `medium`. An unbounded `SELECT` of ciphertext rows without a limit on an admin list is `high` if a care-team inbox can grow without bound and the handler loads every message body.

Check:

- Hot filters have an index: bookings by client, therapist, and `starts_at`; messages by thread and time; gift code; refresh `jti_hash`; `payment_events (provider, external_id)`; group membership pair; calendar connection pair.
- Slot search and booking cancellation take locks in a stable order (client before therapist) and do not hold them across a Stripe or PayPal HTTP call.
- Report cap and group capacity use a transaction (advisory lock or equivalent) so two parallel requests cannot both pass the cap. The existing race tests must still be in the suite and must not be skipped.
- Webhook fulfilment and the idempotency insert commit in one transaction.
- GORM preloads on the booking and thread reads are bounded. Flag an N+1 that runs one query per message or per booking on the dashboard path.
- The cron claims `reminder_24h_sent_at` / `reminder_1h_sent_at` before sending, so two overlapping calls do not double-send.
- nginx `worker_connections` and the API database pool are left at sane defaults. Do not tune them in this audit unless a check shows a leak (a pool that grows without limit, or a handler that starts a goroutine per request and never finishes).
- Recurring sessions step local calendar +7 days in the therapist zone, not `+168h`. DST cases for Los Angeles, London, Dubai, and Tehran still run in `go test`.

Do not add caches, queues, or a second service.

## 10. Codebase shape

- `cmd/api` and `cmd/seed` wire dependencies. Business rules are not in `main`.
- `internal/domain/*` does not import Gin or GORM.
- `AutoMigrate(` appears only under `apps/api/internal/migrations`. The existing source test that enforces this still passes.
- A shipped migration file is not edited to change meaning. A later migration adds the change.
- HTTP handlers map errors to the `{ "ok": false, "error": "<code>" }` envelope. The web client branches on `error`.
- No `init()` reads the environment for a secret.
- Dead copies of the old app are gone: no `src/` at the repo root, no second Drizzle schema used at runtime.

## 11. Clockwork smoke

Through `http://127.0.0.1:8080` only, in both `fa` and `en`. Use the browser if one is available. Do not call internal container ports. Record each step as pass or fail. A step you did not click is `blocked`, not pass.

- Client sign-up, intake, matches, select a seeded therapist, book on the dev path when no live gateway key is set, open the session page inside the window.
- `fa` document is `dir=rtl`. The locale switcher reaches `en`. A layout that uses physical `ml-` / `mr-` / `left` / `right` for a screen you touched is `medium`.
- Therapist without 2FA receives `unauthorized` from a therapist route. After TOTP, availability loads.
- Seeded admin opens vetting, sets a step, issues a gift code, and the client preview does not echo the code into logs.
- Admin settings: enable PayPal with a dummy secret, GET settings does not contain that secret, the client gateway list updates, and clearing the secret falls back to env.
- Sign-out, then reuse the old refresh cookie, and expect rejection.
- Super admin, if configured in this environment, can open an admin page and cannot change its own password through the API. If it is not configured, say so and do not invent credentials.

If the stack was already up from section 2, reuse it. Do not wipe the volume if it holds data you did not create, unless you started from `down -v` yourself at the beginning.

## 12. Stop

Update `AUDIT.md` with the final table. Do not start a new feature. Do not edit `ROADMAP.md` to hide a finding. If the only failures are accepted gaps, say the audit passed with those gaps.

PROMPT END
