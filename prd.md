# PRD — Roshan Mind

**Product:** Roshan Mind — a culturally grounded online mental-health therapy platform for the Persian-speaking diaspora.
**Source:** Business Plan 2026 ("Online therapy.pdf")
**Status:** Draft v1 · MVP scoping

---

## 1. Problem & Opportunity

The Persian diaspora (8M+ across the US, UK, Germany, and Canada) faces elevated mental-health risk — migration stress, identity conflict, loneliness, and strained family relationships — yet **72% report unmet mental-health needs**. Existing platforms (BetterHelp, Talkspace, local providers) offer neither native Persian-language support nor cultural fluency around family dynamics, مهاجرت (migration), and identity navigation.

**Roshan Mind bridges the gap between where diaspora members live and who they are**: licensed, Farsi-speaking therapists with lived cultural context, available across every time zone, in a private and secure environment.

## 2. Goals & Success Metrics

| Goal | Metric | Target |
|---|---|---|
| Validate demand | Beta signups → first booked session conversion | ≥ 25% |
| Supply-side liquidity | Vetted therapists live at launch | 20 |
| Revenue mix | Subscription share of revenue | 60% by Year 2 |
| Unit economics | Platform commission per session | 25–30% |
| Break-even | Monthly revenue ≥ monthly cost | Month 9–12 |
| Trust | #1 recommended platform in Persian diaspora networks | Year 3 |

**Pricing inputs:** sessions $40–$65 · subscriptions from $129/month (~65% gross margin) · sliding-scale pricing so no one is priced out · fixed annual corporate contracts.

## 3. Target Users

1. **Clients** — first- and second-generation Persian speakers in the US, UK, Germany, Canada (later 10+ countries). Bilingual to Farsi-dominant; high privacy sensitivity; mental-health stigma is a real adoption barrier.
2. **Therapists** — licensed professionals with Persian fluency, licensed in their country of practice, holding professional indemnity insurance.
3. **Corporate partners (B2B, post-MVP)** — expat-focused employers buying seats for employees.

## 4. Core Features

### 4.1 Client onboarding & smart matching (P0)
- Bilingual onboarding (Persian/English, full RTL) collecting concerns, language/dialect preference, time zone, budget tier.
- **AI-assisted therapist pairing** on specialty, dialect, availability, and price — powered by the Claude API over structured therapist profiles, with a deterministic availability/licensing filter first (never let the model override licensing or jurisdiction rules).
- Client can accept a match or browse ranked alternatives; rematch is one click and penalty-free.

### 4.2 Global scheduling (P0)
- Timezone-native booking (LA to London to Dubai): all times stored UTC, rendered in each party's local zone, DST-safe.
- Therapist availability calendars, conflict prevention, reschedule/cancel policies, calendar sync (Google/Outlook via ICS + OAuth), automated reminders (email + SMS).

### 4.3 Secure video sessions (P0)
- 1:1 video, audio, or chat sessions — client chooses the format each booking.
- End-to-end encrypted calls, multilingual UI (Persian/English), waiting room, in-session text chat.
- No session recordings by default; nothing stored server-side without explicit dual consent.

### 4.4 Payments & plans (P0)
- Pay-per-session ($40–$65) and subscription plans (from $129/mo) via Stripe.
- Sliding-scale pricing (income-based tiers implemented as Stripe coupons/price tiers).
- Automated therapist payouts with 25–30% platform commission (Stripe Connect).

### 4.5 Therapist portal (P0)
- Application + multi-step vetting workflow: credential verification → cultural-competency review → supervised trial sessions.
- Profile management (specialties, dialects, rates, license jurisdiction), availability editor, session dashboard, earnings.

### 4.6 Progress tracking (P1)
- Client dashboard: mood check-ins and trends, session history, personal goals.
- Therapist view of client-shared progress (client controls sharing).

### 4.7 Group therapy & specialized programs (P1)
- Facilitated peer groups around shared diaspora experiences (multi-party video).
- Targeted program tracks: anxiety, depression, relationships, migration adjustment.

