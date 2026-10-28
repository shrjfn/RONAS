# RULES.md — RONAS UI/UX Invariants

Hard constraints for anything that renders. Every rule here has a reason and a
check you can run. If a rule blocks you, change the rule in a PR — do not work
around it in a component.

**Source of truth for the visual system is [`apps/web/src/app/globals.css`](apps/web/src/app/globals.css).**
Not this file, not Figma, not `docs/product-design-report.md` (that document is a
narrative product summary and its colour section is stale — it describes a
saffron/pomegranate/teal palette that the app no longer uses).

---

## 0. The design in one paragraph

A quiet practice room, not a tech product. Cream ground (`--canvas`), white cards
that barely lift off it, **one** sage accent (`--brand`) carried through
everything, deep moss (`--band`) for the two dark bands, gold rationed to a
single badge. Tight corners (10px buttons, 8px cards) so the page reads as
printed matter. Space, an editorial serif, and one accent do the work.

When you are unsure whether to add something: don't. Restraint is the design.

---

## 1. Colour

### R1.1 — Never write a raw colour value in a component.

No hex, no `rgb()`, no Tailwind palette colours (`text-red-700`, `bg-gray-100`,
`emerald-*`, …). Only the semantic tokens exported from `@theme inline`.

| Need | Token |
|---|---|
| Page ground | `bg-canvas` |
| Card / raised surface | `bg-surface` |
| Heading text | `text-ink` |
| Body / secondary text | `text-mist` |
| Hairline, card border | `border-line` |
| Border on hover | `border-line-strong` |
| Accent fill, active state | `bg-brand`, `text-brand-deep` |
| Text on an accent fill | `text-on-brand` |
| Faint accent wash (icon tiles) | `bg-brand-wash`, `bg-brand-tint` |
| Dark band | `bg-band`, `bg-band-2` + `text-on-band` |
| Emphasised word | `.accent` (light ground) / `text-highlight` (band) |

**Why:** dark mode is driven entirely by redefining these tokens under
`prefers-color-scheme: dark`. A raw colour is invisible to that mechanism and
ships a light-mode artefact into dark mode. A raw colour also cannot be
rethemed, which is the whole point of having a system.

**Known violation to fix, not to copy:** ~48 uses of `text-red-700
dark:text-red-400` for form errors across `(auth)/*`, `features/payments/*`,
`features/admin/*`. These predate the status tokens in R1.2. Migrate on touch.

**Check:**
```bash
grep -rnE '#[0-9a-fA-F]{3,8}\b|\b(bg|text|border|ring|from|to)-(red|blue|green|gray|slate|zinc|neutral|stone|emerald|amber|yellow|orange|purple|indigo|pink|teal|cyan)-[0-9]{2,3}' src --include="*.tsx"
```
Must return nothing. Raw values are allowed **only** inside `globals.css`, and
only in `:root` / the dark-mode block.

### R1.2 — Status colour comes from status tokens.

These exist in `globals.css` in both modes; never reach for the Tailwind palette:

`text-danger-ink` (error text) · `bg-danger` / `text-danger` (fills, icons) ·
`bg-danger-wash` (error panel ground) · `text-success-ink` ·
`text-warning-ink` · `text-info-ink`.

Errors, destructive confirmations, overdue invoices, failed payouts, expired
licences, and session-cancelled states all use these — never `red-700`.

Every `-ink` value is verified ≥4.5:1 against both `--canvas` and `--surface`
in light and dark.

**Why:** this is a health product read by anxious people. Error red is a
deliberate, tested value that has to sit inside the warm palette without
screaming; Tailwind's `red-700` is a cold pure red that fights the sage/cream
ground and fails contrast against `--surface` in dark mode.

### R1.3 — Gold is rationed.

`--gold*` appears in exactly one place: `.badge-gold`. Do not extend it to
buttons, links, borders, or a second badge variant. If something needs to feel
premium, it earns it through space and type, not a second accent.

### R1.4 — Contrast is a release gate, in both modes.

Body text ≥ 4.5:1, large headings ≥ 3:1, focus rings and UI borders ≥ 3:1,
against the actual token that renders behind them. `--mist` on `--canvas` is
already close to the floor — do not lighten it or use it at sizes below 14px.

Do not put `text-mist` on `bg-band`. Bands use `text-on-band` and
`text-white/70`-class opacity, never the light-ground text tokens.

---

## 2. Direction & language — Persian is a locale, not a translation

This is the area the codebase currently gets 100% right. Keep it there.

### R2.1 — No physical direction utilities. Ever.

Banned: `ml-*`, `mr-*`, `pl-*`, `pr-*`, `left-*`, `right-*`, `text-left`,
`text-right`, `border-l-*`, `border-r-*`, `rounded-l-*`, `rounded-r-*`,
`space-x-reverse` hacks, and `float`.

