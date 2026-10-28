# RONAS audit

Date: 2026-10-28
Revision: not recorded. Git commands were not run during this audit, so there is no commit hash. The working tree was on branch `main` (read from `.git/HEAD`) and carried the uncommitted refactor.
Scope: `docs/refactor/AUDIT_PROMPT.md`, sections 1 to 12.

Authority order used: code and tests, then `CLAUDE.md`/`AGENTS.md`, then `API_CONTRACT.md`, then `PROGRESS.md`, then `ROADMAP.md`/`CURRENT_STATE.md`. The `ROADMAP.md` sentence that forbids `AutoMigrate` is stale. The shipped rule is that only `internal/migrations` may call it, and that holds (checked by `source_test.go`).

## Verdict

The audit **did not pass clean**. One blocker and several high findings were found and fixed in this pass, each with a test. Three findings stay **open** (A-09, A-10, A-11) and are listed below. None of the open findings is a data-exposure bug in the current routes. Every accepted gap from the prompt is unchanged.

## Commands run

```text
# API (apps/api)
gofmt -l .
go vet ./...
go test -count=1 ./...            # integration tests start their own Postgres

# Web (repo root)
corepack pnpm --dir apps/web test
corepack pnpm --dir apps/web typecheck
corepack pnpm --dir apps/web lint
corepack pnpm --dir apps/web build

# Stack
docker compose -f deploy/docker-compose.yml up -d --build
docker compose -f deploy/docker-compose.yml ps
curl -sf http://127.0.0.1:8080/healthz
docker compose -f deploy/docker-compose.yml run --rm --no-deps --entrypoint /usr/local/bin/migrate api
docker compose -f deploy/docker-compose.yml run --rm --no-deps --entrypoint /usr/local/bin/seed api
# a PowerShell script drove the HTTP smoke through http://127.0.0.1:8080 (58 checks); it lives in %TEMP%, not in the repo
# the browser smoke used the Cursor IDE browser against http://127.0.0.1:8080
```

## Findings

| id | severity | area | evidence | status |
| --- | --- | --- | --- | --- |
| A-01 | blocker | Edge | `deploy/docker-compose.yml` published Postgres on a host port. The rule is one published port, `127.0.0.1:8080`. Removed the `ports` block from `postgres`. | fixed |
| A-02 | high | Identity | `APP_ENV=production` accepted the public local-dev JWT secrets that Compose uses as defaults. `ValidateAuth` now refuses both values in production. | fixed |
| A-03 | medium | Edge | The `api` service required a `.env` file, so a fresh checkout could not start. `env_file` is now `required: false` and the JWT and base-URL values use `${VAR:-default}`. | fixed |
| A-04 | high | Money and gateways | The registry registered the `dev` gateway whatever `allowDev` was. `Register` now ignores `GatewayDev` when `allowDev` is false, which is the case in production. | fixed |
| A-05 | medium | Codebase shape | `giftledger_test.go` held a skipped test. The skip is removed and the rule is covered by the phase 7 gift integration subtests. | fixed |
| A-06 | high | Privacy | The access log and the panic recovery logged the raw request path. `/api/calendar/:token` would write the ICS token to the log. Both now log the route pattern (`FullPath`, or `unmatched`). | fixed |
| A-07 | medium | Authorization | `POST /api/v1/bookings/:id/cancel` answered `too_late` before checking the caller, so a stranger learned whether a booking had started. A missing row and a non-participant are now both `not_found`, and the participant check comes first. `API_CONTRACT.md` records the change. | fixed |
| A-08 | note | Authorization | There was no test that walks every route against every caller class. `TestEveryRouteEnforcesItsGate` now does. | fixed |
| A-09 | high | Identity | No rate limit or lockout on `sign-in`, `two-factor/verify`, `password/forgot`, `password/reset`, or `email/verify`. A TOTP code can be guessed online within its challenge window. A fix needs a store (table or memory) and a policy decision, which is beyond a smallest-change fix. | open |
| A-10 | medium | Performance | `GET /api/v1/admin/threads` has no limit or pagination. | open |
| A-11 | medium | Performance | A message thread returns the oldest 200 messages. Past 200, the newest are not reachable. Needs a cursor or newest-first paging. | open |
| A-12 | medium | Edge | nginx and Next set no security headers (CSP, `X-Content-Type-Options`, `Referrer-Policy`, frame protection). The API sets `Cache-Control: no-store` on `/api/v1`. | open |
| A-13 | note | Money | `SessionPriceCents` in the therapist-profile request is a `*float64`. It is only a decode type: `ParseNonNegativeCents` rejects NaN, infinity, negatives and fractions, and the stored value is an integer. No float is stored or returned as money. | accepted |
| A-14 | note | Money and gateways | PayPal ran against fake HTTP servers only. No PayPal sandbox account was used, so the live base URL and webhook verification path are not proven against PayPal. | accepted |
| A-15 | note | Smoke | The inside-window session page (the Daily room) was not opened. There is no Daily key in the stack, and the booking was in the future. Outside the window the page shows the "opens 15 minutes before" message and the crisis notice. | accepted |
| A-16 | note | Smoke | `fa` UI steps that were not clicked are `blocked` (see the smoke table). | accepted |
| A-17 | note | Gates | Revision not recorded (see top). | accepted |