### 4.8 Supportive guidance (P2)
- Non-crisis emotional support between sessions (async messaging with the care team; clearly scoped, not therapy, not crisis care).

### 4.9 B2B / corporate portal (P2)
- Seat management, anonymized utilization reporting, fixed annual contracts.

## 5. Trust, Safety & Compliance (P0 — non-negotiable)

- **Not a crisis service.** Persistent, localized disclaimers with country-specific emergency resources; crisis-language detection in intake/chat surfaces emergency resources immediately.
- **GDPR-aligned privacy**: EU data residency for EU users, data minimization, right-to-erasure, encrypted at rest and in transit, E2EE for sessions. Treat all client data as special-category health data.
- **Ethical framework** informed by APA and BPS guidelines; clear scope-of-practice statements.
- Therapists practice only within jurisdictions where they are licensed; the platform enforces jurisdiction matching at booking time.
- Audit logging for all access to client records.

## 6. Technology Stack (chosen for this product)

| Layer | Choice | Why |
|---|---|---|
| Web app | **Next.js 15 (App Router) + React 19 + TypeScript** | One codebase for marketing + app, server components for fast first paint on slow connections, first-class i18n routing |
| UI | **Tailwind CSS v4 + shadcn/ui + Radix** | Accessible primitives, fully themeable, proven RTL support |
| i18n / RTL | **next-intl**, logical CSS properties, `Vazirmatn` font for Persian | Persian-first product; RTL must be native, not bolted on |
| Database | **PostgreSQL (Neon, EU region) + Drizzle ORM** | Relational integrity for bookings/payments, EU residency for GDPR, type-safe queries |
| Auth | **Better Auth** (self-hosted) with mandatory 2FA for therapists | Health data — keep the auth/user store in our own encrypted DB, not a third-party SaaS |
| Video | **Daily.co** (HIPAA-capable, E2EE) | Compliant managed WebRTC; SFU quality across regions; chat + waiting rooms built in |
| Payments | **Stripe Billing + Stripe Connect** | Subscriptions, sliding-scale via price tiers, therapist payouts with platform fee |
| Scheduling | Custom engine on Postgres + **Temporal-safe date handling (`date-fns-tz`)**, ICS feeds, Google/Outlook OAuth sync | Timezone correctness is a core differentiator; owning it avoids per-seat scheduling SaaS costs |
| AI matching | **Claude API (`claude-sonnet-5` for matching, `claude-haiku-4-5` for classification)** | Structured-output matching with cultural/linguistic nuance; deterministic filters guard licensing rules |
| Email / SMS | **Resend** (email) + **Twilio Messaging** (SMS reminders) | Reliable transactional delivery, Persian template support |
| Analytics | **PostHog (EU cloud)** | Product analytics without shipping health-adjacent data to US ad-tech |
| Hosting | **Vercel** (app) + Neon (EU) + Daily (EU regions where available) | Fast global edge for a global diaspora; EU data plane for GDPR |
| Monitoring | Sentry + Vercel observability | Session failures are care failures — page on video/booking errors |

## 7. Go-to-Market Phasing

1. **Phase 1 — MVP launch:** beta with 20 vetted therapists and diaspora early adopters. Scope = features marked P0.
2. **Phase 2 — Community growth:** Persian Instagram/YouTube influencer channels; referral loops; P1 features (progress tracking, group therapy).
3. **Phase 3 — Scale:** corporate partnerships and B2B expansion (P2), 10+ countries by Year 3.

## 8. Out of Scope (MVP)

- Crisis intervention or emergency services (always redirected out).
- Psychiatric services / medication management.
- Native mobile apps (responsive web first; mobile apps post-validation).
- Insurance billing.
- Languages beyond Persian and English.

## 9. Open Questions

- Legal entity + regulatory review per market (US state licensing, UK/Germany telehealth rules) — needs counsel before launch.
- Sliding-scale verification: self-attested vs. documented income?
- Dialect taxonomy for matching (Farsi, Dari, Tajik?) — validate with the first 20 therapists.
- Corporate pilot criteria for Phase 3.
