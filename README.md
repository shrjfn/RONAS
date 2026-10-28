# RONAS

Online therapy for the Persian-speaking diaspora. Product requirements are in `prd.md`; the refactor plan and API contract are in `docs/refactor/`.

## Layout

- `apps/web` — Next.js UI (next-intl, `fa` and `en`). Reads and writes only through the API.
- `apps/api` — Go API and PostgreSQL schema. See `apps/api/README.md`.
- `deploy` — Dockerfiles, compose file, nginx config.

## Run with Docker

```bash
cp apps/api/.env.example apps/api/.env   # optional: add real keys, secrets, SEED_* admin
docker compose -f deploy/docker-compose.yml up -d --build
```

Open <http://127.0.0.1:8080>. nginx is the only published port and sends `/` to the web app and `/api/` and `/healthz` to the API. Stripe and PayPal keys, gateways, and other settings are managed in the admin settings page after signing in as an admin.

To put it behind TLS on a host, proxy your domain to `127.0.0.1:8080`. A starting point is `deploy/nginx/host.example.conf`.

Stop the stack with `docker compose -f deploy/docker-compose.yml down`.

## Develop without Docker

Run the API (see `apps/api/README.md`), then:

```bash
cp apps/web/.env.example apps/web/.env.local   # API_INTERNAL_URL
pnpm install
pnpm dev
```

Other scripts, run from the repo root: `pnpm lint`, `pnpm typecheck`, `pnpm test`, `pnpm build`. API tests: `go test ./...` in `apps/api`.