A-09, A-10, A-11 and A-12 are open items for the owner, not accepted gaps. A-09 is the one to schedule first.

## Fixes and the tests that cover them

| id | test | where |
| --- | --- | --- |
| A-01 | `TestComposePublishesOnlyTheLoopbackEdgePort` | `internal/platform/config/deploy_test.go` |
| A-02, A-03 | `TestProductionRefusesTheComposeDevSecrets` | `internal/platform/config/deploy_test.go` |
| A-04 | `TestProductionRegistryDoesNotRegisterDev` | `internal/billing/registry_test.go` |
| A-05 | the gift cases inside `TestPhase7` (`phase7_gift_test.go`); the skipped test is deleted | `internal/integration` |
| A-06 | `TestLogsRoutePatternNotRawPath` | `internal/platform/httpserver/route_log_test.go` |
| A-07 | the cancel cases in `testCancel` inside `TestPhase6` (not found, non-participant, a started foreign booking, anonymous stays 401) | `internal/integration/phase6_book_test.go` |
| A-08 | `TestEveryRouteEnforcesItsGate` | `internal/integration/route_gates_test.go` |

Each new test fails without its fix.

## What passed

1. **Gates.** `gofmt -l` is empty and `go vet ./...` exits 0. `go test -count=1 ./...` passed in every package except one case in `internal/integration`: `TestPhase9/push_from_bookings_and_payments` still expected the old `invalid` answer for cancelling an unknown booking (A-07 changed it to `not_found`). The test was updated and `go test -count=1 ./internal/integration/` then passed. The other packages were not re-run after that one-line test edit, since it touches no code they use. Web `test` (159 passed, 2 expected failures), `typecheck` and `lint` were re-run at the end and are clean. `build` also passed (exit 0) in the final background run of all four web gates.
2. **Edge.** After recreating the stack, `docker compose ps` shows only nginx published, on `127.0.0.1:8080`. `/healthz` and `/api/*` reach the API through nginx, and everything else reaches Next. Postgres, the API and Next are not published. `host.example.conf` proxies to `127.0.0.1:8080`.
3. **Identity.** Access 15 minutes, refresh 7 days, 2FA challenge 5 minutes, HS256, separate secrets, and a `typ` check on each. Refresh rotates, and reuse of the first token returned 401 and revoked the family. Reuse after sign-out was rejected. Cookies are HttpOnly, `Path=/`, `SameSite=Lax`. Passwords are argon2id. Forgot-password answers the same for known and unknown emails. A reset with an unknown token is `invalid`. Sign-up with `role=admin` is stored as `client`.
4. **Two-factor.** Therapist without 2FA is `unauthorized` on `GET /api/v1/therapist/availability`. After TOTP enable, the old token (no `twoFactor` claim) is still refused, and a refreshed token passes.
5. **Super admin.** Two-factor setup, forgot-password (answers `ok`, issues no token), the calendar feed token, booking, therapist tools and client messaging all refuse it. `TestSuperAdminIsNotChangeableThroughAnyRoute` sweeps every route, and `TestEveryRouteEnforcesItsGate` adds super admin as a caller on therapist routes.
6. **Authorization sweep.** See the route table below. Every Gin route is listed in the route table, with `TestEveryRouteEnforcesItsGate` or a named test as proof.
7. **Privacy and crypto.** `v1:` AES-256-GCM for client content and secrets. `GET /api/v1/admin/settings` never echoes a secret (`secretSet`, `secretSource` only), and the gateway list for clients carries ids and the default only. The ICS feed and calendar events are titled `RONAS session`. The log handler redacts, and after A-06 the logs carry route patterns only.
8. **Money and gateways.** Booking read back as `confirmed` with fee plus payout equal to the price. A Stripe-default booking with no key confirms on the dev path. A booking for a therapist other than the selected one, and a time that is not an open slot, are refused. Gift preview quotes credit, a client cannot list gift codes, and the PayPal flag and secret round-trip through admin settings. Existing tests replay each webhook twice to prove one booking.
9. **Clinical safety.** The crisis notice is present on `/fa/sign-in`, `/en/sessions/:id` and the dashboard. The session token outside the join window is refused and another client gets `not_found`. Crisis detection fails open (`crisis_test.go`). Cron with no secret and with a user JWT is 401.
10. **Data integrity.** Migrations are versioned and run under an advisory lock. `AutoMigrate` is called only from `internal/migrations`. Webhooks are idempotent through `payment_events`. Vetting steps are locked in order (`later step is locked until earlier steps pass`) and are deterministic.
11. **Codebase shape.** `internal/domain/*` imports no Gin or GORM. No `init()` reads secrets. `cmd/*` holds wiring only.

