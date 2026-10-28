# SKILLS.md — RONAS UI/UX Playbook

How to build a screen here. [`RULES.md`](RULES.md) says what you may not do;
this file says how to do the thing well. Read both before your first UI commit.

If you only read one paragraph: **the design is already built.** Almost every
screen you need is a recombination of tokens and primitives that exist. Your job
is usually composition, not invention. Reach for a new colour, a new radius, or
a new animation only after you've established that nothing in the inventory
below can express it.

---

## 1. The inventory — know this before you write anything

### Tokens (`apps/web/src/app/globals.css`, exported via `@theme inline`)

**Ground & ink** — `canvas` (cream page ground) · `surface` (cards, white
sections) · `ink` (headings) · `mist` (body copy) · `line` (hairlines) ·
`line-strong` (border on hover)

**Sage — the single accent** — `brand` · `brand-deep` (hover/active) ·
`brand-wash` (faintest, icon tiles) · `brand-tint` · `brand-tint-deep` ·
`on-brand` (text on a sage fill) · `brand-soft` (alias of `brand-tint`, legacy)

**Moss — the dark bands** — `band` · `band-2` · `on-band`

**Highlights** — `highlight` (emphasis on a dark band) · `highlight-deep`
(emphasis on a light ground) · `gold` / `gold-soft` / `gold-ink` (badge only)

**Geometry** — `rounded-btn` (10px) · `rounded-card` (8px)

All of these flip automatically under `prefers-color-scheme: dark`. That is why
R1.1 exists.

### Component classes (`@layer components`)

| Class | Use |
|---|---|
| `.display` | Any heading. Playfair → Markazi → Vazirmatn, per-locale tuned. |
| `.display .accent` | The emphasised phrase inside a heading. |
| `.hero-title` | Hero headline. Once per page. |
| `.section-title` | Section headline, one step down. |
| `.eyebrow` | Letterspaced label above a section heading. |
| `.btn` + `.btn-primary` | Sage fill, white ink. The main action. |
| `.btn` + `.btn-light` | White fill, sage ink. For dark bands and the moss rate card. |
| `.btn` + `.btn-outline` | Hairline border. Secondary action on a light ground. |
| `.btn` + `.btn-outline-band` | Translucent border. Secondary action over a photograph. |
| `.card` / `.card-hover` | White on cream, faint sage border warming on hover. |
| `.icon-tile` | Tinted square holding a section icon; reacts to `.group:hover`. |
| `.badge-gold` | The one gold element in the product. |
| `.pull-quote` | Client/therapist quotes, serif italic (upright in Persian). |
| `.portrait-arch` | Therapist portraits — symmetric, needs no RTL mirror. |
| `.hero-veil` / `.cta-veil` | Scrims for type over photography. |
| `.rise` + `.rise-1..4` | CSS entrance for above-the-fold content (staggered). |
| `.scroll-cue` | The hero's scroll nudge. |

### React primitives

- [`<RevealSection>`](src/components/motion/reveal-section.tsx) — scroll-in
  rise+fade. SSR-safe reduced motion. **Use this, never a bespoke one.** For a
  staggered list, wrap each child with an increasing `delay`.
- [`<SiteHeader variant="overlay" | "solid">`](src/components/site-header.tsx) —
  `overlay` floats over a hero photo; `solid` for pages opening on cream.
- [`<SiteFooter>`](src/components/site-footer.tsx),
  [`<BrandLogo tone="default" | "onDark">`](src/components/brand-logo.tsx),
  [`<LocaleSwitcher tone>`](src/components/locale-switcher.tsx),
  [`<FaqAccordion>`](src/components/faq-accordion.tsx),
  [icons](src/components/icons.tsx) — named exports (`IconShield`, `IconClock`,
  `IconCheck`, …), not a namespace object

---

## 2. Recipe: a new marketing section

