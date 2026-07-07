# Product

## Register

product

(The public landing page is a brand surface; treat `/[locale]/page.tsx` and other marketing pages in the brand register. Everything behind auth — dashboard, booking, messaging, admin — is product.)

## Users

- **Clients:** first- and second-generation Persian speakers in the US, UK, Germany, Canada. Bilingual to Farsi-dominant; high privacy sensitivity; mental-health stigma is a real adoption barrier. They arrive anxious, often at night, often on a phone, deciding whether to trust a therapy platform with the most sensitive part of their life.
- **Therapists:** licensed professionals with Persian fluency managing availability, clients, and earnings across timezones.
- (Post-MVP) corporate partners buying seats.

## Product Purpose

Roshan Mind connects the Persian-speaking diaspora with licensed, Farsi-speaking therapists who share cultural context — timezone-native scheduling, E2EE video sessions, GDPR-aligned privacy. Success = a hesitant first-time visitor completes intake, books a session, and returns; therapists trust the platform with their practice.

## Brand Personality

Calm, trustworthy, culturally rooted. "روشن" means light/bright: warmth and hope without toothy wellness-brand cheer. Editorial serif + misty-forest photography + sage greens (existing tokens in `globals.css`). Persian is a first-class voice, not a translation — the fa locale must feel native (Vazirmatn, RTL, Persian digits).

## Anti-references

- BetterHelp/Talkspace-style conversion-machine landing pages (urgency banners, discount popups, fake-chat widgets).
- Generic SaaS gradient-and-glassmorphism aesthetics; hero-metric stat rows.
- Clinical/hospital coldness; equally, pastel "wellness app" infantilization.
- Anything that treats RTL/Persian as an afterthought (mirrored-broken layouts, Latin-only type).

## Design Principles

1. **Calm earns trust** — generous whitespace, low-stimulus motion, no urgency mechanics; a person in distress should feel steadier here, not sold to.
2. **Persian-first, always both** — every surface designed in fa and en; logical properties only; test RTL before shipping.
3. **Privacy is visible** — safety and privacy cues (crisis notice, E2EE, GDPR) are part of the interface, present but never alarmist.
4. **Editorial, not template** — serif display voice, photographic warmth, asymmetric composition over card-grid scaffolding.
5. **Licensing and safety logic reads as certainty** — deterministic, clearly-worded flows around matching, vetting, and crisis resources.

## Accessibility & Inclusion

- WCAG 2.1 AA: ≥4.5:1 body contrast, visible focus (`:focus-visible` outline exists), full keyboard paths.
- `prefers-reduced-motion` honored for all animation (existing `.rise` pattern).
- Bilingual aria-labels via next-intl — no hardcoded strings.
- Persian digits and Intl formatting under the fa locale; Vazirmatn for Persian text.
- Dark and light themes both supported (auto via `prefers-color-scheme`).
