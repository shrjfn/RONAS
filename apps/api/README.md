# RONAS API

Go module path: `github.com/ronas/api`. The module is Go 1.26 (`go 1.26.0` in `go.mod`, toolchain `go1.26.3`).

Gin serves `GET /healthz`, the `/api/v1/auth` identity routes, and the phase 5 routes: `GET /api/v1/me`, `/api/v1/me/{profile,preferences,intake,intro-offer,therapist-profile}`, `/api/v1/matches` with `/selection`, and `/api/v1/admin/therapists` with `/{id}/vetting`. Phase 6 adds scheduling and booking: `/api/v1/therapists/{id}/slots` and `/recurring`, `/api/v1/bookings` (list, create, `/intro`, `/{id}`, `/{id}/reschedule`, `/{id}/cancel`), and the therapist routes under `/api/v1/therapist` (`bookings`, `earnings`, `availability`, `time-off`, `busy-blocks`, `timezone`, `cancellation-policy`). Payments go through the `billing` gateway registry; only `dev` and `manual` are registered until phase 7. The intake note is stored as `v1:` AES-256-GCM ciphertext and is decrypted only for its owner. GORM opens PostgreSQL. The schema is owned by `internal/migrations`. Migrations are versioned and recorded in the `schema_migrations` table; `Up` applies the missing ones in order, in one transaction under an advisory lock. A migration hands the models in `internal/model` to GORM's `AutoMigrate`, then adds the foreign keys, `CHECK` constraints, and column comments a struct tag cannot express. No other package may call `AutoMigrate`. `AutoMigrate` never drops anything or changes an existing constraint, so a removal, a rename, or a changed `CHECK` is a new migration (append it to `all` in `migrations.go`), and a shipped migration is never edited. The schema is: `uuid` primary keys, real `boolean` columns, `timestamptz`, `jsonb` for JSON arrays and non-secret settings, integer money, and `text` status columns with `CHECK` constraints. There is no `session` table. `refresh_tokens`, `system_settings`, and `payment_events` are part of the schema. `bookings` includes `payment_provider`, `paypal_order_id`, and `paypal_capture_id`.

Phase 9 adds outbound mail and calendars. `GET /api/cron/reminders` (Bearer `CRON_SECRET`) sends the 24h and 1h session reminders once per booking, marks sessions that ended over 2 hours ago as completed, then runs the auto-subscription sweep. The API also runs this itself every 5 minutes, so no outside scheduler is required. `POST /api/v1/calendar/feed-token`, `GET /api/calendar/{token}` (ICS, every event titled `RONAS session`), `GET /api/v1/calendar/connections`, `DELETE /api/v1/calendar/connections/{provider}`, and `GET /api/calendar-sync/{google,outlook}/{start,callback}` cover the feed and the Google and Outlook connections. `GET /api/dev/emails` is the template gallery and is a 404 when `APP_ENV=production`. Resend and Twilio are used only when their env vars are set; with them empty every send is a no-op that counts as success. Notices carry times, links, and references only, never a message body or a client's text.

`time_off.start_date`, `time_off.end_date`, and `busy_blocks.date` are PostgreSQL `date` columns. Each value is a therapist-local calendar date, not a UTC day.

Logs use `log/slog` plus a redaction handler. Do not log intake text, database URLs, or secrets.

## Commands

Run these from `apps/api`.

| Target | Command |
| --- | --- |
| `make test` | `go test ./...` |
| `make migrate` | `go run ./cmd/migrate` |
| `make seed` | `go run ./cmd/seed` |
| `make up` | `docker compose -f deploy/docker-compose.yml up -d --build` |

`make migrate` needs `DATABASE_URL`. Copy `.env.example` to `.env` in this directory and fill in values. A variable already set in the environment is kept; `.env` only fills gaps. The file is not required when Compose injects the environment.

`make seed` applies pending migrations, then inserts dev data. It needs `DATABASE_URL`, `SEED_ADMIN_EMAIL`, and `SEED_ADMIN_PASSWORD`. A second run inserts no duplicate users. The command logs how many rows were inserted. It does not log names, emails, or profile text.

