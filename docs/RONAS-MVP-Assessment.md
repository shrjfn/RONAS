# RONAS: Independent Multi-Persona MVP Assessment and Launch Readiness Audit

**Subject:** RONAS (روناس), an online psychotherapy platform for the Persian-speaking diaspora
**Environment assessed:** live instance at `ronas.amirhosseinn.com`, assessed on 10–11 Dec 2026 (19–20 Azar 1405)
**Stated market:** operator based in the EU; clients worldwide, mainly the Persian-speaking diaspora (EU, UK, US, Canada)
**Assessment type:** black-box. Public pages, shipped client bundles and the embedded translation catalog (about 950 strings) were reviewed, plus a read-only walk through the super-admin panel.

---

## 0. Scope, method and limitations (read first)

| Area | What was done | Status |
|---|---|---|
| Public site (fa/en) | Every reachable page read in full. Desktop and 375 px mobile. Accessibility tree inspected | ✅ Verified |
| Client bundles | 17 JS chunks (~866 KB) and the full i18n catalog extracted and analysed | ✅ Verified |
| HTTP / edge config | Response headers, redirects, robots, 404 behaviour, CORS preflight, one failed sign-in, one empty sign-up (validation only) | ✅ Verified |
| Admin panel | Read-only walk-through of the dashboard, users, therapists, vetting, sessions, pricing, payment settings, roles, docs, calendar, inbox list, security page. **No data was changed and no patient message threads were opened** | ✅ Verified |
| Patient journey (intake → matching → booking → payment → video) | **Not executed end-to-end.** Assessed from the onboarding UI, the shipped code and the copy catalog | ⚠️ Partially verified |
| Therapist workspace | Assessed from the onboarding form, code and copy catalog only | ⚠️ Partially verified |
| Backend source, DB schema, migrations, tests, CI/CD, Docker, backups | **No access.** You said a path would be provided, but none was given during this assessment | ❌ Not assessed. All related findings are marked *Suspected / verify in code* |
| Active security testing (authorization bypass, injection, rate-limit, IDOR) | **Not performed** against the live system | ❌ Out of scope. Do it in a staging environment with source access |
| Stripe test payments | Not performed: card details can't be typed by the assessor on a live host | ❌ To be run by your team on staging |
| Competitor research | From general industry knowledge. No live competitor research was done in this pass | ⚠️ Indicative |

Labels used throughout:
- **[V]** Verified (direct evidence)
- **[S]** Suspected (needs confirmation)
- **[M]** Missing functionality
- **[O]** Opportunity

Personal data seen in the admin panel (user names and emails) is deliberately not reproduced in this report.

---

# Deliverable A: Executive Summary

> **Update after source-code review (Deliverable J):** the backend fundamentals are stronger than the black-box view suggested. I found no cross-user data access, and the cryptography and webhooks are sound. The review added **five new P0s**:
> - the admin permission matrix is never enforced;
> - staff accounts don't need 2FA;
> - patient free text goes to Anthropic's US API without disclosure;
> - crisis flags alert nobody;
> - there is no licence-jurisdiction check.
>
> It also corrected F-13: reset and verify exist in the backend, but no email is sent and there's no web page. The Go test suite is currently red. The verdict is unchanged.

### Is the MVP ready for launch?
**No.** Launch decision: **Level 2 of 5, "Ready for limited internal testing" only.** Controlled beta with real patients should not start until all Stage 1 (P0) items are closed.

The product has a real point of view: psychotherapy in Persian for people living between two cultures. The front end is clearly more mature than a typical MVP. The real gaps are elsewhere:

1. **Legal and privacy foundations are missing entirely.** There's no privacy policy, terms, imprint, consent capture or data-subject rights flow. Yet the platform processes special-category health data (GDPR Art. 9) and real people have already signed up.
2. **Public trust claims aren't backed by the system.** The homepage presents two named "Dr." therapists with photos, quotes and blog bylines. Neither exists in the therapist database: the only approved therapist is a test record with licence "1234 / US". The site promises "end-to-end encrypted video", "every therapist licensed where you live" and "two-factor on every account". The super-admin account has 2FA **off** and *cannot* enable it.
3. **Crisis handling is a sentence, not a protocol.** The intake does detect risk language, which is good. But the screen says "resources are below" and shows no resources, then offers "continue to matching". No human follow-up is visible.
4. **Money flows are incoherent and partly broken.** PayPal and bank transfer are switched on with no credentials or bank details configured. Package "discount" logic doesn't match the price shown. There are four mutually contradictory refund and cancellation statements, and manual payment runs over WhatsApp.
5. **Operational lifecycle gaps.** Past sessions never move to "completed". The vetting queue shows an already-approved therapist as "awaiting review", with an empty audit history. There's no password reset at all.

### Strongest aspects (preserve these)
- A distinctive, credible positioning: culturally fluent therapy for the diaspora, in Persian and Dari.
- High-quality editorial voice in the blog and much of the marketing copy. The "what happens in a first session" article is genuinely good patient education.
- Solid RTL foundation: `lang="fa" dir="rtl"`, Vazirmatn, Persian digits, Jalali dates, an LRM before `$`, hreflang alternates, ICU plurals.
- Several privacy-by-design instincts are already in the code. Care-team inbox lists show names only and every read is logged. Progress sharing with the therapist is opt-in and off by default. Payment secrets are write-only in admin, and gift codes are shown only once. TOTP 2FA is mandatory for therapists. The session cookie isn't readable by JavaScript, there are no ad trackers, and sign-in errors are generic.
- A thoughtful scheduling model: time zones with DST, slot-race messaging, time off, busy blocks, series booking.
- A sensible architecture direction: a Next.js front end, a Go + PostgreSQL 16 "modular monolith" API, a role/permission matrix and Stripe for cards.

### Biggest weaknesses
Legal and compliance vacuum. Fabricated-looking social proof. Unverifiable security claims. A crisis pathway without resources or follow-up. Contradictory pricing and refund terms. Broken payment configurations. A missing account-recovery flow. Admin and back-office UI that leaks raw English enums and isn't production-grade.

### Most serious risks
| Risk | Why it is serious |
|---|---|
| Patient in acute crisis gets no actionable help | Potential harm to life. Severe reputational and liability exposure |
| Health data processed without lawful-basis documentation, notice or consent | GDPR Art. 9/13 breach; DPA complaint risk; fines |
| Fictitious "Dr." profiles and unverified claims | Misleading commercial practice (EU UCPD), professional-title misuse, loss of trust the moment it is noticed |
| Super-admin account: no 2FA, password shared in a chat, cannot be rotated from the UI | One credential compromise exposes every patient record |
| Therapist approved with junk licence data | Unlicensed practice on the platform; clinical and legal liability |

### Five most important improvements
1. **Legal baseline:** privacy policy, terms, Impressum, explicit Art. 9 consent at sign-up, an 18+ gate, and data export and deletion. A DPIA, records of processing and DPAs with subprocessors.
2. **Truth in representation:** remove or replace the fictional therapists and every claim that isn't verified (E2E, "licensed where you live", "2FA everywhere", "no waitlist", "most popular"). Re-introduce each claim only with evidence.
3. **Crisis and safety protocol:** country-aware emergency resources everywhere a crisis notice appears. A human follow-up SLA for flagged intakes and care-team messages. A clinical governance owner.
4. **Admin hardening:** 2FA enforced for all staff including the env super-admin, credential rotation, security headers, removal of the public admin link, audit trail on vetting decisions.
5. **One coherent commercial model:** a single price table, a single refund and cancellation policy, and payment methods enabled only when fully configured. Complete the session lifecycle (completed / no-show / auto-close).

---

# Deliverable B: Six Independent Expert Reports

## B1. Senior Clinical Psychotherapist / Psychologist

### Executive assessment
The *voice* of RONAS is clinically literate and warm. Whoever wrote the blog understands the first session, therapeutic boundaries and alliance. The *system*, however, doesn't yet carry the clinical responsibilities its copy implies. Risk management, therapist verification, informed consent and the scope of "care team" support aren't defined. I wouldn't let a patient of mine use it yet.

### What works well
- **[V]** The blog's first-session article sets realistic expectations: 50 minutes, no couch, confidentiality explained first, the right to say "not yet", no diagnosis in session one. It reduces anticipatory anxiety without over-promising.
- **[V]** The disclaimer on articles ("general text, not personal clinical advice") is appropriate.
- **[V]** The intake has a risk-language screen (`crisisFlagged`) and a dedicated crisis message. That's the right instinct.
- **[V]** "Change therapist at any time without explanation" respects patient autonomy and the evidence base on alliance and fit.
- **[V]** The between-session messaging copy explicitly says it is "not psychotherapy or crisis services".
- **[V]** Mood and goal sharing with the therapist is opt-in.

### Critical weaknesses
| # | Finding | Evidence | Why it matters |
|---|---|---|---|
| C-1 | **Crisis screen promises resources that don't exist** | `crisisDetectedBody`: "…call local emergency or a crisis line, *resources are below*". The rendered component (`crisisNotice`) shows only "RONAS doesn't provide crisis services; call local emergency". No hotline numbers anywhere in the bundles. The CTA is "Got it, continue to matching" **[V]** | The person most at risk gets an empty promise and a button to carry on shopping for a therapist |
| C-2 | **No human follow-up on flagged intakes** | The admin dashboard only *counts* "crisis-flagged in 30 days". No queue, assignment or SLA was visible **[V/S]** | A flag nobody acts on creates liability without protection |
| C-3 | **Fictional clinicians presented as real** | Homepage shows "Dr. Leila Ahmadi, clinical psychologist, London" and "Dr. Kaveh Rostami, psychotherapist, LA" with photos, quotes and blog bylines. The therapist DB contains one approved therapist, a test record **[V]** | A breach of professional ethics. "Psychologist" and "Dr." are protected or regulated titles in many jurisdictions |
| C-4 | **Vetting isn't real vetting** | Test therapist approved with headline "therapis", licence "1234", country "US". Credentials, cultural review and trial sessions all "passed". Status history: "no events recorded" **[V]**. No licence, ID or insurance document upload in therapist onboarding **[V]** | "Every therapist licensed where you live" is currently false |
| C-5 | **Clinically inaccurate reassurance about risk questions** | Blog: the safety question "…is asked of everyone, isn't a trap, *and doesn't change anything in your care*" **[V]** | Untrue. Disclosure of risk *should* change care (safety planning, frequency, referral). Promising otherwise can undermine informed consent and trust later |
| C-6 | **"Care team" scope undefined** | Clients can message a "care team" between sessions. Who reads these messages (clinicians? coordinators?), during what hours, how fast, and what triggers escalation is never stated **[V]** | Unbounded between-session contact is a classic clinical-risk gap |
| C-7 | **Informed consent to treatment absent** | No consent to telehealth, limits of confidentiality, recordkeeping, or minors policy anywhere in sign-up or booking **[M]** | A baseline requirement before the first session |
| C-8 | **"Counselling" and "psychotherapy" conflated** | Pricing says "جلسه مشاوره" (counselling session), the hero says "درمان" (therapy), and roles include "psychotherapist" and "clinical psychologist" **[V]** | These are different services, often differently regulated. The patient can't tell what they are buying |
| C-9 | **Text, audio and video offered for the same price with no clinical guidance** | Session formats video / audio / "text chat" **[V]** | Text-only therapy has a different evidence base and risk profile. Indications should be stated |
| C-10 | **Intake note labelled "private"** | "This text stays private". Yet it is machine-scanned for risk and visible to admins (intake column in the admin user list) **[V]** | Misleading about who reads sensitive disclosures |