## Authorization sweep (section 5)

Gate names are from `internal/platform/authz`. "Stranger" is a caller who has a valid token of the wrong kind or owns nothing in the row. Anonymous and junk-token callers get `unauthorized` (401) on every gated route.

| Method and path | Who may call | Stranger proof |
| --- | --- | --- |
| `POST /api/v1/auth/sign-up`, `sign-in`, `refresh`, `sign-out`, `password/forgot`, `password/reset`, `email/verify`, `two-factor/verify` | anyone (rate limit: A-09) | `auth_test.go`, smoke |
| `GET /api/v1/auth/session` | optional access | `auth_test.go` |
| `POST /api/v1/auth/two-factor/setup`, `enable`, `disable`, `backup-codes` | signed in, not protected | super admin refused: `TestSuperAdminIsNotChangeableThroughAnyRoute`; anonymous: `TestEveryRouteEnforcesItsGate` |
| `GET /api/v1/me` | signed in | `TestEveryRouteEnforcesItsGate` |
| `PATCH /api/v1/me/profile`, `PATCH /me/preferences`, `PUT/GET /me/intake`, `POST /me/intro-offer` | client | `TestEveryRouteEnforcesItsGate`, `profile_test.go` |
| `PUT/GET /api/v1/me/therapist-profile` | therapist with 2FA | `TestEveryRouteEnforcesItsGate`, `vetting_test.go` |
| `GET/POST/DELETE /api/v1/matches...` | client | `matches_test.go`, `TestEveryRouteEnforcesItsGate` |
| `GET /api/v1/admin/therapists`, `POST /admin/therapists/:id/vetting` | admin, super admin | `TestEveryRouteEnforcesItsGate`, `vetting_test.go` |
| `GET /api/v1/therapists/:id/slots`, `/recurring`, `GET/POST /bookings`, `POST /bookings/intro`, `POST /bookings/:id/reschedule` | client | `TestEveryRouteEnforcesItsGate`, `phase6_book_test.go` |
| `GET /api/v1/bookings/:id`, `POST /bookings/:id/cancel` | participant (client or therapist of the row) | other client gets `not_found` (A-07), `phase6_book_test.go` |
| `GET /api/v1/therapist/bookings`, `earnings`, `availability` (GET, PUT), `time-off`, `busy-blocks`, `timezone`, `cancellation-policy` | therapist with 2FA | `TestEveryRouteEnforcesItsGate` (client, admin, super admin, no-2FA therapist) |
| `POST /api/v1/sessions/:bookingId/token` | participant, inside the join window | other client `not_found`: smoke and `phase8_test.go` |
| `POST /api/v1/group-sessions/:id/token` | participant, member | `phase8_groups_test.go` |
| `GET/POST /api/v1/messages`, `GET /progress`, `POST /progress/mood`, `/progress/goals`, `/progress/goals/:id/toggle`, `PUT /progress/sharing`, `GET/POST /reports` | client | `TestEveryRouteEnforcesItsGate`, `phase8_care_test.go` |
| `GET /api/v1/therapist/clients`, `/therapist/clients/:clientId/progress` | therapist with 2FA, assigned and shared only | `phase8_care_test.go` (audit-log row on read) |
| `GET /api/v1/admin/threads`, `/admin/threads/:id`, `POST /admin/threads/:id/replies` | admin, super admin | `TestEveryRouteEnforcesItsGate`; no limit: A-10 |
| `GET /api/v1/groups`, `GET /groups/:id` | signed in | `phase8_groups_test.go` |
| `POST /api/v1/groups`, `POST /groups/:id/sessions` | therapist with 2FA | `TestEveryRouteEnforcesItsGate` |
| `POST /api/v1/groups/:id/join`, `/leave` | client | `TestEveryRouteEnforcesItsGate` |
| `GET /api/v1/billing`, `/billing/gateways`, `/billing/manual-payment`, `POST /billing/subscription-checkout`, `/billing/monthly-plan`, `PUT /billing/auto-renew`, `POST /billing/portal`, `POST /gift-codes/preview`, `GET /bookings/:id/manual-payment` | client | `TestEveryRouteEnforcesItsGate`, `phase7_test.go`, `phase7_gift_test.go` |
| `POST /api/v1/billing/payout-onboarding` | therapist with 2FA | `TestEveryRouteEnforcesItsGate` |
| `GET/PUT /api/v1/admin/settings`, `GET/POST /admin/gift-codes`, `POST /admin/gift-codes/:id/void` | admin, super admin | smoke (client gets `unauthorized`), `TestEveryRouteEnforcesItsGate` |
| `POST /api/v1/calendar/feed-token`, `DELETE /calendar/connections/:provider` | signed in, not protected | `TestSuperAdminIsNotChangeableThroughAnyRoute` |
| `GET /api/v1/calendar/connections` | signed in | `TestEveryRouteEnforcesItsGate` |
| `GET /api/calendar/:token` | bearer of the feed token (an unknown token is a bare 404) | `phase9_test.go` |
| `GET /api/calendar-sync/:provider/start`, `/callback` | signed in by cookie (otherwise redirect to sign-in); protected account redirected; state cookie checked | `phase9_test.go` |
| `GET /api/cron/reminders` | cron secret only | smoke: no secret 401, user JWT 401 |
| `POST /api/stripe/webhook`, `POST /api/paypal/webhook` | provider signature on the raw body | `phase7_fakes_test.go` (replayed twice) |
| `GET /api/dev/emails` | development only (404 in production) | `email_test.go`, `testGallery` |
| `GET /healthz` | anyone | smoke |