### Super admin

At every startup the API creates or re-syncs one protected account (`role=super_admin`) from `SUPER_ADMIN_EMAIL` and `SUPER_ADMIN_PASSWORD` (at least 12 characters). With both empty it is skipped with a `super_admin_not_configured` warning. A malformed value, or an email that another account already uses, stops startup, and the other account is never promoted. The account is verified, has two-factor off, and has a fixed name. It can use the admin routes.

No route can change it, not even its own session: password reset and email verification, two-factor, calendar feed and connections, and the profile routes all refuse it (`protected_account` with 403, or `unauthorized` where the role gate already excludes it). Sign-up never assigns the role, and a partial unique index allows only one such row. To change its email or password, edit the environment and restart; a new password or email ends its sessions.

### Dev seed

The four therapists from `scripts/seed.ts` are created approved, with every vetting step passed. Their dev password is `password1234`, stored as an argon2id hash in `account.password`. Monday–Friday availability is 09:00–13:00 and 15:00–18:00 in each therapist's zone, stored as minutes 540–780 and 900–1080 on weekdays 1–5, and only when that therapist has no availability rows yet. Seeded therapists have two-factor authentication turned off.

The admin user comes from `SEED_ADMIN_EMAIL` and `SEED_ADMIN_PASSWORD`, with `role=admin` and `two_factor_enabled=false`. That password is not hard-coded.

Gateway settings on a fresh database: Stripe enabled, manual enabled, PayPal disabled, default `stripe`. Those values are non-secret JSON. The seed does not write gateway secrets.

Postgres in Compose is not published. After `make up`, seed that database from the repository root:

```bash
docker compose -f deploy/docker-compose.yml run --rm --no-deps --entrypoint /usr/local/bin/seed -e SEED_ADMIN_EMAIL -e SEED_ADMIN_PASSWORD api
```

Pass the admin email and password in the environment. Rebuild the API image first so it contains the seed binary.

`make up` starts PostgreSQL 16, the API, and nginx. The only published port is `127.0.0.1:1090`. Inside the Compose network the API listens on `8090` and Postgres is not published.

```bash
curl -sf http://127.0.0.1:1090/healthz
```

A healthy database returns `{"ok":true}`. If Postgres does not answer `SELECT 1`, the route returns 503 and `{"ok":false}` with no connection details.

Stop the stack from the repository root:

```bash
docker compose -f deploy/docker-compose.yml down
```

`deploy/nginx/host.example.conf` is a sample for the nginx already installed on the host. It proxies to `127.0.0.1:1090` and sets `X-Forwarded-Proto` from `$scheme`. Compose does not start that process.

## Configuration

Variable names live in `.env.example`. `HTTP_ADDR` defaults to `:8090`. `MATCHING_MODEL` defaults to `claude-sonnet-5`. `CLASSIFIER_MODEL` defaults to `claude-haiku-4-5`.

`APP_ENV=production` makes `DATA_ENCRYPTION_KEY` mandatory: the API exits at startup without it. In any other environment an empty key falls back to the dev key material `roshan-dev-only-key`. With no `ANTHROPIC_API_KEY`, intake crisis detection uses keywords only and matching keeps the deterministic order; with a key, a classifier error or doubt flags the note and the model can only apply an exact permutation of the eligible therapists.

The API refuses to start unless `JWT_ACCESS_SECRET` and `JWT_REFRESH_SECRET` are each at least 32 characters and different. Access tokens last 15 minutes. Refresh tokens last 7 days and use the other secret. `APP_BASE_URL` starting with `https` marks the `ronas_access` and `ronas_refresh` cookies `Secure`. Credentialed CORS is enabled only when `API_CORS_ORIGIN` is set.

The database password in `deploy/docker-compose.yml` is a local development value. That Postgres port is not published. The compose file also sets local JWT secrets so the API process can start. Those secrets are not for production.