Use: `ms-*`, `me-*`, `ps-*`, `pe-*`, `start-*`, `end-*`, `text-start`,
`text-end`, `border-s-*`, `border-e-*`, `rounded-s-*`, `rounded-e-*`.

**Why:** the whole app renders under `dir="rtl"` for `fa`. One physical utility
produces a layout that is subtly, embarrassingly wrong for the primary audience —
and it will not show up in an English screenshot.

**Check:**
```bash
grep -rnE '\b(ml|mr|pl|pr)-[0-9]|\b(left|right)-[0-9]|text-(left|right)|border-(l|r)-|rounded-(l|r)-' src --include="*.tsx"
```
Currently returns 0 matches. It must stay 0.

**Exception:** genuinely directional *content* — a chart's x-axis, a video
scrubber, a progress bar that always fills the same way. Comment the exception
inline with `/* physical: <reason> */`.

### R2.2 — Every user-facing string goes through `next-intl`.

Including `aria-label`, `alt`, `title`, `placeholder`, validation messages,
toast text, empty-state copy, and email subjects. Both `messages/en.json` and
`messages/fa.json` are updated in the same commit — a key present in one and
missing from the other is a broken build, not a TODO.

**Why:** a hardcoded English string in a Persian UI breaks the promise the
product is built on. `aria-label` is the one people forget, and it's the one a
screen-reader user actually hears.

**Check:** `grep -rnE '(aria-label|placeholder|alt|title)="[A-Za-z][a-z ]{3,}"' src --include="*.tsx"`

### R2.3 — Icons that point must mirror; icons that mean must not.

Arrows, chevrons, back/next, send, indent, undo: mirror under RTL (use logical
positioning or `rtl:-scale-x-100`). Clocks, checkmarks, logos, play buttons,
media controls, and anything with a number in it: never mirror.

### R2.4 — Persian typography has its own scale, not a font swap.

Vazirmatn and Markazi render optically larger and need more leading than Inter
and Playfair at the same nominal size. Persian overrides already exist in
`globals.css` for `.display`, `.hero-title`, `.section-title`, `.eyebrow`,
`.badge-gold`, `.pull-quote`. Any **new** display-scale class needs its
`html[lang="fa"]` counterpart in the same commit.

Specifically:
- Persian steps the size **down** and the `line-height` **up** (1.4–1.9).
- `letter-spacing` is `0` in Persian — letterspacing breaks Arabic-script joins.
- `text-transform: uppercase` is meaningless in Persian; `.eyebrow` and
  `.badge-gold` already reset it to `none`.
- **Never synthesise italic in Persian.** There is no italic tradition in the
  script and the browser's oblique looks broken. `.display .accent` and
  `.pull-quote` already reset `font-style: normal` and carry emphasis with
  weight instead. Do the same anywhere you add emphasis.

### R2.5 — Numbers, dates, and LTR data.

Format with `Intl.NumberFormat` / `Intl.DateTimeFormat` under the active locale;
Persian digits are expected in `fa`. But **email addresses, passwords, phone
numbers, URLs, IBANs, and card numbers get `dir="ltr"`** on the input even in a
Persian form — see the pattern already in
[`(auth)/sign-in/page.tsx`](src/app/%5Blocale%5D/%28auth%29/sign-in/page.tsx). Money
follows `src/db/schema.ts`: integer minor units with an explicit currency, never
a float, and rendered via `Intl.NumberFormat` with the currency style.

### R2.6 — Test both locales before merging UI.

RTL breakage is a release blocker (CLAUDE.md). Screenshot `fa` and `en`. The
screenshot recipe is in memory under *Screenshot testing setup*.

---

## 3. Shape, spacing, type

### R3.1 — Radius comes from tokens.

`rounded-btn` (10px) and `rounded-card` (8px). `rounded-full` is allowed for
genuine pills — avatars, badges, chips, the locale switcher, and landing-page
actions (`.landing-page .btn` deliberately overrides to a pill).

Banned in new code: `rounded-md`, `rounded-lg`, `rounded-xl`, `rounded-2xl`,
`rounded-3xl`.

**Why:** tight corners are load-bearing in this design — they're what makes the
page read as printed matter rather than a UI kit. There is measurable drift
today (98 `rounded-full`, 36 `rounded-xl`, 32 `rounded-2xl` against 21
`rounded-card` and 11 `rounded-btn`), which is exactly how a design dissolves at
scale. Migrate `xl`/`2xl` → `rounded-card` on touch.

**Check:** `grep -rnE 'rounded-(md|lg|xl|2xl|3xl)' src --include="*.tsx"`

### R3.2 — Spacing is the 4px scale, and sections have a rhythm.