```tsx
<RevealSection as="section" id="how" className="bg-canvas py-20 sm:py-28">
  <div className="mx-auto max-w-6xl px-5 sm:px-6">
    <span className="eyebrow">{t("how.eyebrow")}</span>
    <h2 className="display section-title mt-4 text-ink">
      {t.rich("how.title", {
        accent: (c) => <span className="accent">{c}</span>,
      })}
    </h2>
    <p className="mt-4 max-w-2xl text-mist">{t("how.body")}</p>

    <div className="mt-12 grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
      {/* cards */}
    </div>
  </div>
</RevealSection>
```

Notes that matter:

- **Alternate the ground.** Sections go `bg-canvas` → `bg-surface` →
  `bg-canvas`, with a `bg-band` band roughly twice per page (the voices section
  and the closing CTA). Two adjacent sections on the same ground read as one
  long section.
- **`.eyebrow` → `.section-title` → body → grid** is the section rhythm.
  Keeping it makes new sections feel designed rather than added.
- **`t.rich`** is how you get `.accent` into a heading without splitting the
  sentence across message keys — critical, because Persian word order differs
  and a split key cannot be translated correctly.
- Anchored sections need an `id`; `[id] { scroll-margin-top: 7rem }` already
  clears the fixed masthead.

### A card inside that grid

```tsx
<article className="card card-hover group p-6">
  <div className="icon-tile size-11">
    <IconShield className="size-5" aria-hidden />
  </div>
  <h3 className="display mt-5 text-xl text-ink">{t("card.title")}</h3>
  <p className="mt-2 text-sm leading-relaxed text-mist">{t("card.body")}</p>
</article>
```

`group` on the card is what makes `.icon-tile` warm on hover — the CSS is
`.group:hover .icon-tile`.

### On a dark band

Wrap in `bg-band` (or `bg-band-2`) and the heading colours swap automatically:
`.bg-band .display` takes `--on-band`, and `.accent` inside it takes
`--highlight`. For the eyebrow use `.eyebrow text-highlight`, `text-white/70`
for body, and `.btn-light` or `.btn-outline-band` for actions. Never
`text-mist` on a band.

---

## 3. Recipe: a new in-app screen

App screens are quieter than marketing: less motion, tighter vertical rhythm,
`solid` masthead, and no hero.

```tsx
export default async function Page() {
  const t = await getTranslations("Sessions");
  return (
    <main className="mx-auto w-full max-w-6xl px-5 py-10 sm:px-6 sm:py-14">
      <header>
        <h1 className="display section-title text-ink">{t("title")}</h1>
        <p className="mt-3 text-mist">{t("subtitle")}</p>
      </header>

      <section className="mt-10 space-y-4">
        {items.length === 0 ? <EmptyState /> : items.map(…)}
      </section>
    </main>
  );
}
```

- Keep it a **server component**. Push `"use client"` down to the one widget
  that needs state (R7.1).
- Width by content type — R3.3. Dashboard grid `max-w-6xl`, settings
  `max-w-2xl`, reading `max-w-3xl`.
- One `<h1>`, and it's the page title.
- `<RevealSection>` is for marketing. Inside the app, content that the user
  navigated to on purpose should just be there — animating a dashboard makes it
  feel slower, not richer.

### Every list screen needs four states

Design all four before you build, and translate all four:

1. **Loading** — a labelled busy state or skeletons that match the real
   layout's dimensions, so nothing jumps.
2. **Empty** — warm, one sentence of context, one clear next step. This is
   product copy, not a shrug. *"No sessions booked yet — find a therapist who
   speaks your language."* + a `.btn-primary`.
3. **Error** — a plain localized message, a retry, and never the raw error.
   Detail goes to Sentry with identifiers redacted (R6.2).
4. **Loaded**.

---

## 4. Recipe: a form

Forms are where this product asks anxious people for hard information. Slow
down here.