### Missing capabilities
Clinical governance lead named on the site. Country-specific emergency resource directory. Safety-plan workflow for therapists. Escalation procedure. Therapist modality and approach descriptions (CBT, psychodynamic, systemic and so on) in plain language. Couples and family service definition. Age policy (18+ or guardian consent). Clinical-notes policy and retention. A complaints procedure. No-show policy. A therapist-side "end of therapy" and referral-out workflow.

### Launch blockers
C-1, C-2, C-3, C-4, C-7 (and C-10 for honesty of consent).

### Post-launch improvements
Validated outcome measures with consent (PHQ-9 / GAD-7, explained compassionately). Modality filters. Group-therapy clinical protocols (groups exist in code: "گروه‌درمانی", curricula, facilitators). Supervision and peer review for therapists.

---

## B2. Psychotherapy Clinic CEO / Healthcare Business Strategist

### Executive assessment
The niche is right and the brand promise is emotionally sharp: "درمان به زبانِ دلِ شما" (therapy in the language of your heart). But the business currently sells a network that doesn't exist (two fictional therapists, one real test account). It quotes prices the system doesn't charge, and offers payment methods that will fail. A real clinic can't run its day on this back office yet.

### What works well
- **[V]** A clear, defensible niche: Persian and Dari speakers abroad, culture-aware care. This is differentiated against generalist platforms.
- **[V]** A free 15-minute intro call is a strong, ethical conversion device.
- **[V]** Sliding-scale and student pricing communicate values ("care shouldn't wait for money").
- **[V]** The admin information architecture is ambitious and well-grouped: people, operations, payments, system, content. It also includes vouchers and contracts (B2B), gift codes and a docs hub.

### Critical weaknesses
| # | Finding | Evidence |
|---|---|---|
| B-1 | **Supply problem hidden by marketing** | 1 approved therapist (test data) vs. 2 fictional ones advertised. "Licensed in Los Angeles, London, Dubai" **[V]** |
| B-2 | **Pricing is internally contradictory** | Public: single session **$40**. 4-pack "$40 per session, $160 total, *instead of $40*". Monthly $120 = **$30**/session. Admin data: package has a "10% discount" (`discountBps:1000`) but is priced 16000¢ = no discount. The therapist set a **$50** rate. Actual bookings charged $32, $40 and $50. Intake budget tiers say "up to $50 / up to $40 / income-based up to $30" **[V]**. The package is strictly worse than the subscription and no better than pay-as-you-go |
| B-3 | **Four different refund and cancellation promises** | (a) "Start risk-free, refund after the first session". (b) FAQ: "if the first full session isn't right, fully refunded". (c) Booking: "free cancellation until {hours}h; after that no refund". (d) FAQ: "free reschedule up to 24h". Plus a cancellation window that each therapist sets for themselves **[V]** |
| B-4 | **Enabled payment methods that can't work** | Admin payment settings: PayPal *on*, client secret and webhook "not set". Bank transfer *on*, payment email, WhatsApp and bank details empty **[V]** |
| B-5 | **Manual payments over WhatsApp/email** | "Message us on WhatsApp with your reference and we'll send account details. Session confirmed within one business day" **[V]** | It adds friction, delays confirmation and moves money talk onto an unmanaged consumer channel |
| B-6 | **Platform holds therapist funds** | "PayPal payments the platform holds for therapists and hasn't sent yet" **[V]** | Possible regulated payment activity; needs legal review |
| B-7 | **Market framing excludes part of the audience** | Pricing headline "for *Iranians* abroad", while the product also serves Dari speakers (Afghanistan) and possibly Tajik speakers **[V]** |
| B-8 | **No legal entity or contact** | No imprint, address, company, phone, email or "about us". 404 on /about and /contact **[V]** | In the EU, an imprint is a legal requirement. In healthcare, anonymity kills conversion |
| B-9 | **USD-only pricing** for an EU-based operator serving EU/UK clients **[V]** | Currency friction. VAT treatment unclear |

### Operational readiness
- **[V]** Session lifecycle doesn't close. Sessions dated 1405/8/10 through 9/1 still show `confirmed`, and "completed in last 30 days: 0". Earnings, package consumption, "you've completed N sessions" prompts and outcome reporting all depend on this.
- **[V]** The admin calendar shows 0 events despite 9 sessions (it shows the future only, with no history view).
- **[V]** There's one role, `admin`, with 22/22 permissions. Least-privilege roles such as care coordinator and billing aren't defined yet, though the system supports them.
- **[M]** No reporting: revenue, utilisation, conversion funnel, cancellation rate, therapist capacity.
- **[M]** No waitlist or capacity management, yet the site says "no waitlist".

### Growth view
Essential now: a real therapist supply pipeline (recruiting, vetting documents, contracts), one pricing model, Stripe-only at launch, and legal pages. Later: B2B/EAP contracts (already modelled), groups, EUR/GBP pricing, insurer and reimbursement documentation (Germany/UK), referral partnerships with diaspora community organisations.

### Launch blockers
B-1 (as a truthfulness issue), B-2, B-3, B-4, B-8.

---

## B3. Senior Full-Stack Architect & Engineering Lead

### Executive assessment
The architecture is a reasonable choice: Next.js front end, Go + PostgreSQL 16 + GORM "modular monolith" API under `/api/v1`, Cloudflare in front, Stripe. The front end shows competent engineering (i18n, ICU plurals, optimistic UI, timezone handling). Production hardening is clearly behind feature development. Without source access, backend quality, tests and DevOps can't be rated beyond "unknown". Treat that as a risk, not a neutral.

### Evidence collected
| Item | Observation |
|---|---|
| Stack | Next.js (App Router, Turbopack build, `x-powered-by: Next.js`), next-intl, Tailwind. Go API (default Go 404 body `404 page not found`). Admin docs reference `apps/api/internal/migrations`, `docs/refactor/API_CONTRACT.md`, PostgreSQL 16, GORM, a "legacy app" being refactored **[V]** |
| Edge | Cloudflare proxy, Cloudflare Web Analytics beacon (cookieless) **[V]** |
| `/api` (no trailing path) | `301 → http://ronas.amirhosseinn.com:8080/api/`. It leaks the internal port and downgrades to HTTP **[V]** |
| Security headers on HTML | **None of:** `Strict-Transport-Security`, `Content-Security-Policy`, `X-Frame-Options`/`frame-ancestors`, `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy` **[V]** |
| Session | Session cookie not visible to `document.cookie` (HttpOnly) **[V]**. SameSite and Secure flags not confirmed **[S]** |
| CORS | Preflight from a foreign origin returns 204 with no `Access-Control-Allow-*` headers (browser blocks) **[V]**. Fine |
| Error model | Uniform `{"ok":false,"error":"invalid"}` **[V]**. Good for enumeration on sign-in, but see below |
| Sign-up | Client maps *any* `invalid` to "an account with this email already exists" **[V, from bundle]**. That's a UX bug (wrong message for a weak password) and an account-enumeration signal. The sign-up payload carries a client-chosen `role` field. **Verify in code** that the server restricts it to an allow-list of self-service roles **[S]** |
| i18n | The full message catalog (~950 keys, including admin, payment settings and therapist-only strings) is serialized into *every public page* **[V]** | Extra payload and disclosure of the internal feature map |
| SEO / meta | Every page `<title>` is "RONAS". Persian pages carry an English meta description. No sitemap.xml (404). Default English Next.js 404 page **[V]** |
| Auth features | TOTP 2FA with backup codes (mandatory for therapists) **[V]**. **No password reset / forgot-password route (404) and no link on sign-in [V]**. Email change only via support **[V]** |
| Super-admin | Defined by server environment, `twoFactorEnabled:false`, "password, email and security settings can't be changed here" **[V]** |
| Payments | Stripe (cards, billing portal, Connect payouts), PayPal, manual bank transfer. Stripe/PayPal secrets can be stored via the admin UI ("write-only") **[V]**. That means secrets at rest in the DB: verify encryption **[S]** |
| Data model hints | UUIDs, sessions with status and payment-status enums, packages, plans, tiers, vouchers/contracts, gift codes, roles/permissions, groups, mood check-ins, goals, reports (claimed "encrypted at rest"), care-team threads with read logging **[V/S]** |
| Lifecycle | No job that transitions past `confirmed` sessions to `completed`/`no_show` **[V by effect]** |
| Bundle size | ~866 KB of JS across 17 chunks on public pages, plus a 190 KB HTML landing page **[V]** |

### Frontend
- **Strengths:** component consistency, loading strings, optimistic updates, slot-conflict handling, ICU plurals, timezone via `Intl`, focus on RTL.
- **Weaknesses:** the sign-in email input has no accessible name **[V]**. Raw enum values render in admin tables **[V]**. Date formatting is concatenated with a Latin comma ("۱۴۰۵ آذر ۱۹, پنجشنبه") **[V]**. The 404 isn't localized **[V]**. The pricing carousel on mobile starts mid-row in RTL with no scroll affordance **[V]**.

### Backend (unverified, must check in code)
Authorization on every `/admin/*` and `/me/*` route (object-level, not just role-level). Transactional integrity of booking with payment and credit consumption (double-booking under concurrency). Idempotent Stripe webhooks. Encryption-at-rest claims for messages, notes and reports (key management?). Audit logging for admin actions (vetting history is empty, so it is probably *not* logged). Rate limiting on sign-in, sign-up, reports and messages. Password hashing algorithm. Session expiry and rotation. Backups and restore drills. Migration rollback. Observability (no Sentry or equivalent seen in the client).

### Testing
Unknown, no access. The admin docs mention "verified smoke tests". Treat unit, integration, E2E, authorization and webhook test coverage as **unproven**.

### Launch blockers (engineering)
E-1 password reset. E-2 super-admin 2FA and rotation. E-3 security headers and the `/api` HTTP redirect. E-4 session lifecycle job. E-5 disable unconfigured gateways server-side. E-6 sign-up error mapping and role allow-list verification. E-7 an authorization test suite for admin and patient endpoints (run in staging).

---

## B4. Senior UI/UX Designer & Persian Localization Specialist

### Executive assessment
**Visual identity:** calm, nature-based imagery (Persian landscapes, Tabriz brick arches, Damavand). Sage-green accent, generous spacing, Vazirmatn. It already reads as a considered brand rather than a template. **Language:** the marketing and blog Persian is genuinely good, written rather than translated. Product UI strings, admin and system messages are where quality drops. Terminology splinters, register flips between "تو" and "شما", and raw English enums leak through. The gap between the polished landing page and the back office is the clearest "this is an MVP" tell.

### What works well
- **[V]** True RTL: `dir="rtl"` at root, mirrored layout, Persian digits, Jalali dates on the blog, an LRM before `$` to keep currency order correct.
- **[V]** Typography: Vazirmatn with preloaded woff2 and a fallback with size-adjust (no layout shift).
- **[V]** Hero headline with an accented phrase ("دلِ شما"), using the kasra diacritic to guide reading. A nice touch.
- **[V]** Accessible patterns already present: a skip link in admin, `aria-expanded` on FAQ, `role="alert"` on the crisis box, a progressbar on intake, descriptive Persian alt text.
- **[V]** The intake is short (5 steps), with chips instead of dropdowns and a non-judgmental tone ("هر پاسخی بدهید مشکلی نیست").