Use Tailwind's default scale. No arbitrary `p-[13px]`, no `mt-[7px]`.

Marketing section padding: `py-20` mobile → `py-28` desktop. App page padding:
`py-10` → `py-14`. Cards: `p-6` (`p-8` for a feature card). Between a heading and
its body: `mt-4`. Between stacked form fields: `space-y-4`.

### R3.3 — Container widths are chosen by content type, not by feel.

| Content | Width |
|---|---|
| Marketing section, dashboard grid | `max-w-6xl` |
| Masthead / footer | `max-w-7xl` |
| Reading column (article, policy, long form) | `max-w-3xl` |
| Settings, single-column forms | `max-w-2xl` |
| Auth card, dialog | `max-w-md` |

Always with `mx-auto px-5 sm:px-6`.

### R3.4 — The type roles are fixed.

`.hero-title` (once per page, hero only) → `.section-title` → `.eyebrow` above a
section heading → body → `text-sm text-mist` for support text. Headings use
`.display`; body uses the sans stack. Do not invent a size between two roles —
if you need one, the design has a gap and that's a conversation, not a
`text-[19px]`.

One `<h1>` per page. Heading levels never skip.

### R3.5 — Emphasis inside a heading uses `.accent`.

`<span className="accent">` inside a `.display`. It handles the sage colour,
the true italic in Latin, and the weight-instead-of-italic fallback in Persian,
plus the band-aware colour swap. Never hand-roll it.

---

## 4. Motion

### R4.1 — Every animation is gated on reduced motion.

CSS: wrap in `@media (prefers-reduced-motion: no-preference)`.
JS: `const reduce = useReducedMotion()` and `transition={reduce ? { duration: 0 } : {...}}`.

**Why:** vestibular disorders and anxiety are directly relevant to this
audience. Motion that cannot be turned off is an accessibility failure in a
mental-health product specifically.

### R4.2 — SSR-safe motion.