```tsx
<form action={submit} className="mt-6 space-y-4">
  <label className="block text-sm">
    <span className="font-medium text-ink">{t("email")}</span>
    <input
      name="email"
      type="email"
      required
      dir="ltr"
      aria-invalid={!!error}
      aria-describedby={error ? "email-error" : undefined}
      className="mt-1.5 w-full rounded-card border border-line bg-surface px-3.5 py-2.5"
    />
  </label>

  {error && (
    <p id="email-error" role="alert" className="text-sm font-medium text-danger-ink">
      {error}
    </p>
  )}

  <button type="submit" disabled={pending} className="btn btn-primary w-full py-3 disabled:opacity-50">
    {t("submit")}
  </button>
</form>
```

- `dir="ltr"` on email, password, phone, URL, IBAN, card — even in the Persian
  form (R2.5). The label stays RTL; the value goes LTR.
- Error text uses the **status tokens** (R1.2), not `text-red-700`. The
  existing `(auth)` forms still use the raw red — they're the migration
  backlog, not the pattern.
- Use `.btn .btn-primary`, not a hand-rolled `bg-brand rounded-full` button
  (R7.3).
- The Go API validates every request; mirror its limits client-side and show the
  `error` code as a translated message.
  Server messages are translated too.
- **Never** put intake answers, mood text, or session content in a URL param,
  a `title`, or an analytics event (R6.2).
- Multi-step onboarding: show progress, allow back, preserve entered data, and
  never block the whole form on one field. "Small scary steps, not one big
  scary form."

---

## 5. Building for two locales

The practical workflow, in order:

1. **Write the message keys first**, in both `messages/en.json` and
   `messages/fa.json`. Writing the English UI and "translating later" produces
   layouts that only fit English.
2. **Never concatenate strings.** Use ICU placeholders and `t.rich` for inline
   markup. Persian word order is different; a sentence assembled from fragments
   cannot be translated.
3. **Build in `fa` first if you can.** Persian is longer and taller than
   English here — if it fits Persian, English fits. The reverse is not true.
4. **New display-scale CSS ships with its `html[lang="fa"]` override** in the
   same commit (R2.4): size down, leading up, letter-spacing 0, no
   uppercase, no italic.
5. **Check both.** Screenshot `fa` and `en` at 375px and desktop.

Things that reliably break, worth checking by eye:

- Buttons sized to English text clipping Persian labels.
- Icon + text pairs where the gap was `ml-2`.
- Absolutely-positioned badges pinned with `right-2`.
- Uppercase letterspaced labels rendering as broken Arabic joins.
- Numbers inside a Persian sentence (use `Intl`, expect Persian digits).
- Truncation with `text-ellipsis` cutting the wrong end.

---

## 6. Motion: when and how much

The rule of thumb: **motion explains, it doesn't decorate.**

| Situation | What to use |
|---|---|
| Marketing section entering the viewport | `<RevealSection>`, `once: true` |
| A list of marketing cards | `<RevealSection>` per card, increasing `delay` |
| Above-the-fold hero content | `.rise` + `.rise-1..4` (CSS, no JS cost) |
| Hover on a button | Already in `.btn` — 2px lift |
| Hover on a card | Already in `.card-hover` — border warms, shadow lifts |
| Opening a menu / accordion | `AnimatePresence` + `height: auto` on an `overflow-hidden` container |
| Chrome reacting to scroll | 0.3–0.35s, see `site-header.tsx` |
| Anything inside the app shell | Usually nothing |

Always: `const reduce = useReducedMotion()` →
`transition={reduce ? { duration: 0 } : {...}}`, and never let `initial` depend
on `reduce` (R4.2 — it's the SSR trap, and the reason is commented in
`reveal-section.tsx`).

Never: parallax, scroll-jacking, auto-advancing carousels, infinite loops
(except `.scroll-cue`), animating `width`/`height`/`top`/`left`.

Standard easing is `cubic-bezier(0.16, 1, 0.3, 1)` at 0.65s for entrances,
0.2–0.3s ease for hover.

---

## 7. Working with therapy-domain UI

### Scheduling and availability

