# RONAS — Product Design Report (Simple Version)

*Imagine I'm sitting with you on a soft rug, explaining the whole app like a story.*

---

## What is RONAS?

**RONAS is a safe online room** where Persian-speaking people far from home can talk to a real therapist who **speaks their language and understands their culture**.

It is **not** for emergencies. If someone is in danger, we show **emergency phone numbers** right away — like a big red "get help now" sign on the door.

---

## The Big Design Idea

We wanted the app to feel like **stepping into a warm home**, not a cold hospital.

| Design choice | Why (in simple words) |
|---|---|
| **Warm colors** (cream, saffron, pomegranate red, teal) | Feels like tea, rugs, morning light — familiar and calm |
| **Persian details** (rug patterns, woven cards, soft frames) | "I belong here" without being fake or cartoonish |
| **Two languages: فارسی + English** | Persian is equal, not an afterthought — page flips direction (RTL), different logo, Vazirmatn font |
| **Round buttons, gentle steps** | Small scary steps, not one big scary form |
| **Privacy always visible** | Lock on the door — encrypted video, careful data, no spying |

**Brand voice:** *"A room that feels like home."*  
**Landing page job:** Make people feel safe enough to take **one small step** — not push them to "perform wellness."

---

## Who Uses the App?

Three kinds of people:

1. **Client** — someone looking for help
2. **Therapist** — a licensed doctor who gives sessions
3. **Admin** — a trusted grown-up who checks therapists are real and safe

---

## The Whole Journey (All User Flows)

### 🏠 1. Landing Page — "Come in, look around"

**What you see:** Logo, hero photo (warm therapy room), three home notes (language · privacy · culture), how-it-works steps, therapist cards, pricing, trust & safety, footer.

**Main buttons:**
- **Find your therapist** → onboarding (no sign-up wall first!)
- **Sign in** → for people who already have an account
- **For therapists** → sign up as therapist

**Design decision:** Let people **start the intake before creating an account** — less friction, more trust ("tell us first, sign up last").

---

### 📝 2. Client Onboarding — "Tell us about you"

**Steps (like climbing small stairs):**

| Step | Question | Why |
|---|---|---|
| 1 | What brings you here? (anxiety, family, migration…) | Find the right helper |
| 2 | Which language feels like home? (Persian / Dari / English) | Speak without translating feelings |
| 3 | What budget works? (standard / reduced / sliding scale) | Nobody blocked by money |
| 4 | Anything else? (optional note) | Extra context, stays private |
| 5 | Create account (name, email, password) | Only at the end |

**Safety:** Crisis words in the note → **pause + emergency resources** (fail-open: when unsure, still show help). Crisis notice always visible on forms.

**After:** Go to **Matches**.

---

### 🔐 3. Sign In / Sign Up (other paths)

- **Client sign-up** can also happen at end of intake
- **Therapist sign-up** → role = therapist → onboarding profile → vetting
- **Two-factor (2FA)** required for therapists before dashboard — extra lock on therapist doors

---

### 💫 4. Matching — "Here are your helpers"

**How it works (two layers, like a filter + a smart friend):**

1. **Hard rules first** (computer, not AI): licensed? right country? speaks your language? fits budget? has open times?
2. **Then AI ranks** the survivors by fit (specialty, culture, vibe)

**What you see:** Ranked therapist cards — name, price, bio, specialties, "Best match" badge.

**Your choices:**
- **Choose this therapist**
- **Rematch** (pick someone else — free, no penalty)
- **Update my answers** (edit intake)

---

### 📅 5. Booking — "Pick a time"

**Flow:** Dashboard or Matches → Book → see open slots **in YOUR timezone** (LA, London, Dubai, Tehran — all work, even when clocks change).

**You also pick format:**
- 🎥 Video
- 🎧 Audio only
- 💬 Text chat

**Then:** Pay (Stripe) → session confirmed → reminders (email + SMS if phone added).

**Rules:** Free cancel until X hours before; after that, no refund. Reschedule keeps your payment.

---

### 🎥 6. Session Day — "Enter the private room"

- Room opens **15 minutes before** start time
- **End-to-end encrypted** video (Daily.co)
- Only client + therapist can enter
- **No recording** by default
- Crisis notice still reachable

---

### 🏡 7. Dashboard — "Your home base"

**Client sees:**
- Upcoming sessions (join / cancel / reschedule)
- Book session · View matches
- Progress · Messages
- Groups
- Subscription credits or link to Plans