### Critical weaknesses
| # | Finding | Evidence |
|---|---|---|
| U-1 | **Header navigation labelled "پابرگ"** (which means footer/footnote) | `navigation "پابرگ"` inside the `banner` **[V]**. Screen readers announce the main menu as "footer" |
| U-2 | **Register inconsistency, تو vs شما** | "سه گام تا کسی که از پیش *می‌فهمدت*", "فرهنگ*ت* را… توضیح *بدهی*", "منطقهٔ زمانی *خودت*" sit next to "نیاز خود را *بگویید*". The blog is entirely "تو" **[V]** |
| U-3 | **Terminology fragmentation** (see glossary in Deliverable E) | matching = همراه‌سازی / همتاسازی / هم‌تایابی / تطبیق. password = رمز عبور / گذرواژه. 2FA = دومرحله‌ای / دوعاملی. confirm = تأیید / تایید. package = پکیج / بسته. refund = بازگشت وجه / بازپرداخت / عودت وجه. Also گفت‌وگو / گفتگو, صورتحساب / صورت‌حساب, منطقهٔ / منطقه‌ی **[V]** |
| U-4 | **English enums in Persian admin UI** | `client`, `super_admin`, `therapist`, `approved`, `passed`, `cancelled_by_client`, `unpaid`, `covered`, `stripe`, `50 min (video)`, `4 sessions / month`, `$120 / month`, the role description "Full administrator…" **[V]** |
| U-5 | **Pricing card bug** | "‎$۱۶۰ در مجموع· به‌جای ‎$۴۰" (missing space before the middle dot, and the "instead of" price equals the per-session price) **[V]** |
| U-6 | **Mobile pricing carousel** | At 375 px the RTL horizontal scroller opens mid-row: the free-intro card is cut off and there are no dots or arrows **[V]** |
| U-7 | **Missing trust architecture** | No About, team, clinical lead, address, contact, privacy, terms, FAQ page, or emergency page. The footer has a public "پنل مدیریت" (admin panel) link instead **[V]** |
| U-8 | **No forgot-password affordance** on sign-in **[V]** |
| U-9 | **Sign-up has no consent, age or password guidance**. The patient/therapist toggle sits on the same form **[V]** |
| U-10 | **Dates** | "۱۴۰۵ آذر ۱۹, پنجشنبه" (wrong order and a Latin comma). Admin tables show "۱۴۰۵/۸/۳۰, ۱۶:۴۳" **[V]** |
| U-11 | **Therapist onboarding UX** | "Licence country (ISO code)" as free text. Price in USD as free text. No document upload. No preview of the public profile **[V]** |
| U-12 | **Typographic slip** | "پرطرفدار‌ترین" has a stray ZWNJ before ترین **[V]** |
| U-13 | **Page titles and 404** | All titles are "RONAS" in Latin. The 404 is English, unstyled Next.js default **[V]** |
| U-14 | **Accessibility** | Sign-in email field has no accessible name **[V]**. Contrast of mist-grey small text on cream should be checked against WCAG AA **[S]** |

### Design system
The token vocabulary already exists (`text-mist`, `text-ink`, `border-line`, `rounded-card`, `rounded-btn`, `btn-primary`, `eyebrow`, `icon-tile`, `danger-wash`). What's missing is a **documented** system:
- a type scale for Persian (where line-height needs to be about 1.8–2.0 for body)
- status-chip semantics (session, payment and vetting statuses each with a Persian label, colour and icon)
- table and data-display patterns for RTL with mixed LTR data (emails, IDs, amounts)
- form validation patterns
- empty, loading and error states
- a date/number formatting utility (a single `formatJalaliDate`)
- a content style guide (register, glossary)

### Responsive
The mobile hero and nav are good. Fix the pricing carousel (U-6). Admin is desktop-oriented: acceptable, but tables need a card layout under 768 px **[S]**.

---

## B5. Cybersecurity, Privacy & Healthcare Compliance Specialist

### Executive assessment
For a service processing mental-health data of EU residents, the platform currently has **no visible legal basis, notice or rights mechanism**. The most privileged account has the weakest protection, and marketing claims overstate the controls. Some controls are genuinely well designed (read-logged inbox, opt-in sharing, write-only secrets, mandatory therapist 2FA). The baseline isn't there. *Legal conclusions below need review by qualified EU data-protection counsel.*

### Applicable frameworks (to be confirmed by counsel)
| Framework | Applies? | Basis |
|---|---|---|
| **GDPR** (incl. Art. 9 special-category health data, Art. 13 notices, Art. 28 processors, Art. 30 records, Art. 32 security, Art. 35 DPIA, Art. 37 DPO) | **Yes** | EU-based controller processing health data at scale |
| Member-state law (e.g. German BDSG, TMG/DDG Impressum, rules on the practice of psychotherapy, professional secrecy §203 StGB) | Likely | Depends on the operator's country and the therapists' professional status |
| UK GDPR / DPA 2018 | Likely | UK clients and therapists |
| HIPAA | **Probably not directly** (no US covered entity or insurance billing). US state privacy and health-data laws (e.g. Washington MHMDA, California) may apply to US users | Counsel to confirm |
| Cross-border telehealth licensing | **Yes, critical** | A therapist must be licensed where the *client* is located. The site claims this is enforced; vetting evidence says otherwise |
| ePrivacy / cookies | Low impact currently (Cloudflare cookieless analytics, a locale cookie) | Must be documented |
| EU AI Act / automated processing | Low. The intake risk-flagging is automated profiling on health data and should be disclosed | Art. 22 transparency |

### Findings (risk-rated)
| ID | Risk | Finding | Evidence |
|---|---|---|---|
| S-1 | **Critical** | Super-admin has no 2FA and can't enable it. The password was shared in plaintext in a chat during this engagement. The account is env-managed and can't be rotated in-app | `/auth/session` → `super_admin`, `twoFactorEnabled:false`. Security page text **[V]** |
| S-2 | **Critical** | No privacy notice, terms, imprint, consent or DSAR mechanism, while real third-party users (personal email domains) are already registered and some have booked sessions | Route probes 404. Admin user list **[V]** |
| S-3 | **Critical** | Unverified or false security claims in marketing: "end-to-end encrypted video, never recorded" (FAQ hedges: "never recorded *by default*"), "GDPR compliant", "data held in Europe", "2FA on every therapist account", "notes encrypted and every access logged" | No video vendor identifiable in client bundles. Hosting region unknown. Super-admin lacks 2FA **[V/S]** |
| S-4 | High | Missing security headers (HSTS, CSP, frame-ancestors, nosniff, Referrer-Policy, Permissions-Policy). `x-powered-by` exposed | Response headers **[V]** |
| S-5 | High | `/api` redirects to `http://…:8080/` (internal port, plaintext) | Redirect header **[V]** |
| S-6 | High | No account recovery: users who lose a password are locked out. Support will improvise identity verification | 404 **[V]** |
| S-7 | High | Payment secrets (Stripe/PayPal) are storable via the admin UI, so they sit in the DB. Encryption and access are unknown | Admin settings copy **[V]**, storage **[S]** |
| S-8 | High | Admin link in the public footer plus a single all-powerful `admin` role. No evidence of admin action audit logs (vetting history empty after approval) | **[V]** |
| S-9 | Medium | Account enumeration via sign-up ("account exists") | Bundle logic **[V]** |
| S-10 | Medium | WhatsApp and email used for payment coordination. Sensitive data could leak to Meta and mailbox providers despite the "don't include health info" hint | Copy **[V]** |
| S-11 | Medium | Calendar feed (.ics) and SMS reminders. Event titles and message content may reveal therapy to anyone with calendar or phone access. Feed URL secrecy unknown | Copy **[V]**, contents **[S]** |
| S-12 | Medium | Intake note called "private" though it is machine-scanned and admin-visible | **[V]** |
| S-13 | Medium | Full i18n catalog exposes the internal admin feature map on public pages | **[V]** |
| S-14 | Low | `robots.txt` has only Cloudflare content-signal comments and no sitemap. Admin docs reference internal repo paths | **[V]** |

### Missing (privacy programme)
Records of processing. DPIA for health data. Subprocessor list and DPAs (Cloudflare, Stripe, PayPal, video vendor, email/SMS provider, hosting). Retention schedule (clinical notes, messages, payments, intake). Breach-response runbook with 72-hour notification. DPO assessment. Data-subject request workflow (export, erase, rectify). Therapist-as-controller vs. platform-as-processor contracts. Transfer impact assessment for US vendors.

### Launch-blocking: S-1, S-2, S-3, S-4, S-5, S-6.

---

## B6. Senior Product Manager & QA Director

### Executive assessment
Feature *breadth* is high: intake, matching, booking, series booking, packages, subscriptions, gift codes, vouchers/contracts, groups, mood tracking, goals, messaging, reports, calendar sync, 2FA, RBAC and a docs hub. Feature *depth* and *coherence* are low. Several features exist visually but can't complete their job (manual payment, PayPal, crisis resources, vetting). Core recovery paths are missing (password reset), and the lifecycle doesn't close (sessions never complete). It's currently a collection of features more than a product.

### Features that exist visually but don't work end-to-end
| Feature | Gap |
|---|---|
| Bank-transfer payment | Enabled, with no email, WhatsApp or bank details configured |
| PayPal | Enabled, with no secret or webhook |
| Crisis resources | Copy refers to resources "below" that aren't rendered |
| Therapist vetting stages | All "passed" with no evidence, and the history is empty |
| Package discount | 10% in data, 0% in price |
| "Completed sessions", earnings, progress | Depend on a status transition that never happens |
| Admin calendar | Shows 0 events while 9 sessions exist (no past view) |
| Homepage therapists | Not bookable; not in the DB |
| "No waitlist" | No capacity logic; 1 therapist |

### Works technically, fails the user
- The sign-up error says "account exists" for any validation failure.
- Free-intro claim plus "continue to matching" right after a crisis flag.
- The therapist can set any cancellation window, so the patient-facing policy varies invisibly.
- "Email change only via support", with no support channel published.

### Missing workflows (P0/P1)
Password reset. Email verification enforcement (most users show "unverified"). Account deletion and data export. No-show handling. Session auto-completion. Therapist offboarding and patient reassignment. Refund request flow for the "first session guarantee". Contact and support channel. Complaint handling. Therapist document upload and expiry tracking.

### Release management
No evidence of environment separation: the live public domain holds test data ("تراپ تراپی", "therapis 1234 US") alongside real-looking sign-ups. **Separate staging from production before beta**, wipe test data, and define acceptance criteria per flow (Deliverable G).

---

# Phase 3: Cross-Disciplinary Challenge