- Every time renders with an explicit timezone label; if client and therapist
  differ, show both (R6.4).
- Convert at the display edge with `date-fns-tz`. Never `Date` arithmetic in a
  component.
- Slot grids: availability is colour **plus** a label (R5.4), and slot cells are
  ≥44px touch targets (R5.3).
- Unit-test the logic behind it against DST transitions and the
  LA/London/Dubai/Tehran fixtures (CLAUDE.md).

### Matching results

Present as *recommendations*, with the reasons that are legible to a human
(language, specialisation, availability, price tier). Never imply the AI
determined eligibility — jurisdiction and licensing are deterministic filters
that ran upstream (R6.3).

### Video session UI

Surface the privacy state before joining: E2EE, not recorded, private room.
Keep controls large and unambiguous. Assume the user is nervous and on a phone.

### Money

Integer minor units + explicit currency from the schema; render with
`Intl.NumberFormat` currency style under the active locale. Sliding-scale tiers
are presented without shame — no "budget" framing, no visual hierarchy that
makes the lower tier look lesser.

### Crisis surfaces

Any free-text surface keeps the localized emergency-resources component
reachable, and the logic **fails open** — uncertain means show it (R6.1). Do not
put it behind a modal that can trap focus away from it, and do not lazy-load it
behind a request that can fail.

---

## 8. Copy

Voice: *a room that feels like home.* Calm, plain, adult, never clinical and
never cute.

- Buttons name the outcome: "Find your therapist", not "Submit".
- No urgency, no streaks, no guilt, no gamified wellbeing (R6.5).
- Errors say what happened and what to do, and never blame the user.
- Empty states offer one small step.
- Destructive confirmations say plainly what will be lost.
- Write the English and the Persian together, as a pair. Persian is not a
  translation of the English — it's the other original.

---

## 9. When you genuinely need something new

The escalation order, cheapest first:

1. **Compose existing primitives.** Nearly always sufficient.
2. **A new component** in `src/features/<feature>/components/` built from
   existing tokens and classes. No new CSS.
3. **A new `@layer components` class** in `globals.css` — only if three or more
   places need it. Comment *why* it exists, and add the `html[lang="fa"]`
   override if it touches type.
4. **A new token** — only for a genuinely new semantic role (the status colours
   in R1.2 are the standing example). Define it in `:root` **and** in the
   dark-mode block **and** export it in `@theme inline`. Three places, always.
5. **A scoped one-off** like `.hero-ref` — last resort, single surface, and
   commented with an explanation and its intended lifetime (R7.4).

Never: a new accent colour, a new radius value, a new display font, a new
entrance animation.

---

## 10. Reviewing UI (yours or someone else's)

Run the checks in [RULES.md § Pre-merge checklist](RULES.md#pre-merge-checklist)
first — they're mechanical and they catch most drift. Then look for the things
grep can't see:

- Does this look like it belongs to the same product as the landing page?
- Is there a second accent colour sneaking in?
- Is the vertical rhythm the section rhythm, or is it improvised?
- Are all four list states designed, or only the happy one?
- Would a nervous person on a phone in Tehran understand what happens next?
- Is any sensitive content reachable from a place it shouldn't be?
- Does the Persian version look designed, or translated?

Useful skills for deeper passes: `reviewing-a11y` and `accessibility-wcag` for
accessibility, `auditing-wcag` for a formal conformance decision, `dataviz`
before building any chart.

---

## Related docs

- [`CLAUDE.md`](CLAUDE.md) — stack, commands, engineering conventions
- [`RULES.md`](RULES.md) — the hard UI/UX invariants and pre-merge checks
- [`prd.md`](prd.md) — product requirements; read before building a feature
- [`apps/web/src/app/globals.css`](apps/web/src/app/globals.css) — **the design system itself**
- [`docs/product-design-report.md`](docs/product-design-report.md) — narrative
  product/flow summary. Useful for flows; **its colour section is stale** and
  describes a palette the app no longer uses.