**Therapist sees:**
- Upcoming sessions
- Clients list
- Earnings (delivered + upcoming)
- Payout setup (Stripe Connect)
- Edit availability
- Groups they facilitate

**Everyone gets:** Calendar feed link + Google/Outlook sync.

---

### 💳 8. Payments & Plans

| Option | For whom |
|---|---|
| **Pay per session** ($40–$65) | One at a time |
| **RONAS Care subscription** (~$129/mo, sessions included) | Regular care |
| **Sliding scale** | Lower price if budget tier = reduced/sliding |

Therapists get **75–80%**; platform keeps **25–30%**.

---

### 📈 9. Progress (P1) — "How am I doing?"

- **Mood check-in** (1–5 faces + optional private note)
- **30-day mood trend** chart
- **Personal goals** list
- **Session history**
- **Sharing toggle** — OFF by default; client decides if therapist can see mood + goals

Therapist view: only if client turned sharing **on**.

---

### 👥 10. Group Therapy (P1)

- Peer groups on tracks: anxiety, depression, relationships, migration
- Join / leave groups
- Therapist can **create groups** + schedule group sessions
- Multi-person video for group sessions

---

### 💬 11. Messages (P2 — Supportive Guidance)

- **Not therapy, not crisis care** — async messages with care team between sessions
- Crisis detection on client messages → show emergency resources
- Clear scope so people don't confuse it with emergency help

---

### 🩺 12. Therapist Side — Full Flow

```
Sign up (therapist) → Profile form → Submit for review
    → Admin vetting (3 steps) → Approved → Set availability
    → Enable 2FA → Connect Stripe payouts → Accept clients → Run sessions
```

**Vetting steps (admin, deterministic — never AI):**
1. Credentials verified
2. Cultural competency review
3. Trial sessions passed

Until approved: **not shown in matching**.

---

### 🛡️ 13. Admin — "Guardian of quality"

- List all therapist applicants
- Pass/fail each vetting step
- See license country, region, number

---

### 🔒 14. Security Page

- Two-factor setup for therapists (TOTP)
- Mandatory before therapist dashboard

---

## Design System (What We Built Visually)

```
Colors:     cream canvas · pomegranate brand · teal band · saffron · indigo
Fonts:      Vazirmatn (fa) · Geist (en UI) · Cormorant (headlines)
Layout:     logical CSS (start/end) — mirrors perfectly in RTL
Components: woven cards · persian-frame images · eyebrow labels · rounded pills
Motion:     gentle "rise" and "reveal" scroll animations
Logos:      separate Persian + English SVG logos (not one squished logo)
Locale:     switcher in header everywhere
Dark mode:  supported via system preference
```

---

## Key Product Decisions (Why We Chose This Path)

| Decision | Simple reason |
|---|---|
| **Persian-first, not "translated"** | Feel native in Persian; English is sibling, not boss |
| **Intake before account** | Trust before paperwork |
| **AI ranks, rules decide** | Smart matching, but law/licensing never delegated to AI |
| **Timezone-native scheduling** | Diaspora lives in many clocks — show THEIR time |
| **Choose video/audio/chat each booking** | Different days need different safety levels |
| **Sliding scale pricing** | Care shouldn't wait on money |
| **Progress sharing off by default** | Your diary is yours until you say otherwise |
| **Not a crisis service** | Honest boundaries + emergency resources everywhere |
| **Web first, no native app yet** | One beautiful responsive site before app stores |
| **Warm cultural visual language** | Lower stigma barrier for a community where mental health talk is hard |

---

## What's Built vs. What's Coming

| Priority | Features |
|---|---|
| **P0 (MVP core)** | Landing, onboarding, matching, booking, video sessions, payments, therapist portal, vetting, auth/2FA, crisis safety, calendar sync |
| **P1 (Phase 2)** | Progress tracking, group therapy |
| **P2 (Later)** | Async messaging (supportive guidance), B2B corporate portal |

**Not in scope:** crisis intervention, psychiatry/meds, insurance billing, languages beyond fa/en, native mobile apps.

---

## The Story in One Sentence

**RONAS is a warm, bilingual, culturally familiar front door → a gentle intake → a carefully filtered match → a timezone-safe booking → a private encrypted session → optional progress and community — all wrapped in trust, boundaries, and "you don't have to explain your culture here."**