| Tension | Positions | Resolution |
|---|---|---|
| **Crisis flag: block or continue?** | Clinician: hold the patient for human contact before matching. CEO: blocking loses conversions and may feel punitive. UX: a hard wall feels like rejection | **Resolved:** don't block. Show country-specific resources, require an explicit "I'm safe right now / I need help now" choice, and auto-create a care-team task with a defined response SLA during stated hours. The "continue" copy changes from "continue to matching" to a neutral "I understand; continue". |
| **Remove fictional therapists before real ones exist?** | CEO: an empty therapist section looks dead. Clinician and compliance: fictional "Dr." profiles are unethical and legally risky | **Resolved in favour of removal.** Replace with "Our therapists" explained through *criteria* and the vetting process, plus a "we're onboarding our founding therapists" waitlist. Not negotiable. |
| **Manual WhatsApp payments** | CEO: some diaspora clients prefer bank transfer and trust WhatsApp. Security: uncontrolled channel, Meta data processing | **Partially resolved:** keep bank transfer, but show bank details *in-app* after booking with the reference. No WhatsApp for payment. Email for receipts only. **Unresolved:** whether to launch with bank transfer at all (reconciliation burden) is a business call. Recommendation: Stripe-only for beta. |
| **"Text chat" sessions** | CEO: an accessible, cheap entry. Clinician: weaker evidence, higher risk-detection difficulty | **Unresolved; trade-off recorded.** If kept, label it as a distinct service with stated indications and exclusions, and require at least one video assessment first. |
| **Admin and docs hub** | Engineering: useful internal docs. Security: architecture maps in the production admin increase blast radius | **Resolved:** move the docs hub to the internal wiki or repo. Keep the admin for operations only. |
| **Tone: تو vs شما** | Persian UX: "تو" in the blog is intimate and works editorially. Clinician: intimacy is fine in essays but product UI must be consistent | **Resolved:** product UI uses **شما** everywhere. The blog may use "تو" as a deliberate editorial voice, documented in the style guide. |
| **Package vs subscription pricing** | CEO wants three options for anchoring. PM: options that are strictly dominated confuse | **Resolved:** either give the package a real discount (e.g. $36/session, cheaper than single but dearer than subscription) or remove it. |
| **2FA for patients** | Security: offer it. UX: mandatory 2FA would hurt onboarding | **Resolved:** mandatory for staff and therapists (staff currently fails). Optional for patients, promoted after the first booking. |
| **Automated risk screening disclosure** | Compliance: disclose automated profiling. UX: worried it feels surveilling | **Resolved:** a one-line, warm disclosure next to the note field (copy in Deliverable E). |

---

# Phase 4 / Deliverable H: Launch Readiness Scorecard

| # | Dimension | Score | Justification |
|---|---|---|---|
| 1 | Clinical credibility | **3** | Good educational writing, but fictional clinicians, non-functional vetting, no consent and no governance |
| 2 | Patient trust & emotional safety | **4** | Warm, non-stigmatising tone and a free intro, undermined by the empty crisis pathway and misleading "private" and security claims |
| 3 | Business positioning | **6** | A clear, differentiated niche and a strong emotional proposition. Missing legal identity and an "about" story |
| 4 | Commercial effectiveness | **3** | Contradictory prices and refund terms, a dominated package, broken payment methods, USD only |
| 5 | Operational readiness | **2** | No session completion, no recovery flows, empty audit trail, single super-role, test data in production |
| 6 | UI/UX quality | **6** | A polished marketing surface. Product and admin surfaces are inconsistent; trust pages missing |
| 7 | Persian copywriting | **6** | Marketing and blog are strong (8 on their own). UI strings, terminology and admin pull it down |
| 8 | RTL implementation | **7** | Solid foundation. Date formatting, mixed-direction tables and the mobile carousel need work |
| 9 | Technical architecture | **5** | A sensible stack and modular design; backend unverified. The lifecycle job is missing |
| 10 | Application security | **3** | Some good controls, but super-admin without 2FA, no headers, HTTP redirect, no recovery, enumeration |
| 11 | Privacy & compliance readiness | **1** | No notice, consent, terms, imprint, DSAR or DPIA, while processing Art. 9 data of real users |
| 12 | Performance & reliability | **4** | Heavy payloads (full catalog on every page), no visible monitoring; backend unverified |
| 13 | Functional completeness | **4** | Wide but shallow; key flows can't complete |
| 14 | Accessibility | **5** | Good intentions (skip link, aria, alt). Mislabelled nav, unlabelled input, unverified contrast |
| 15 | Mobile experience | **6** | Good hero and nav; pricing carousel and admin tables weak |
| 16 | **Overall launch readiness** | **2** | **NO-GO for public launch.** P0 blockers in clinical safety, privacy and security stand regardless of the other scores |

**Decision: Not ready for launch. Suitable only for limited internal testing (no real patients) until Stage 1 is complete. Then a controlled beta of ≤ 30 invited clients with ≥ 3 genuinely vetted therapists.**

---

# Deliverable C: Consolidated Findings Register

Effort: S ≤ 1 day, M ≤ 1 week, L ≤ 3 weeks, XL > 3 weeks. "Perspectives" lists which personas raised it.

### P0: Launch blockers