`useReducedMotion()` returns `null` on the server. Never let `initial` depend on
it — that serialises a wrong value into the HTML. Express reduced motion through
a zero-duration `transition` instead. This is documented in
[`reveal-section.tsx:26-28`](src/components/motion/reveal-section.tsx#L26-L28);
follow that pattern exactly.

### R4.3 — The motion vocabulary is small.

- Entrance: rise + fade, 0.65s, `cubic-bezier(0.16, 1, 0.3, 1)`, `once: true`.
  Use `<RevealSection>` — do not write a new one. Stagger a list by giving
  each child an increasing `delay`.
- Hover: 0.2–0.3s ease. Buttons lift `-2px`, cards warm their border and lift a
  soft shadow. That's the whole hover language.
- Chrome (masthead retract, menu open): 0.3–0.35s.

No parallax, no scroll-jacking, no auto-playing carousels that move without
input, no spring physics on layout, nothing that loops forever except the
`.scroll-cue` nudge.

### R4.4 — Never animate `width`, `height`, `top`, or `left`.

`transform` and `opacity` only. Layout animation belongs to
`AnimatePresence` + `height: auto` on a container that is `overflow-hidden`
(see the mobile menu in `site-header.tsx`).

---

## 5. Accessibility

### R5.1 — Focus is always visible.

`:focus-visible` is styled globally in `globals.css`. Never `outline: none`
without a replacement of at least equal contrast.

### R5.2 — Interactive means a real element.

`<button>` for actions, `<a>`/`<Link>` for navigation. No `onClick` on a `div`.
Anything focusable must be reachable and operable by keyboard, and a modal must
trap focus and restore it on close.

### R5.3 — Touch targets ≥ 44×44px.

Including icon buttons, the hamburger, the locale switcher, and calendar slot
cells. Pad the hit area rather than growing the glyph.

### R5.4 — Colour is never the only signal.

Availability, session status, licence state, error state: always colour **plus**
a label, icon, or shape. Applies to charts too (see the `dataviz` skill).

### R5.5 — State changes are announced.

Form errors: `role="alert"` on the message, `aria-invalid` and
`aria-describedby` on the field. Async results: a live region. Loading: a
labelled busy state, not a bare spinner.

Target is WCAG 2.1 AA (see the `accessibility-wcag` and `reviewing-a11y`
skills).

---

## 6. Product-specific UX rules

These come from the product, not from taste. They are non-negotiable.

### R6.1 — Emergency resources stay reachable from every free-text surface.

Any screen where a client can type freely — intake, chat, mood journal, session
notes, support — keeps the localized emergency-resources component reachable
without a scroll trap or a modal that can swallow it. It renders in the active
locale with region-appropriate numbers.

**This logic fails open:** when a classifier is uncertain, show the resources.
Never gate them behind a state that can fail to load.

### R6.2 — Never render sensitive content where it can leak.

No session content, mood entries, intake answers, or message text in: page
titles, `document.title`, URL params, `alt` text, analytics events, error
boundaries, or toast messages. Error UI shows a generic localized message; the
detail goes to Sentry with identifiers redacted.

### R6.3 — Licensing and jurisdiction are shown as facts, never as AI output.

The matching UI may say a therapist is *recommended*; it must never imply the AI
decided they are *permitted*. Jurisdiction filtering is deterministic code
upstream. Do not add UI that suggests otherwise.

### R6.4 — Time is always shown with its zone, and never computed in the view.

Every session time, availability slot, and booking confirmation renders with an
explicit timezone label. Conversion happens with `date-fns-tz` at the display
edge only; storage is UTC. Never do timezone math with raw `Date` arithmetic in
a component.

If the client and therapist are in different zones, show both.

### R6.5 — The tone of copy is calm, plain, and non-clinical.

No urgency pressure, no streak-shaming, no "you haven't logged your mood in 4
days!" No gamification of wellbeing. Empty states are warm and offer one small
next step. Destructive confirmations state plainly what will happen.

The brand voice is *"a room that feels like home."* One small step, never
"perform wellness."

### R6.6 — Privacy is visible, not buried.

Encryption, no-recording, and data-handling affordances are surfaced where the
user is being asked to trust something (before a video session, before intake,
before payment) — not only in a policy page.

---

## 7. Code structure

### R7.1 — Server components by default.

`"use client"` only for genuine interactivity, and pushed to the leaf. A page
should not become a client component so one button can have state.

### R7.2 — Shared UI lives in `src/components/`; feature UI lives in
`src/features/<feature>/components/`.

If a second feature imports it, it moves to `src/components/`. Cross-feature
imports between two `features/*` trees are not allowed.

### R7.3 — Reuse the primitives before writing a new one.

`.btn` + `.btn-primary` / `.btn-light` / `.btn-outline` / `.btn-outline-band`,
`.card` + `.card-hover`, `.icon-tile`, `.badge-gold`, `.eyebrow`, `.display`,
`.pull-quote`, `.portrait-arch`, `.hero-veil` / `.cta-veil`,
`<RevealSection>`,
`<BrandLogo>`, `<SiteHeader>`, `<SiteFooter>`, `<FaqAccordion>`.

A one-off inline `bg-brand rounded-full py-3 font-semibold` button is a bug —
it drifts from `.btn-primary` the first time the button style changes. There are
several in `(auth)/*` today; migrate on touch.

### R7.4 — One-off overrides are a smell with a shelf life.

`.hero-ref` in `globals.css` exists to pin the landing hero to a reference
design. Scoped one-offs like that are acceptable **only** when scoped to a
single surface and commented with why. If a second surface wants them, promote
to a token or a component instead of widening the selector.

### R7.5 — Images.

`next/image` always, with a real `alt` (translated) or `alt=""` +
`aria-hidden` when decorative. `priority` only on the LCP image. Photographs
that carry type on top need a veil (`.hero-veil`, `.cta-veil`) — never white
text straight onto a photo.

---

## Pre-merge checklist

```bash
pnpm lint && pnpm typecheck && pnpm build
```

```bash
# R1.1 — no raw colours
grep -rnE '#[0-9a-fA-F]{3,8}\b|\b(bg|text|border|ring)-(red|blue|green|gray|slate|zinc|neutral|stone|emerald|amber|yellow|orange|purple|indigo|pink|teal|cyan)-[0-9]{2,3}' src --include="*.tsx"

# R2.1 — no physical direction utilities  (must stay at 0)
grep -rnE '\b(ml|mr|pl|pr)-[0-9]|\b(left|right)-[0-9]|text-(left|right)|border-(l|r)-|rounded-(l|r)-' src --include="*.tsx"

# R2.2 — no hardcoded user-facing strings
grep -rnE '(aria-label|placeholder|alt|title)="[A-Za-z][a-z ]{3,}"' src --include="*.tsx"

# R3.1 — no off-token radii
grep -rnE 'rounded-(md|lg|xl|2xl|3xl)' src --include="*.tsx"
```

Then, by hand:

- [ ] Rendered in **both** `fa` (RTL) and `en` (LTR).
- [ ] Rendered in **both** light and dark.
- [ ] Keyboard-only pass: every control reachable, focus always visible.
- [ ] Reduced-motion pass: nothing moves, nothing breaks.
- [ ] 375px viewport: no horizontal scroll, no clipped text in either locale.
- [ ] New display-scale CSS has its `html[lang="fa"]` counterpart.
- [ ] Both message catalogs updated.
- [ ] Smoke-tested against the running app, not just green checks.