## Clockwork smoke (section 11)

Run against `http://127.0.0.1:8080` after the stack was rebuilt, migrated and seeded. The HTTP script ran 58 checks: 58 pass, 0 fail. The browser steps below were clicked in the Cursor IDE browser.

| Step | `en` | `fa` |
| --- | --- | --- |
| Sign-in page loads, `lang` and `dir` | pass (`lang=en dir=ltr`) | pass (`lang=fa dir=rtl`) |
| Crisis notice on the sign-in page | pass | pass |
| Client sign-in through the UI | blocked (signed in once, in `fa`, then switched) | pass, landed on `/fa/dashboard` with Persian numerals and a Solar Hijri date |
| Locale switch to English | pass (`/en/dashboard`, "Welcome, Audit Client") | n/a |
| Sign-up, intake, matches, booking | API pass | blocked (not clicked), API pass |
| Therapist sign-up, TOTP, profile, availability | API pass | blocked, API pass |
| Admin vetting, gift code, settings | API pass | blocked, API pass |
| Session page outside the join window | pass ("opens 15 minutes before", crisis notice) | blocked |
| Session page inside the join window | blocked (no Daily key; see A-15) | blocked |
| PayPal sandbox | blocked (see A-14) | blocked |
| Sign-out and refresh-reuse revocation | API pass | blocked |

A step that was not clicked in the browser is `blocked`, not pass. The API equivalents passed. Test accounts were created in the local development database only; their credentials are not recorded here.

## Accepted gaps (from the prompt, unchanged)

- No jurisdiction filter.
- Email templates other than `session-reminder`, `new-message` and the support notice are rendered and tested, but not sent.
- The PayPal therapist share stays `owed`. There is no Payouts call.
- No Playwright. Section 11 is manual.
- A therapist draft may sit in `sessionStorage`. Tokens, passwords and gift codes may not, and the web app does not store them there.