| ID | Category | Location | Problem & evidence | Recommendation | Acceptance criteria | Deps | Effort |
|---|---|---|---|---|---|---|---|
| F-01 | Clinical / Safety | Intake crisis screen, `crisisNotice` component, care-team chat, footer | The crisis text says "resources are below" but none render. No hotline numbers anywhere. "Continue to matching" CTA. Perspectives: Clinician, PM, UX | Build a country-aware emergency resource component (by the user's timezone or country plus a manual selector). Use it on intake, chat, footer and a dedicated `/fa/urgent-help` page | Every crisis surface shows ≥ 1 emergency number and ≥ 1 crisis line for the user's country. Resource list reviewed and signed off by the clinical lead. E2E test covers DE, UK, US, CA, and a fallback | F-02 | M |
| F-02 | Clinical / Ops | Admin, care team | A flagged intake is only counted. No task, owner or SLA | Auto-create a "safety follow-up" task with owner, due time and outcome. Publish care-team hours and response time | Flagged intake → task visible in admin within 1 minute. Outcome must be recorded to close. Weekly report of flags and response times | Clinical governance (F-05) | M |
| F-03 | Ethics / Legal | Homepage "Our therapists", blog bylines | Two fictional "Dr." profiles with photos. The DB has 1 approved test therapist | Remove now. Replace with a criteria-based section. Show real, consented profiles only, rendered from the DB | No hard-coded therapist content. Profiles come from approved DB records with a consent flag. Blog bylines reference real authors | — | S |
| F-04 | Clinical / Compliance | Therapist onboarding & vetting | Approval possible with junk licence data. No document upload. Empty status history | Require licence document, ID, professional-indemnity insurance and registry lookup link per jurisdiction. Two-person approval. Every stage change logged with actor and note. Licence expiry tracking | Can't approve without documents and verifier notes. History shows actor and timestamp for each change. Expired licence auto-suspends matching | F-12 | L |
| F-05 | Clinical governance | Organisation | No named clinical lead, consent-to-treatment, minors policy, complaints or escalation procedure | Appoint a clinical lead. Write the telehealth consent, confidentiality limits, age policy (18+ at launch), complaints and escalation procedure | Documents approved by a qualified clinician and counsel. Consent captured and versioned before the first booking | — | M |
| F-06 | Privacy / Legal | Site-wide | No privacy policy, terms, Impressum, cookie or subprocessor info. Real users already registered | Publish in fa and en. Footer links on every page | All pages link to privacy, terms, imprint and urgent help. Counsel sign-off recorded | Counsel | M |
| F-07 | Privacy / Legal | Sign-up, intake | No explicit Art. 9 consent, no age confirmation, no privacy notice at collection | Add separate consent checkboxes (terms, health-data processing, optional marketing) plus an 18+ confirmation. Store consent version and timestamp | Can't submit without required consents. Consent record retrievable per user. Withdrawal flow exists | F-06 | S |
| F-08 | Privacy | Patient settings | No self-service export or deletion. Email change only via support | Add "download my data" and "delete my account" with a retention explanation | A DSAR export is produced in ≤ 30 days (target: instantly). Deletion removes or pseudonymises per the retention policy | Retention policy | M |
| F-09 | Security | Super-admin account | `twoFactorEnabled:false`. Env-managed, can't enable 2FA or rotate in-app. Password shared in chat | Rotate immediately. Enforce TOTP or WebAuthn for every staff role including env accounts. Move to named personal admin accounts; keep the env account as break-glass only | Session API shows `twoFactorEnabled:true` for every staff user. Login without a second factor is impossible. Break-glass use alerts | — | S–M |
| F-10 | Truth in claims | Homepage, FAQ, therapist onboarding | Unverified claims: E2E video, "never recorded", GDPR, EU data, "licensed where you live", "2FA on every account", "no waitlist", "most popular" | Remove or qualify each claim until evidenced. Keep an evidence register (vendor DPA, region, architecture) | Every security or clinical claim maps to an evidence item reviewed by security and counsel | F-09, F-04, F-17 | S |
| F-11 | Security | Edge / Next.js / Cloudflare | No HSTS, CSP, frame-ancestors, nosniff, Referrer-Policy, Permissions-Policy. `x-powered-by` shown | Add headers in Next `headers()` or Cloudflare Transform Rules. Start CSP in report-only mode | securityheaders.com grade ≥ A. CSP with no `unsafe-inline` for scripts (nonce-based) | — | S |
| F-12 | Security | `/api` route | `301 → http://host:8080/api/` | Fix the proxy or redirect config so `/api` is handled on HTTPS without exposing the port | `curl -I /api` returns 404 or 308 to an HTTPS path on the same host | — | S |
| F-13 | Functional / Security | Auth | No password reset | Add forgot-password with a single-use, short-lived token, rate limiting and a notification email | E2E: request → email → reset → old sessions revoked. Tokens expire ≤ 60 min. Generic response whether or not the email exists | Email provider | M |
| F-14 | Commercial / Functional | Payment settings | PayPal and bank transfer enabled but unconfigured | Server-side: a gateway can't be enabled unless its required config validates. Disable both now | Toggling an unconfigured gateway on returns a validation error. Checkout never offers a broken method | — | S |
| F-15 | Commercial / Legal | Pricing, FAQ, booking, therapist policy | Four contradictory refund and cancellation statements, and the package discount isn't applied | One policy owned by the business, displayed from one config source everywhere. Fix the package price or the discount | A single policy text key is used on all surfaces. Price shown = price charged (automated test) | Business decision | M |
| F-16 | Ops / Data | Sessions | Past sessions stay `confirmed`. "Completed" = 0 | Scheduled job: after end + grace → `completed` unless the therapist marks `no_show` or `cancelled`. Therapist attendance confirmation | Sessions older than end+2h are never `confirmed`. Earnings and credits reconcile in tests | — | M |
| F-17 | Release mgmt | Environment | Test data and real-looking user data share the public instance | Separate staging and prod (DBs, Stripe keys, domains). Purge test records before beta. Inform real registrants per the privacy notice | Prod has no test therapists or clients. Staging uses Stripe test keys only | F-06 | M |

### P1: High priority

| ID | Category | Location | Problem & evidence | Recommendation | Acceptance criteria | Effort |
|---|---|---|---|---|---|---|
| F-18 | Clinical copy | Blog "first session" | "…doesn't change anything in your care" about risk disclosure | Replace (copy in E) | Clinical lead approves revised text | S |
| F-19 | Privacy copy | Intake note | Labelled "private" yet scanned and admin-visible | Honest disclosure (copy in E) | Copy reviewed by counsel | S |
| F-20 | Security | Sign-up | Any `invalid` shows "account exists" (wrong message plus enumeration). Client-supplied `role` | Field-level validation errors. Neutral response for duplicate emails. Verify the server allow-list for self-service roles (`client`, `therapist` → pending) | Weak password shows a password message. Tests confirm privileged roles can't be self-assigned | S |
| F-21 | Security | Footer | Public "پنل مدیریت" link | Show it only for staff sessions | Anonymous HTML contains no `/admin` link | S |
| F-22 | Security / Ops | Admin | Single `admin` role with all 22 permissions. No admin audit log evidence | Define least-privilege roles (care coordinator, billing, clinical lead, content). Append-only audit log of admin actions | Each admin mutation writes an audit record (actor, target, before/after). Review screen exists | M |
| F-23 | Commercial | Manual payments | WhatsApp and email payment negotiation | Show bank details in-app with the reference. Drop WhatsApp | No payment flow links to WhatsApp | S |
| F-24 | Legal | PayPal "owed to therapists" | Platform holds therapist funds | Legal review of payment-services exposure. Prefer Stripe Connect only | Counsel opinion on file | S (+legal) |
| F-25 | Business | Pricing headline | "for Iranians abroad" excludes Dari speakers. Counselling vs therapy conflated | New headline and service naming (E) | Copy approved | S |
| F-26 | UX / A11y | Header nav | `aria-label="پابرگ"` on the main nav | "منوی اصلی" | Screen reader announces correctly | S |
| F-27 | UX | Admin tables | Raw English enums | Map every enum to Persian labels via i18n | No raw enum visible in fa admin (lint check over status maps) | S |
| F-28 | UX | Sign-in | No forgot-password link. Email input has no accessible name | Add link (F-13) and `aria-labelledby` | axe: 0 critical issues on auth pages | S |
| F-29 | Clinical | Care-team messaging | Scope, staffing, hours and SLA undefined | Publish scope and hours in the chat header. Route to a qualified person | Header shows hours and expected reply time. Escalation path documented | S |
| F-30 | Ops | Vetting queue | An approved therapist appears under "awaiting review" | Fix the queue filter | Queue shows only pending/in-review | S |
| F-31 | Privacy | Calendar feed, SMS | Event titles and SMS may reveal therapy | Neutral titles ("RONAS appointment"), unguessable revocable feed tokens, no clinical words in SMS | Feed token rotation available. Content reviewed | S |
| F-32 | Commercial | Currency | USD only | EUR and GBP display at minimum; clarify VAT | Price shown in the user's currency where supported | M |
| F-33 | Ops | Therapist cancellation window | Per-therapist window varies invisibly | Platform-wide policy; therapist overrides only within limits and shown on booking | Booking page shows the exact policy for that session | S |
| F-34 | Business | Contact / support | No contact or support channel | A support email and contact form; response time stated | Present in the footer and help pages | S |

### P2: Medium

| ID | Area | Problem | Recommendation | Effort |
|---|---|---|---|---|
| F-35 | Perf / Security | Full ~950-key i18n catalog on every public page | Split namespaces per route (`NextIntlClientProvider` with `pick`) | S |
| F-36 | SEO | All titles "RONAS". English meta on fa pages. No sitemap. English default 404 | Per-page localized metadata, sitemap.xml, localized 404 | S |
| F-37 | RTL | Concatenated dates with a Latin comma | Central `Intl.DateTimeFormat('fa-IR-u-ca-persian')` utility | S |
| F-38 | Mobile | Pricing carousel opens mid-row in RTL; no affordance | Stack vertically < 640 px or add snap and dots, starting at the RTL start | S |
| F-39 | Copy | Terminology and register inconsistency | Glossary and style guide (E). Bulk-fix the catalog | M |
| F-40 | Onboarding | ISO code typed manually. Free-text USD price | Country select. Price bands defined by the platform | S |
| F-41 | Ops | Admin calendar shows future only | Add past-range and status filters | S |
| F-42 | Ops | Docs hub in production admin | Move to the internal repo or wiki | S |
| F-43 | Observability | No error monitoring evident | Add Sentry or equivalent (with PII scrubbing), uptime checks, structured logs | M |
| F-44 | Clinical | No modality or approach info | Add approach fields with plain-language explanations | M |
| F-45 | Trust | No About, team or clinical-lead page | Create one with real people and credentials | M |

### P3: Enhancements
F-46 outcome measures (PHQ-9/GAD-7) with consent. F-47 patient 2FA promotion. F-48 therapist profile preview and video intro. F-49 reporting dashboard (funnel, utilisation, cancellations). F-50 group-therapy clinical protocols. F-51 B2B/EAP contracts productisation. F-52 waitlist and capacity management. F-53 dark mode and reduced-motion audit.

---

# Section 7: What makes RONAS feel like an MVP

| Symptom | Evidence | What a mature clinic platform does |
|---|---|---|
| Hard-coded, fictional therapist profiles | Homepage vs DB | Profiles come from a verified directory, with registration numbers linkable to the regulator |
| No legal or trust pages | 404s | Privacy, terms, imprint, accessibility statement, clinical governance and complaints, all one click from every page |
| Contradictory numbers | Pricing, refunds, session length (45–50 vs 50 min) | One source of truth for policy, rendered everywhere |
| Admin speaks English enums inside Persian UI | Users, sessions, vetting | Fully localized back office with status chips and tooltips |
| Payment methods "on" but broken | Settings | Configuration validation and health checks per integration |
| Generic page titles, default 404 | All pages | Localized, helpful 404 with a path back to care |
| A crisis statement without a protocol | Intake | A safety pathway designed with clinicians, tested and audited |
| Test data on the public domain | Therapist "تراپ تراپی" | Strict environment separation |
| "Admin panel" link in the public footer | Footer | Staff entry on a separate subdomain behind SSO or 2FA |
| Feature breadth ahead of depth | Groups, gift codes, contracts, docs hub before password reset | A depth-first roadmap: every shipped flow can complete and recover |
| Single all-powerful role | Roles page | Least privilege, audit trails, periodic access review |
| Terminology drift | 3–4 words for the same concept | A glossary and content design ownership |

---

# Section 8: Competitive Benchmarking (indicative)

*From general industry knowledge; validate with a dedicated research pass, including Persian-language competitors, which weren't researched here.*

| Dimension | Benchmarks | Lesson for RONAS | RONAS differentiation opportunity |
|---|---|---|---|
| Therapist discovery | Psychology Today directory, Headway | Rich, verified profiles: approach, specialties, licence number and state, fees, intro video | Cultural fit (dialect, migration experience, family systems) as first-class, verified attributes |
| Matching | BetterHelp, Talkspace | Short intake → matches, with an easy switch | Be *transparent* about matching (the blog already promises this): show why each therapist was suggested |
| Trust & legal | HelloBetter (DE), Instahelp (AT) | Prominent clinical governance, data protection, certifications and imprint | An EU-grade privacy posture explained *in Persian*, a rare and powerful trust signal for diaspora users wary of surveillance |
| Booking & payment | Doctolib (EU) | Clear cancellation rules at the slot level, instant confirmation, reminders | Show policy at the moment of choice; avoid manual payment delays |
| Crisis handling | Large teletherapy platforms | Persistent "in crisis?" link with country resources | Persian-language crisis resources by country is genuinely differentiating and responsible |
| Content | HelloBetter, Headspace | Expert-reviewed content with reviewer attribution | The blog quality is already competitive; add reviewer credentials and dates |

Don't copy: subscription-first pricing pressure (BetterHelp-style criticism), unlimited-messaging promises, or opaque therapist pay.

---

# Deliverable D: Professionalisation Gap Analysis

| Dimension | Current MVP | Acceptable professional standard | Exceptional standard |
|---|---|---|---|
| Clinical | Good educational voice; no governance, consent or crisis protocol; fake profiles | Named clinical lead, consent, crisis protocol, verified licences, complaints process | Outcome measurement, supervision, published clinical quality report, culturally adapted protocols |
| Business | Strong niche; contradictory pricing; no legal identity | One price list, one policy, imprint, contact, Stripe-only | Transparent therapist economics, B2B/EAP channel, sliding scale funded transparently |
| Design | Polished landing; inconsistent product and admin | A documented design system, localized admin, trust pages | Accessibility certified (WCAG 2.2 AA), user-tested with diaspora participants across age groups |
| Content | Excellent blog; drifting UI terminology | Glossary, style guide, consistent شما | Content reviewed by clinicians with attribution; Dari-adapted variants |
| Technical | Sensible stack; unknown tests; lifecycle gaps | Lifecycle jobs, recovery flows, headers, monitoring, staging | SLOs, chaos and restore drills, automated security testing in CI |
| Security & privacy | Some good controls; no legal basis; super-admin without 2FA | GDPR documentation, DPIA, DPAs, 2FA for staff, audit logs | ISO 27001-aligned ISMS, external pentest, privacy dashboard for patients |
| Operations | Test data in prod; no completion; manual payments | Clean prod, automated status transitions, support desk | Capacity planning, therapist utilisation analytics, quality reviews |

---

# Deliverable E: Persian Content Improvement Report

### E.1 Style decisions (to approve)
1. **Register:** product UI = «شما» with plural verbs. The blog may keep «تو» as a declared editorial voice.
2. **Orthography:** «تأیید» (with hamza) everywhere. Ezafe on «ه» = «ـهٔ» (e.g. «منطقهٔ زمانی»). ZWNJ for «می‌»/«ها»/«ترین» only where standard (no ZWNJ before «ترین» in «پرطرفدارترین»).
3. **Service naming:** «روان‌درمانی» / «جلسهٔ درمانی» for therapy. Reserve «مشاوره» for counselling services only if actually offered.

### E.2 Glossary (single term per concept)
| Concept | ✅ Use | ❌ Retire |
|---|---|---|
| Matching | پیشنهاد درمانگر / یافتن درمانگر مناسب | همراه‌سازی، همتاسازی، هم‌تایابی، تطبیق |
| Password | رمز عبور | گذرواژه |
| Two-factor | تأیید دومرحله‌ای | احراز هویت دوعاملی |
| Confirm/approved | تأیید / تأییدشده | تایید |
| Package | بسته | پکیج |
| Refund | بازپرداخت | عودت وجه، بازگشت وجه |
| Conversation | گفت‌وگو | گفتگو |
| Invoice/billing | صورت‌حساب | صورتحساب |
| Intro call | جلسهٔ آشنایی رایگان | معارفه (acceptable but formal; pick one) |
| Care team | تیم همراهی روناس | تیم مراقبت (implies clinical care) |
| Monthly plan | طرح ماهانهٔ روناس | روناس کر |

### E.3 Copy replacements

| # | Location / key | Existing | Why inadequate | Recommended Persian | Tone / objective |
|---|---|---|---|---|---|
| 1 | Header nav `aria-label` | پابرگ | «پابرگ» means footer/footnote; wrong for the main menu | **منوی اصلی** | Accurate accessibility |
| 2 | Pricing heading | هزینه مشاوره برای ایرانیان خارج از کشور | Excludes Dari speakers; "counselling" ≠ therapy; missing ezafe; reads as an SEO phrase | **هزینهٔ جلسه‌ها؛ روشن و بی‌هزینهٔ پنهان** | Transparent, inclusive |
| 3 | Package card label | شروع حرفه‌ای | Meaningless for a patient ("professional start") | **بستهٔ چهارجلسه‌ای** | Plain description |
| 4 | Package detail | پکیج ۴ جلسه مشاوره | Glossary, service naming | **۴ جلسهٔ درمانی، قابل استفاده تا ۱۲۰ روز** | Concrete value |
| 5 | Package total | ‎$۱۶۰ در مجموع· به‌جای ‎$۴۰ | Wrong comparison and a spacing bug | If the discount is real: **‎$۱۴۴ در مجموع · به‌جای ‎$۱۶۰**. If not: **پرداخت یک‌جا: ‎$۱۶۰** | Honest arithmetic |
| 6 | Badge | پرطرفدار‌ترین | Stray ZWNJ; unverifiable claim | **پیشنهاد ما برای شروع** | Guidance, not a claim |
| 7 | Guarantee | بدون ریسک شروع کنید. امکان بازگشت وجه پس از جلسه اول. | Commercial cliché; contradicts other policies | **اگر نخستین جلسهٔ کامل با درمانگرتان برایتان مناسب نبود، تا ۷ روز پس از آن می‌توانید درخواست بازپرداخت کامل بدهید.** *(final terms to be set by the business)* | A specific, trustworthy promise |
| 8 | Card title "Session" | جلسه مشاوره | Service naming, ezafe | **جلسهٔ روان‌درمانی** | Clinical accuracy |
| 9 | Steps heading | سه گام تا کسی که از پیش می‌فهمدت. | Colloquial «تو»; clipped pronoun | **سه گام تا درمانگری که زبان و تجربهٔ شما را می‌شناسد.** | Warm, consistent register |
| 10 | Steps lede | بدون نوبت انتظار و بدون آنکه فرهنگت را از صفر توضیح بدهی… | «تو»; "no waitlist" unverifiable | **بی‌آنکه لازم باشد فرهنگ‌تان را از صفر توضیح دهید: یک پرسش‌نامهٔ کوتاه، پیشنهاد درمانگرانی متناسب با شما، و نخستین جلسه به وقت محلی خودتان.** | Reassuring, honest |
| 11 | Therapists heading | دارای مجوز، فارسی‌زبان، با گزینش دلسوزانه | «گزینش دلسوزانه» (compassionate selection) is semantically odd | **درمانگرانی دارای مجوز، با گزینشی دقیق** | Credibility |
| 12 | Therapists body | …پیش از دیدار با مراجعان، اعتمادش در عمل سنجیده شده است. | Vague, unverifiable | **مدارک و مجوز هر درمانگر پیش از همکاری بررسی می‌شود و پیش از پذیرش مراجع، در جلسه‌های آزمایشی با تیم بالینی ما ارزیابی می‌شود.** *(only once the process exists)* | Concrete process |
| 13 | Credential list | مسلط به فارسی و دری | Not true for every therapist | **مسلط به فارسی؛ زبان‌ها و گویش‌های هر درمانگر در صفحهٔ او آمده است** | Accurate |
| 14 | Credential list | با ورود دومرحله‌ای محافظت‌شده | Currently false for staff | Keep only after F-09: **حساب همهٔ درمانگران و کارکنان با ورود دومرحله‌ای محافظت می‌شود** | Evidence-based |
| 15 | Security feature body | ویدیوی رمزگذاری‌شدهٔ سرتاسری که هرگز ضبط نمی‌شود، با حریم خصوصی مطابق GDPR… | Unverified claims | Interim: **جلسه‌های ویدیویی رمزگذاری‌شده‌اند و ضبط نمی‌شوند. اطلاعات شما مطابق مقررات حفاظت از دادهٔ اتحادیهٔ اروپا (GDPR) نگهداری می‌شود.** *(each clause to be verified; "سرتاسری" only if true E2E)* | Accurate reassurance |
| 16 | `crisisNotice` | روناس خدمات بحران ارائه نمی‌دهد؛ در صورت خطر فوری با اورژانس محلی تماس بگیرید. | No actionable help | **روناس خدمات اورژانسی ارائه نمی‌دهد. اگر شما یا کسی در کنارتان در خطر فوری است، همین حالا با اورژانس تماس بگیرید: ۱۱۲ (اروپا)، ۹۹۹ (بریتانیا)، ۹۱۱ (آمریکا و کانادا).** + link: **خطوط حمایتی در کشور شما ←** | Calm, actionable. *Numbers to be verified by the clinical lead* |
| 17 | `crisisDetectedTitle` | لطفاً لحظه‌ای مکث کنید | Can feel like a reprimand | **ممنون که این را با ما در میان گذاشتید** | Validating |
| 18 | `crisisDetectedBody` | بخشی از نوشته شما نشان می‌دهد… منابع در پایین آمده است. روناس خدمات بحران نیست. | Promises resources that don't render | **از نوشته‌تان این‌طور برمی‌آید که شاید روزهای بسیار سختی را می‌گذرانید. اگر به آسیب‌زدن به خود فکر می‌کنید یا در خطر هستید، لطفاً همین حالا با یکی از شماره‌های زیر تماس بگیرید. یکی از اعضای تیم ما هم پیام شما را می‌بیند و در ساعت‌های کاری با شما تماس می‌گیرد.** *(the second sentence only once F-02 exists)* | Caring, direct, honest |
| 19 | `crisisContinue` | متوجه شدم — ادامه به همتاسازی | Transactional after a disclosure | **الان در امان هستم؛ ادامه می‌دهم** + secondary **همین حالا به کمک نیاز دارم** | Safety check-in |
| 20 | Intake note body | …این متن خصوصی می‌ماند. | Misleading | **این متن فقط برای یافتن درمانگر مناسب و بررسی ایمنی خوانده می‌شود و تنها در اختیار تیم بالینی روناس و درمانگر شما قرار می‌گیرد.** | Honest privacy |
| 21 | Blog, safety question | …تله نیست، و چیزی را در مراقبت از تو عوض نمی‌کند. | Clinically inaccurate | **این پرسش از همه پرسیده می‌شود و تله نیست. پاسخ صادقانه‌ات به درمانگر کمک می‌کند اگر لازم شد، با هم برنامه‌ای برای حفظ امنیتت بچینید.** | Honest, safe (keeps blog «تو») |
| 22 | Sign-up consent (new) | — | Missing | **☐ <شرایط استفاده> و <سیاست حریم خصوصی> را خوانده‌ام و می‌پذیرم.** / **☐ موافقم روناس اطلاعات مربوط به سلامت روانم را که خودم وارد می‌کنم، برای یافتن درمانگر و ارائهٔ خدمات پردازش کند. می‌دانم هر زمان می‌توانم این رضایت را پس بگیرم.** / **☐ ۱۸ سال یا بیشتر دارم.** | Clear, explicit consent |
| 23 | Sign-in (new) | — | No recovery | **رمز عبورتان را فراموش کرده‌اید؟** | Recovery |
| 24 | Reset sent (new) | — | — | **اگر حسابی با این ایمیل وجود داشته باشد، پیوند تغییر رمز عبور تا چند دقیقهٔ دیگر برایتان فرستاده می‌شود.** | Neutral, no enumeration |
| 25 | `invalidCredentials` | ایمیل یا گذرواژه درست نیست. | Glossary | **ایمیل یا رمز عبور درست نیست.** | Consistency |
| 26 | `accountExists` (on sign-up) | حسابی با این ایمیل از قبل وجود دارد. | Enumeration and shown for any error | Duplicate: **اگر پیش‌تر با این ایمیل ثبت‌نام کرده‌اید، از صفحهٔ ورود وارد شوید.** Weak password: **رمز عبور باید دست‌کم ۱۰ نویسه داشته باشد.** | Specific, safe |
| 27 | `unauthorized` (admin) | مشکلی پیش آمد. لطفاً دوباره تلاش کنید. | Hides a session-expiry cause | **نشست شما به پایان رسیده است. لطفاً دوباره وارد شوید.** | Actionable |
| 28 | `carePlanName` | روناس کر | Transliteration of "care" | **طرح ماهانهٔ روناس** | Natural Persian |
| 29 | `payLede` | برای قطعی شدن جلسه، پرداخت (از طریق ایمیل یا واتس‌اپ) انجام می‌شود… | WhatsApp payment, friction | **برای قطعی‌شدن جلسه، مبلغ را به حساب زیر واریز کنید و کد پیگیری را در شرح واریز بنویسید. پس از دریافت، تأیید جلسه برایتان ایمیل می‌شود.** | Clear, in-app |
| 30 | Admin header date | ۱۴۰۵ آذر ۱۹, پنجشنبه | Order and Latin comma | **پنجشنبه ۱۹ آذر ۱۴۰۵** | Correct formatting |
| 31 | Admin table dates | ۱۴۰۵/۸/۳۰, ۱۶:۴۳ | Latin comma | **۱۴۰۵/۰۸/۳۰ · ساعت ۱۶:۴۳** | Consistency |
| 32 | Enums | client / super_admin / therapist | English | **مراجع / مدیر ارشد / درمانگر** | Localized |
| 33 | Enums | approved / passed / rejected | English | **تأییدشده / قبول / رد** | Localized |
| 34 | Enums | cancelled_by_client / _therapist / _admin | English | **لغو از سوی مراجع / درمانگر / مدیر** | Localized |
| 35 | Enums | unpaid / paid / covered / refunded | English | **پرداخت‌نشده / پرداخت‌شده / زیر پوشش طرح / بازپرداخت‌شده** | Localized |
| 36 | Enums | 50 min (video) | English | **۵۰ دقیقه · ویدیویی** | Localized |
| 37 | Pricing admin | $120 / month · 4 sessions / month | English | **‎$۱۲۰ در ماه · ۴ جلسه در ماه** | Localized |
| 38 | 404 page | This page could not be found. | English, unstyled | **این صفحه پیدا نشد.** / **شاید نشانی تغییر کرده باشد. می‌توانید به صفحهٔ اصلی برگردید یا درمانگر مناسب خود را پیدا کنید.** | Gentle, helpful |
| 39 | `<title>` home | RONAS | Generic | **روناس · روان‌درمانی آنلاین به زبان فارسی** | Identity, SEO |
| 40 | Meta description (fa) | English text | Wrong language | **روان‌درمانی آنلاین با درمانگران فارسی‌زبانِ دارای مجوز، به وقت محلی شما، هر جای دنیا که باشید.** | SEO, clarity |
| 41 | Footer (new links) | — | Missing | **حریم خصوصی · شرایط استفاده · اطلاعات حقوقی · تماس با ما · در شرایط اضطراری** | Trust |
| 42 | Care-team chat header (new) | — | Scope unclear | **تیم همراهی روناس، روزهای کاری ساعت ۹ تا ۱۸ (به وقت اروپای مرکزی) پاسخ می‌دهد؛ معمولاً تا یک روز کاری. این گفت‌وگو جای جلسهٔ درمانی یا کمک اضطراری نیست.** *(hours are placeholders)* | Expectation-setting |
| 43 | Licence country (therapist form) | کشور مجوز (کد ISO) | Technical jargon | **کشوری که مجوز فعالیت‌تان را صادر کرده است** (dropdown) | Human |
| 44 | Session price (therapist form) | قیمت هر جلسه (دلار) | Conflicts with platform pricing | **سطح تعرفه** (select from platform bands) | Coherence |
| 45 | `stepsEyebrow` | مسیر | Too abstract | **چطور شروع کنیم** | Clarity |
| 46 | Free intro (consistency) | معارفهٔ رایگان ۱۵ دقیقه‌ای | Fine; pick one term site-wide | **جلسهٔ آشنایی رایگانِ ۱۵ دقیقه‌ای** | Warmer than «معارفه» |

---

# Deliverable F: Technical Remediation Plan

| # | Change | Where (inferred) | Notes & tests |
|---|---|---|---|
| T-1 | Security headers | `next.config` `headers()` or Cloudflare Transform Rules | HSTS (`max-age=31536000; includeSubDomains`; preload later), CSP with nonce (report-only first), `frame-ancestors 'none'`, nosniff, `Referrer-Policy: strict-origin-when-cross-origin`, Permissions-Policy (camera/mic only on the session route). Disable `poweredByHeader`. Test: header snapshot test in CI |
| T-2 | `/api` redirect | Reverse proxy (nginx/Caddy/Go router) | Stop the trailing-slash redirect to the upstream origin. Test: `curl -I` contract test |
| T-3 | Staff 2FA enforcement | Go auth module; env super-admin bootstrap | Require TOTP/WebAuthn for `admin`/`super_admin`/custom staff roles. The env account must enrol at first login or be disabled outside break-glass. Test: authz integration tests |
| T-4 | Password reset | `/api/v1/auth/password-reset/{request,confirm}`; `/fa/forgot-password`, `/fa/reset-password` | Hashed single-use tokens, 60-min TTL, rate limit per IP and per email, revoke sessions on reset, notification email. E2E with a mail catcher in staging |
| T-5 | Sign-up hardening | `auth/sign-up` handler + client form | Server allow-list for roles. Therapist → `pending`. Structured field errors. Neutral duplicate handling. Unit plus negative tests |
| T-6 | Consent records | New `consents` table (user_id, type, version, granted_at, withdrawn_at, ip_hash) | Migration plus UI. Block intake/booking without the required consents |
| T-7 | DSAR export & delete | `/api/v1/me/export`, `/api/v1/me` DELETE + job | Respect the retention policy (payments kept for tax law, clinical notes per professional rules) |
| T-8 | Session lifecycle job | Go background worker (cron or ticker with advisory lock, consistent with migrations using advisory locks) | `confirmed` → `completed` after end + grace, unless marked otherwise; therapist `no_show` action; package/credit reconciliation. Idempotent; tests with a frozen clock |
| T-9 | Gateway config validation | Payment settings service | Reject `enabled=true` without the required config; health check per gateway on the admin page |
| T-10 | Pricing single source | Pricing service and the `/pricing` API | Compute display strings from the same numbers that are charged. Fix `discountBps` vs `priceCents`. Contract test: display price = Stripe price |
| T-11 | Policy single source | Config table `policies` (cancellation hours, refund rule) | All surfaces read the same keys; therapist overrides bounded |
| T-12 | Crisis resources | `crisis_resources` table (country, name_fa, name_en, phone, url, hours, verified_by, verified_at) plus component | Country inferred from timezone, user-overridable. Staleness alert at 6 months |
| T-13 | Safety follow-up tasks | `safety_tasks` table plus admin queue | Created on `crisisFlagged`. SLA timers, outcome required |
| T-14 | Vetting evidence | `therapist_documents` (object storage with encryption, AV scan, signed URLs) plus mandatory notes and actor on transitions | Fix the queue filter; history from the audit log |
| T-15 | Admin audit log | Middleware on all admin mutations → append-only table | Includes reads of message threads (already claimed) |
| T-16 | i18n split | next-intl `pick` per route; separate admin namespace bundle | Measure public HTML size before and after (target < 80 KB) |
| T-17 | Metadata & 404 | `generateMetadata` per route, `not-found.tsx` localized, `sitemap.ts` | Lighthouse SEO ≥ 95 |
| T-18 | Date utility | `formatDate(locale, date, style)` with the Persian calendar | Replace ad-hoc concatenations; snapshot tests |
| T-19 | Observability | Sentry (scrubbed), uptime, structured logs, alerting | No PII or health data in logs (log-scrubbing test) |
| T-20 | Environments | Staging with Stripe test keys, separate DB, seed data; prod purge script | Deploy pipeline gates: tests, migrations dry-run, header check |
| T-21 | Verification backlog (needs source) | — | Object-level authorization on `/me/*` and `/admin/*`; booking concurrency (unique constraint on therapist+slot); Stripe webhook signature and idempotency; password hashing (argon2id/bcrypt); encryption-at-rest claims and key management; backups and restore drill; rate limits |

---

# Deliverable G: Prioritised Implementation Backlog

| Task | Description | Priority | Findings | Expected outcome | Acceptance criteria | Deps | Effort |
|---|---|---|---|---|---|---|---|
| G-01 | Rotate super-admin credential; enforce staff 2FA | P0 | F-09 | Admin takeover risk removed | All staff `twoFactorEnabled:true`; break-glass documented | — | S |
| G-02 | Remove fictional therapists and unverified claims | P0 | F-03, F-10 | Truthful marketing | Claims register signed off | — | S |
| G-03 | Disable unconfigured gateways + server validation | P0 | F-14 | No broken checkout | Validation test passes | — | S |
| G-04 | Security headers + `/api` redirect fix | P0 | F-11, F-12 | Baseline web security | Header grade A; no HTTP redirect | — | S |
| G-05 | Crisis resources component + urgent-help page | P0 | F-01 | Actionable help everywhere | Clinical sign-off; E2E per country | Clinical lead | M |
| G-06 | Safety follow-up task queue + SLA | P0 | F-02, F-29 | Human response to risk | Task created ≤ 1 min; outcome required | G-05, F-05 | M |
| G-07 | Legal pages (privacy, terms, imprint, subprocessors) | P0 | F-06 | Lawful transparency | Counsel sign-off | Counsel | M |
| G-08 | Consent capture + 18+ gate + consent table | P0 | F-07 | Lawful basis for Art. 9 | Can't proceed without consent; records stored | G-07 | S |
| G-09 | Password reset flow | P0 | F-13 | Account recovery | E2E passes | Email provider | M |
| G-10 | Vetting with documents, audit trail, two-person approval | P0 | F-04, F-30 | Verified therapists only | No approval without docs; history complete | Storage | L |
| G-11 | Single pricing and refund policy | P0 | F-15, F-33 | Coherent commerce | Display = charge; one policy text | Business decision | M |
| G-12 | Session lifecycle job | P0 | F-16 | Accurate operations data | No stale `confirmed` | — | M |
| G-13 | Staging/prod separation + prod purge | P0 | F-17 | Clean production | No test records in prod | G-07 | M |
| G-14 | Clinical governance pack (consent to treatment, escalation, complaints) | P0 | F-05 | Clinical accountability | Approved documents live | Clinical lead, counsel | M |
| G-15 | DSAR export/delete | P1 | F-08 | GDPR rights | Self-service works | Retention policy | M |
| G-16 | Sign-up error handling + role allow-list verification | P1 | F-20 | Correct UX; no escalation path | Tests pass | — | S |
| G-17 | Least-privilege roles + admin audit log | P1 | F-22, F-21 | Accountability | Audit entries for all mutations | — | M |
| G-18 | Persian copy pass (glossary + 46 replacements) | P1 | F-18, F-19, F-25, F-26, F-39 | Coherent voice | Catalog lint: retired terms = 0 | Style approval | M |
| G-19 | Admin enum localization + date utility | P1 | F-27, F-37 | Professional back office | No raw enums in fa | — | S |
| G-20 | In-app bank transfer details; drop WhatsApp | P1 | F-23 | Lower friction & risk | No WhatsApp link in payment flows | — | S |
| G-21 | Contact/support channel; About and clinical lead page | P1 | F-34, F-45 | Trust | Pages live | Real people | M |
| G-22 | Calendar/SMS privacy | P1 | F-31 | Discreet reminders | Neutral titles; revocable token | — | S |
| G-23 | i18n split, metadata, sitemap, 404 | P2 | F-35, F-36 | Perf & SEO | HTML < 80 KB; Lighthouse SEO ≥ 95 | — | S |
| G-24 | Mobile pricing layout | P2 | F-38 | Mobile clarity | Visual regression test at 375 px | — | S |
| G-25 | Therapist onboarding UX (country select, price bands, preview) | P2 | F-40 | Better supply quality | Usability test with 3 therapists | G-10 | M |
| G-26 | Observability stack | P2 | F-43 | Incident detection | Alerts tested | — | M |
| G-27 | EUR/GBP display & VAT clarity | P2 | F-32 | Conversion | Prices localized | Accountant | M |
| G-28 | Modality/approach fields | P2 | F-44 | Better discovery | Shown on profiles | — | M |
| G-29 | Source-code verification audit (T-21) + staging pentest | P1 | — | Verified backend | Report with no open critical/high issues | Source access | L |

---

# Deliverable I: 30-Day Improvement Plan

**Mandatory launch requirements (Weeks 1–4) are separated from enhancements. Not everything fits in 30 days: G-10 (full vetting) and legal sign-off may run past day 30, which pushes beta accordingly.**

### Week 1: Stop the bleeding (days 1–7)
- G-01 rotate and enforce staff 2FA (day 1).
- G-02 remove fictional profiles and unverified claims (day 1–2).
- G-03 disable PayPal and bank transfer (day 1).
- G-04 headers and the `/api` redirect (day 2–3).
- Business decisions: one price list, one refund and cancellation policy, Stripe-only for beta, launch countries (day 3–5).
- Engage EU data-protection counsel and name a clinical lead (day 1–7).
- Grant source access and start G-29 (code verification), in parallel.

### Week 2: Safety and recovery (days 8–14)
- G-05 crisis resources (clinical lead verifies numbers per launch country).
- G-09 password reset.
- G-12 session lifecycle job.
- G-16 sign-up fixes.
- G-13 stand up staging; move all testing there.

### Week 3: Lawful basis and governance (days 15–21)
- G-07 legal pages (drafts from counsel), G-08 consent capture.
- G-14 clinical governance pack, G-06 safety task queue.
- G-11 pricing and policy single source implemented.
- G-18 copy pass part 1: safety, consent, pricing and auth strings.

### Week 4: Supply and verification (days 22–30)
- G-10 vetting with documents (MVP version: upload, two-person approval, audit trail).
- Onboard and genuinely vet ≥ 3 real therapists for the launch countries.
- G-17 audit log (admin mutations), G-21 contact and clinical-lead page.
- G-13 purge production, notify existing registrants under the new privacy notice.
- **Readiness review (day 30):** re-score; go/no-go for controlled beta.

### After day 30 (enhancements)
G-15 DSAR self-service (if not done), G-19/G-23/G-24 polish, G-20, G-22, G-25–G-28, then P3 items.

---

# Deliverable J: Source-Code Verification Addendum (`D:\GitHub\Ronas`, HEAD `6b943f6`)

The repository was reviewed read-only after the black-box audit. This section **supersedes** earlier "[S] suspected" labels where they conflict.

### J.1 Corrections to the black-box findings
| Earlier finding | Status after code review |
|---|---|
| F-13 "No password reset" | **Partly wrong, and the real gap is different.** The backend has `/auth/password/forgot` and `/auth/password/reset`: argon2id, a hashed single-use token, and every refresh token is revoked on reset (`auth/verification.go`). But `ForgotPassword` **never sends the email** (the code comment says "it does not send mail"), and the web app has **no reset page**. The super-admin is excluded by design. **The same is true for email verification:** tokens are created at sign-up, but no email is sent and no `/verify` page exists. That's why most users show as "unverified". Effort drops from M to S–M: wire the email and add two pages. |
| F-20 "Client-supplied `role` at sign-up" | **Not exploitable.** `coerceRole` maps anything except `therapist` to `client` (`auth/secret.go:48`). The "account exists for any error" UX bug is confirmed: duplicate email and weak password both return `invalid` (`auth/service.go:294`). |
| S-3 "E2E encrypted video" | Video is **Daily.co** (a US provider) with private rooms, no recording, no screen share and knocking disabled (`video/daily.go`). Nothing in the code establishes **end-to-end** encryption: SFU calls are encrypted per hop. "Never recorded" is supported by the code; "end-to-end" is not. |
| "Notes/messages encrypted" claim | **Verified.** Intake notes, care messages and reports are sealed with AES-256-GCM (`platform/crypto/cipher.go`). Production refuses to start without `DATA_ENCRYPTION_KEY`. Caveats: a single key derived with SHA-256 (no KDF or rotation), and the key lives in the same `.env` as the DB credentials. |
| "Every access logged" claim | **Only partly true.** `audit.Record` is called only for care-message reads and shared-progress reads. **No admin mutation is audited.** Vetting history writes a log only on `/status` changes, never on vetting-step changes or admin-created therapists (`admin/therapists.go:679`), which explains the empty history. |
| Session cookie | **Verified good.** HttpOnly, `SameSite=Lax`, `Secure` when the origin is HTTPS. 15-minute access JWT and 7-day refresh token stored server-side (revocable) (`auth/cookies.go`, `platform/jwt/token.go`). |
| Stripe and PayPal webhooks | **Verified good.** Stripe `ConstructEvent` signature check; PayPal `verify-webhook-signature`; idempotency keys on transfers and payment events. |
| Booking concurrency | **Good.** Transaction-scoped advisory locks per client and therapist, plus row locks (`bookings/service.go:146–160`). There's no DB-level exclusion constraint on `(therapist_id, starts_at)` as a second line of defence (P3). |
| Crisis screening | **Better than it looked, with a new privacy issue.** Keywords plus a Claude Haiku classifier screen intake notes, care messages and reports. It **fails safe** (any error counts as crisis). The new issue: **the patient's free text (up to 2,000 characters) is sent to Anthropic's US API.** That's an undisclosed subprocessor and an international transfer of Art. 9 data. Matching also calls Anthropic, but sends only the concern categories and dialect (pseudonymous, lower risk). **A crisis flag on an intake or message notifies nobody.** Only *reports* trigger a content-free email to `SupportEmail`, and only if that is configured. |
| Session lifecycle (F-16) | **Confirmed in code.** Nothing ever sets `status = 'completed'`. Earnings, package rules (`domain/payments/packages.go:19`) and history all depend on it. |
| Dev email gallery | `/api/dev/emails` returns 404 when `Production` is true. Confirm `APP_ENV=production` on the live host. |

### J.2 New verified findings (code-level)
| ID | Sev | Finding | Evidence | Fix |
|---|---|---|---|---|
| J-01 | **P0** | **The role and permission matrix is never enforced.** `RequirePermission` is defined but never used. Every admin route, including payment secrets (`/admin/settings`), refunds, roles and pricing, sits behind plain `RequireAdmin`, so any staff account has full power. Any `admin` can also create more admins | `platform/authz/middleware.go:157`; no callers; `admin/handler.go:31`, `payments/handler.go:54–63` | Route-by-route `RequirePermission`, starting with settings, refunds, roles, pricing and user roles |
| J-02 | **P0** | **Staff accounts don't need 2FA.** `RequireAdmin` doesn't check `p.TwoFactor` (therapists do). The super-admin is a "protected" role that `RequireUnprotected` *blocks* from setting up 2FA at all | `middleware.go:135–148, 179–190`; `auth/handler.go:82–86` | Require `TwoFactor` for all staff. Allow the env super-admin to enrol TOTP (store the secret in the DB) or treat it as break-glass only |
| J-03 | **P0** | **Anthropic is an undisclosed health-data subprocessor** (see J.1) | `domain/messaging/crisis.go`, `account/service.go:274`, `care/messages.go:107`, `care/reports.go:101` | DPA plus transfer mechanism with Anthropic (or an EU-hosted model). Disclose it in the privacy notice. Consider redaction. Document as automated processing |
| J-04 | **P0** | **Crisis flags on intake and messages alert no one** | No notify call on `IntakeCrisisFlagged` or `Message.CrisisFlagged`; only `care/reports.go` → `notify/sender.go` | Content-free staff alert plus a safety task (G-06) for every flag |
| J-05 | **P0** | **No licence-jurisdiction enforcement.** Matching and booking never compare the client's country with the therapist's `license_country`, which contradicts "licensed where you live" | `matches/service.go:3` (comment states it), `bookings/book.go` | Filter matches and block booking across jurisdictions (product and legal decision) |
| J-06 | P1 | **Reschedule skips the vetting check**, so a booking can be moved onto a suspended or unapproved therapist | `bookings/book.go:743` | Use `approvedTherapist()` |
| J-07 | P1 | **Therapist 2FA bypass on some routes.** `GET /bookings/:id`, `POST /bookings/:id/cancel`, `GET /groups/:id`, feed-token and connections use `RequireAccess` without the therapist 2FA check. Not cross-tenant | `bookings/handler.go:34` etc. | Shared middleware enforcing therapist 2FA |
| J-08 | P1 | **No rate limiting anywhere** (API or nginx): sign-in, sign-up, forgot, gift-code preview, messages | No limiter in code; no `limit_req` in `deploy/nginx` | nginx `limit_req` zones for `/api/v1/auth/*` and gift preview, plus a per-account lockout or backoff |
| J-09 | P1 | **Calendar feed token stored in plaintext and never revocable** (it's 24 random bytes; event titles are neutral, "RONAS session") | `calendar/service.go:211–261`, `model/auth.go:19` | Store a hash, add rotate/revoke, rotate on password reset |
| J-10 | P1 | **`docker-compose.yml` publishes Postgres on `0.0.0.0:5432` with `ronas/ronas` credentials.** If this file is used on the production host, the database is internet-reachable unless a firewall blocks it | `deploy/docker-compose.yml` | Remove the `ports:` mapping (or bind `127.0.0.1`). Strong secret from env. **Check the live host firewall now** |
| J-11 | P1 | **`/api` → `http://host:8080/api/`.** nginx's automatic trailing-slash redirect on `location /api/` builds an absolute URL from its internal port | `deploy/nginx/nginx.conf:26, 64` | `absolute_redirect off;` (or `port_in_redirect off;`) in the server block |
| J-12 | P1 | **No security headers in Next or nginx** (confirms F-11) | `apps/web/next.config.ts`; nginx has only `server_tokens off` | `headers()` in next.config, or `add_header` in nginx |
| J-13 | P2 | **No CI pipeline** (no `.github/workflows`), and no backup or restore tooling in `deploy/` | Repo tree | GitHub Actions: `go test`, `vitest`, lint, typecheck, migration dry-run. Nightly `pg_dump` to encrypted off-site storage plus a restore drill |
| J-14 | P2 | **Admin hard-delete** removes the user, account, tokens and 2FA rows. Retention for bookings, payments and messages isn't defined (orphans or FK cascade needs checking) | `admin/users.go:309–335` | A retention policy decides between pseudonymise and keep (tax records) and delete (health text) |
| J-15 | P3 | Images allowed from `picsum.photos` and `images.unsplash.com` (placeholder or stock remnants) | `next.config.ts` | Self-host final imagery; remove the remote patterns |
| J-17 | P1 | **`CLAUDE.md` doesn't match the code in three places:** "Compose publishes exactly one port, 127.0.0.1:8080; Postgres never published" (false); "E2EE video" (not established); the crisis comment says "fails open" while the behaviour is fail-*safe* (flags on error), which is correct behaviour but confusing wording. AI agents and new engineers follow this file | `CLAUDE.md`, `deploy/docker-compose.yml` | Correct the docs and the compose file; keep the guard test green |
| J-16 | Good | Containers run non-root (`USER 65532`, `USER node`). Secrets are gitignored (only `.env.example` tracked). Production fails closed without an encryption key. Request logs record route patterns, not tokens. Admin-read auditing exists for messages | Dockerfiles, `.gitignore`, `crypto/cipher.go`, `httpserver/server.go:137` | Preserve |

### J.3 Tests
Run locally on 11 Dec 2026 (Windows, Go 1.26.3; the integration tests start their own embedded Postgres).

| Suite | Result |
|---|---|
| Web (`vitest`) | ✅ 11 files, 166 passed, 2 expected-fail |
| Go: 14 packages (auth primitives, crypto, jwt, password, payments, paypal/anthropic gateways, video, notify, seed, migrations, superadmin…) | ✅ pass |
| Go `platform/config` → `TestComposePublishesOnlyTheLoopbackEdgePort` | ❌ **Fails.** `published ports = [5432:5432 127.0.0.1:1090:8080], want only 127.0.0.1:8080:8080`. The project's own guard test catches J-10, and `CLAUDE.md` says Postgres is never published |
| Go `model` → `TestSchemaMatchesModelsAndSeed` | ❌ Fails: "foreign keys got 48 want 36". The schema grew (admin roles, vouchers, status logs) and the test wasn't updated |
| Go `integration` → `TestEveryRouteEnforcesItsGate` | ❌ Fails: expects `GET /api/v1/pricing` to be 401, but it is intentionally public. The route-gate test is out of date, so new routes can be added without the gate sweep catching them |
| Go `integration` → `TestPhase5`, `TestPhase6`, `TestPhase7` | ❌ Fail (matching candidates and tier caps, booking/checkout expectations). Pricing and tier defaults changed without updating the tests |

**Verdict:** the test *investment* is strong (route-gate sweep, super-admin sweep, webhook replay, money-split tests, DST cases). But **the suite is red on `main`**, which breaks the project's own rule that "`go test ./...` must pass". There's no CI to stop this (J-13). A red suite means regressions in money and authorization code currently go undetected.

**Pricing root cause (supports F-15):** the seed sets the session at $50 and the package at $180 (4 × $45 = 10% off), which is coherent. The live DB has session $40 and package $160 with `discountBps:1000` still set. The admin edited prices, but the package price isn't derived from the session price and discount, so the stored "10% discount" became fiction. Fix: compute the package price from `sessionPrice × count × (1 − discount)`, or validate it on save.

### J.4 Revised scores (code-informed)
| Dimension | Black-box | Code-informed | Why |
|---|---|---|---|
| Technical architecture | 5 | **6** | Clean modular packages, domain separation, sound locking and idempotency |
| Application security | 3 | **4** | Strong primitives (argon2id, AES-GCM, signed webhooks, scoped queries, no IDOR found). Broken policy layer (J-01, J-02, J-08) |
| Privacy & compliance | 1 | **1** | Unchanged. The Anthropic transfer (J-03) adds to the gap |
| Functional completeness | 4 | **4** | Reset and verify flows are half-built; lifecycle missing |
| **Overall launch readiness** | 2 | **2** | **Still NO-GO.** New P0s J-01…J-05 |

---

## Appendix: Evidence log (selected)
- Response headers for `/fa`: only `Cache-Control`, `vary`, `x-powered-by: Next.js`, `link` (hreflang + font preload), `Set-Cookie: NEXT_LOCALE`. No security headers.
- `GET /api` → `301 Location: http://ronas.amirhosseinn.com:8080/api/`.
- `GET /fa/{privacy,terms,legal,imprint,contact,about,forgot-password,reset-password,crisis,faq}` → 404. `/sitemap.xml` → 404.
- `GET /api/v1/auth/session` (as admin) → role `super_admin`, `twoFactorEnabled:false`.
- `GET /api/v1/pricing` → `sessionPriceCents:4000`; package `priceCents:16000, sessionsCount:4, discountBps:1000`; plan `12000/month, 4 sessions`; `tierMaxPrices {standard:4000, reduced:3000, sliding:4000}`, `tierDiscounts {reduced:2500, sliding:4000}`.
- Admin → Payment settings: PayPal on, secret and webhook "not set"; bank transfer on, email, WhatsApp and details empty.
- Admin → Therapists: 1 therapist, licence "1234", country "US", approved; vetting history empty; shown under "awaiting review".
- Admin → Sessions: 9 records. Sessions dated 1405/8/10–9/1 still `confirmed`. Amounts $32/$40/$50.
- Admin → Dashboard: "completed in last 30 days: 0", "cancelled: 3", "crisis-flagged: 0".
- Client bundle: sign-up `role` sent from the client. `"invalid"===e.error ? "accountExists" : "generic"`. Intake → `crisisFlagged` → crisis screen → "continue".
- Accessibility tree: `banner > navigation "پابرگ"`; sign-in `textbox type=email` with no name.

*Prepared as an independent assessment. Clinical policies, legal interpretations and compliance decisions in this report are recommendations and need review by qualified clinicians and EU data-protection counsel before adoption.*
