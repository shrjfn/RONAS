# CLAUDE.md — RONAS

RONAS is an online mental-health therapy platform for the Persian-speaking diaspora: licensed Persian-speaking therapists, timezone-native scheduling, E2EE video sessions, and GDPR-aligned privacy. Product requirements live in `prd.md` — read it before building any feature; the business plan source is `Online therapy.pdf`.

**Before writing any UI, read `RULES.md` (hard design invariants + pre-merge checks) and `SKILLS.md` (how to build a screen here).** The design system itself lives in `src/app/globals.css`.

## Stack

- **Next.js 16 (App Router) + React 19 + TypeScript** — strict mode, server components by default, client components only when interactive.
- **Tailwind CSS v4 + shadcn/ui (Radix)** for UI.
- **Drizzle ORM** — schema in `src/db/schema.ts`. Dev database is **remote Turso/libSQL** (`@libsql/client`, `TURSO_DATABASE_URL` in `.env.local`); run `pnpm db:push` after any `schema.ts` change or the app 500s. `drizzle.config.ts` falls back to a local SQLite file only when `TURSO_DATABASE_URL` is unset. Production target is **PostgreSQL on Neon (EU region)** — migrate before launch.
- **Better Auth** for authentication (self-hosted user store; 2FA required for therapist accounts).
- **Daily.co** for video sessions (E2EE rooms, created server-side only).
- **Stripe Billing + Connect** for subscriptions, per-session payments, sliding-scale price tiers, and therapist payouts (25–30% platform fee).
- **next-intl** for i18n; **Claude API** for therapist matching (`claude-sonnet-5`) and lightweight classification (`claude-haiku-4-5`).
- **Resend** (email), **Twilio** (SMS), **PostHog EU** (analytics), **Sentry** (errors).

## Commands

```bash
pnpm dev          # dev server
pnpm build        # production build — must pass before committing
pnpm lint         # eslint + prettier check
pnpm typecheck    # tsc --noEmit
pnpm test         # vitest unit tests (27 files, ~970 tests)
pnpm db:generate  # drizzle-kit generate migrations from schema
pnpm db:migrate   # apply migrations
```

## Conventions

- Package manager is **pnpm**. Node 22+.
- Path alias `@/*` → `src/*`. Feature-folder layout: `src/features/<feature>/{components,actions,queries}`.
- Server mutations are **server actions** validated with **zod** at the boundary; never trust client input.
- All timestamps stored **UTC** in Postgres (`timestamptz`); convert with `date-fns-tz` only at the display edge. Never do timezone math with raw `Date` arithmetic — DST-safe scheduling is a core product feature.
- Money is stored as **integer minor units** (cents) with an explicit currency column; never floats.

## i18n & RTL — Persian is a first-class locale, not a translation

- Every user-facing string goes through `next-intl` message catalogs (`fa`, `en`). No hardcoded UI strings, including aria-labels and error messages.
- Use **CSS logical properties** (`ms-*`, `me-*`, `ps-*`, `text-start`) — never `ml-*`/`mr-*`/`left`/`right` — so layouts mirror correctly under `dir="rtl"`.
- Persian text renders in **Vazirmatn**; format dates/numbers with `Intl` APIs under the active locale (support Persian digits).
- Test both locales when touching UI; RTL breakage is a release blocker.

## Privacy & safety — treat every client record as sensitive health data

- **Never log** session content, mood entries, intake answers, or anything derived from them. Redact user identifiers in error reports and analytics.
- Client-therapist content (messages, notes, mood data) is encrypted at rest; access requires an audit-log entry.
- Video: no recording by default; Daily rooms are private, tokenized, and created server-side.
- **Crisis scope:** the platform is not a crisis service. Any surface accepting free-text from clients must keep the localized emergency-resources component reachable; intake/chat classifiers that detect crisis language surface emergency resources immediately — this logic must fail open (show resources when uncertain).
- **Licensing rules are deterministic code, never AI decisions.** The Claude matching step ranks only therapists that already passed the jurisdiction/licensing/availability filter.
- No client PII to third-party analytics; PostHog receives anonymized event IDs only.
- Do not commit secrets; environment via `.env.local` (see `.env.example`).

## Testing expectations

- Unit-test all scheduling logic against DST transitions and cross-timezone cases (LA/London/Dubai/Tehran fixtures).
- Stripe flows tested against fixtures/test-mode; payout-split math has dedicated unit tests.
- E2E is **not set up yet** (no Playwright, no `test:e2e` script). When added, the happy path is onboarding → match → book → join session → pay, run in both `fa` and `en`. Until then, verify flows by smoke-testing the running app in both locales.
