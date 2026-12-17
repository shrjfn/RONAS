# RONAS API contract

**As of:** 2026-10-26  
**Phase:** 0, frozen against the source.  
**Inputs:** [ROADMAP.md](ROADMAP.md) section 8 and section 8.1, checked against the server actions, queries, and the seven route modules named in [CURRENT_STATE.md](CURRENT_STATE.md). Where those disagreed, this file follows the source. The disagreements are listed under [Corrections](#corrections).

This is the HTTP contract for the Go API. It is not an implementation. JSON only, except the ICS feed, the OAuth redirects, and the dev email gallery.

## How responses look

Success and failure for product routes:

```json
{ "ok": true }
{ "ok": false, "error": "unauthorized" }
```

Extra success fields are camelCase. Money is an integer number of minor units. `startsAtMs` is epoch milliseconds. Other timestamps (`createdAt`, `expiresAt`, `currentPeriodEnd`, and the rest) are RFC3339 in UTC. A booking row includes both `startsAt` (RFC3339) and `startsAtMs`, because the slot picker sends milliseconds back.

`locale` on a checkout call is `fa` or `en`, from the `X-Locale` header or a JSON field. Anything else is `fa`.

These routes do **not** use the `{ ok }` envelope. They keep the status and body the source uses:

| Route | Failure | Success |
| --- | --- | --- |
| `POST /api/stripe/webhook` | 503 `{ "error": "not configured" }` when Stripe or the webhook secret is missing. 400 `{ "error": "missing signature" }` or `{ "error": "invalid signature" }` | 200 `{ "received": true }` |
| `POST /api/paypal/webhook` | 400 on a failed verification | 2xx on a handled event. Same non-envelope rule |
| `GET /api/cron/reminders` | 401 `{ "error": "unauthorized" }` when `CRON_SECRET` is missing or the bearer does not match | 200 `{ "processed": <number>, "autoSubscriptions": <number>, "completed": <number> }` |
| `GET /api/calendar/{token}` | 404 with an empty body | `text/calendar` |
| `GET /api/dev/emails` | 404 `{ "error": "not found" }` in production | HTML or plain text |

HTTP status for the `{ ok: false, error }` strings that [ROADMAP.md](ROADMAP.md) section 5 already names:

| `error` | HTTP |
| --- | --- |
| `unauthorized` | 401 |
| `invalid` | 400 |
| `no_profile` | 404 |
| `not_found` | 404 |
| `too_many` | 409 |
| `already_covered` | 409 |
| `payment_failed` | 502 |
| `gateway_unavailable` | 400 |
| `outside_window` | 403 |

A row the caller must not see uses `not_found`, not a distinct "forbidden" code.

The source returns more strings than section 5 names. They stay as written. They are not renamed to `invalid` or `not_found`. Section 5 does not give them a status; this contract does, so later phases do not each pick a different one:

| `error` | HTTP | Where the source returns it |
| --- | --- | --- |
| `slot_taken` | 409 | `bookSession`, `bookIntroSession`, `rescheduleBooking`, `startMonthlyPlan` |
| `intro_used` | 409 | `bookIntroSession` |
| `overlap` | 409 | `addBusyBlock` |
| `full` | 409 | `joinGroup` |
| `already_subscribed` | 409 | `startSubscriptionCheckout` |
| `no_credits` | 409 | `startMonthlyPlan` |
| `step_locked` | 409 | `setVettingStep` |
| `too_late` | 409 | `rescheduleBooking`, `cancelBooking` |
| `past`, `too_far` | 400 | `addBusyBlock` |
| `gift_rejected` | 400 | `bookSession`, with a `reason` field |
| `void`, `expired`, `spent`, `currency`, `recipient`, `too_small` | 400 | `previewGiftCode` puts the gift-ledger reason in `error` itself |
| `refund_failed` | 502 | `cancelBooking` |
| `not_configured` | 503 | `startSubscriptionCheckout`, `openBillingPortal`, `startPayoutOnboarding`. Calendar OAuth uses this same code; today's body text is `not configured` with a space and no `ok` field |
| `no_therapist` | 404 | `startMonthlyPlan` |
| `no_customer` | 404 | `openBillingPortal` |

`gift_rejected` reasons from the source: `unavailable` (a gift together with `payWith: "package"`), plus the quote failures `not_found`, `void`, `expired`, `spent`, `currency`, `recipient`, `too_small`.

Auth words used below:

- **client** — access JWT, `role=client`. Therapist 2FA is not required.
- **therapist** — access JWT, `role=therapist`, and `twoFactor` true. Otherwise `unauthorized`.
- **approved therapist** — therapist whose profile `vettingStatus` is `approved`. The source does not have a separate error for "therapist but not approved"; those calls return `unauthorized`.
- **admin** — access JWT, `role=admin`. Admin routes do not require 2FA.
- **access JWT** — any role. 2FA is not required. Sign-in, refresh, 2FA setup, sign-out, and `GET /api/v1/auth/session` stay available without 2FA.
- **participant** — the booking's client, or the therapist on that booking.

An id that the current action takes in the JSON body (`bookingId`, `groupId`, `goalId`, `threadId`, `therapistId` on vetting and void) comes from the path on the new route. It is not repeated in the body.

## Intentional deltas

These are changes from the current app. They are part of the contract, not mistakes to port back.

- Admin routes require `role=admin` on the access token. Do not port `ADMIN_AUTH_DISABLED`. `hasAdminAccess` is true for every caller in the current app (`src/lib/admin-access.ts`). `setVettingStep`, `issueGiftCode`, and `voidGiftCode` use that helper. `sendCareTeamReply` and the care-team inbox already require `role === "admin"` and do not use the helper.
- Therapist routes require 2FA. Today the check is the dashboard and availability layouts. The actions themselves only check `role === "therapist"`.
- Auth is a JWT access token plus a refresh token. Passwords are argon2id hashes in `account.password` and are never a token claim. There is no Better Auth session table. Sign-in sets `ronas_access` and `ronas_refresh` cookies. Middleware takes `Authorization: Bearer` first, then the access cookie.
- Stripe and PayPal both sit behind the gateway registry (`stripe`, `paypal`, `manual`, `dev`). Booking, packages, subscriptions, group enrollment, refunds, and webhooks go through it.
- The admin settings screen (`GET` and `PUT /api/v1/admin/settings`) is how gateways are turned on. Seed starts with Stripe and manual enabled, PayPal disabled, default `stripe`.
- Checkout calls take an optional `gateway` of `stripe`, `paypal`, or `manual`. Omitted means `gateways.default`. A disabled gateway, or a disabled default when the client sent none, is `gateway_unavailable`. The browser never sends secrets.
- `startSubscriptionCheckout`, `openBillingPortal`, and `startPayoutOnboarding` call `redirect()` today and return no body. These endpoints return the URL in JSON.
- A price of 0 on group join enrolls immediately and stores `payment_provider=none`. The source also enrolls immediately when Stripe is unset, even if the price is above 0. That remains the dev gateway: no enabled gateway confirms without a charge.

## Parity gaps that stay gaps

- **No jurisdiction filter.** `findMatches` keeps a therapist who is approved, whose `dialects` include the client's `preferredDialect`, and whose `sessionPriceCents` is at most the tier cap (`standard` 6500, `reduced` 5000, `sliding` 4000). `bookSession` and `bookIntroSession` check that same approved therapist and that they are `selectedTherapistId`. Neither compares the client's country to `licenseCountry`. The comment in `src/features/matching/engine.ts` that says licensing is enforced at booking time is wrong. `licenseCountry` is stored and uppercased on save. Do not add the filter.
- **Account mail is wired (audit F-13).** Sign-up sends `verify-email` and forgot-password sends `password-reset`, after the response, in the request's `locale` (`fa` default). Their links are `{APP_BASE_URL}/{locale}/verify-email#token=...` and `{APP_BASE_URL}/{locale}/reset-password#token=...`: the token is in the fragment, so no server log sees it. Product flows also send `session-reminder` (scheduled run), `new-message` (care-team reply), the content-free report notice when `SUPPORT_EMAIL` is set, and the content-free safety alert. The other registry templates are still rendered only for the dev gallery.

## Corrections

The roadmap or the inventory disagreed with the code. The contract follows the code.

1. **39 actions, 12 files.** [CURRENT_STATE.md](CURRENT_STATE.md) says "38 exported server actions in 13 files". The source has 39 `export async function` actions in 12 `"use server"` files. The inventory table itself lists all 39 names. `findMatches` is not one of them. The checklist below has 39 actions.
2. **`previewGiftCode` does not use `invalid` or `gift_rejected`.** A body that fails the schema returns `not_found`. A quote failure returns that reason as `error` (`not_found`, `void`, `expired`, `spent`, `currency`, `recipient`, `too_small`). `bookSession` is the call that wraps the same reasons as `gift_rejected` plus `reason`.
3. **Progress writes do not return `no_profile`.** `checkInMood`, `addGoal`, `toggleGoal`, and `setProgressSharing` use `requireClient`, which returns `unauthorized` both for the wrong role and for a missing profile. A goal id that is not the caller's returns `invalid`.
4. **Several misses are `invalid` or `unauthorized`, not `not_found`.** `cancelBooking` uses `invalid` when the booking id does not exist. `rescheduleBooking` uses `unauthorized` when the booking is missing or is not the caller's, and `invalid` when the therapist row is gone. `scheduleGroupSession` uses `unauthorized` when the caller does not facilitate that group. `sendCareTeamReply` and `setVettingStep` use `invalid` for a missing thread or therapist. `selectTherapist` uses `invalid` when the id is not an approved therapist.
5. **Deletes and voids succeed when the id is absent.** `removeTimeOff`, `removeBusyBlock`, `leaveGroup`, and `voidGiftCode` return `{ ok: true }` when the id is missing or not owned. The delete or update simply matches no row. They do not return `not_found`.
6. **`joinGroup` success is not always a checkout.** An already-active membership returns `{ ok: true }` with no `checkoutUrl`. Price 0, or Stripe unset, activates immediately and returns `{ ok: true }`. A missing or closed group is `invalid`. Capacity is `full`.
7. **`scheduleGroupSession` returns no id.** Success is `{ ok: true }`. `startsAtMs <= Date.now()` is `invalid`.
8. **`addTimeOff` and `addBusyBlock` caps and extra errors.** Time off rejects at 40 ranges with `too_many`. Busy blocks reject a date before today in the therapist's zone (`past`), a date more than 365 days ahead (`too_far`), 200 blocks from today on (`too_many`), and an overlap on that date (`overlap`). Success includes `bookedInside`. Neither insert returns the new id.
9. **`saveTherapistTimezone` checks `Intl`.** So does `updateClientPreferences`. `saveClientIntake` and `saveTherapistProfile` only require a timezone string of length 1…64 in the source. The Go API resolves the zone on all four, because slot math loads it later (phase 5 decision). The inventory line for `saveTherapistTimezone` says "timezone" and does not mention the `Intl` refine.
10. **`createGroup` field limits the inventory omitted.** `titleFa` max 120, `description` and `descriptionFa` max 1000, each curriculum item `title` 1…200 and `titleFa` max 200 or null, at most 16 items.
11. **`issueGiftCode` body field is `expiresOn`.** It is `yyyy-MM-dd` or `""`, not a timestamp. `recipientEmail` is an email of max 160 characters or `""`. Empty strings are stored as null. Five unique-index collisions return `invalid`.
12. **Redirects.** `startSubscriptionCheckout`, `openBillingPortal`, and `startPayoutOnboarding` have no success JSON today. The endpoints return the URL, as section 8 already requires for an HTTP API.
13. **`startMonthlyPlan` does not return `bookingId`.** With credits, or with no Stripe, success is `{ reserved, skipped }`. With Stripe, success is `{ checkoutUrl }`. No selected therapist is `no_therapist`. Zero remaining credits is `no_credits`.
14. **`GET .../recurring` is the whole map unless `startsAtMs` is set.** `/book` calls `getRecurringSeriesBySlot` once for every open slot. `getRecurringSeries` (one anchor) is used by plan fulfillment, not by the page. Omitting `startsAtMs` returns that map. Passing it returns one series.
15. **Slots carry the bookable therapist.** `/book` and `/book/intro` call `getBookableTherapist` in the same render as `getOpenSlots`. Section 8 has no other client read for that row. The slots response includes it. An id that is not an approved therapist is `not_found`.
16. **`/pay` does not 404 a bad booking id.** If the id is missing, not the caller's, not unpaid, or not `pending`/`confirmed`, the page still renders the general quote (reference from the client profile id, no amount). `?plan=care` (or `care_monthly`) with no booking is a third mode. Section 8 only names the booking path, so this contract adds `GET /api/v1/billing/manual-payment` for plan and general.
17. **The gift-code admin page lists rows.** Section 8 has issue and void and no list. The page reads the newest 50 codes, including the code, plus the set of therapist currencies. This contract adds `GET /api/v1/admin/gift-codes`.
18. **Calendar settings need a connection list.** The dashboard and settings pages read which of `google` and `outlook` are configured and which are connected. Section 8 has disconnect and the OAuth redirects, not that read. This contract adds `GET /api/v1/calendar/connections`. Tokens are not in the body.
19. **OAuth callback goes to `/dashboard`.** The source sets `?calendar=connected` or `?calendar=error` on `/dashboard`, not on the settings page. Unknown provider is 404 `{ "error": "unknown provider" }`. Unconfigured is 503 `{ "error": "not configured" }`. No session redirects to `/sign-in` rather than returning JSON.
20. **Group detail is not public.** The group page redirects anyone who is not an active member or the facilitator, including away from the session list. `GET /api/v1/groups/{id}` is that same gate (`not_found` otherwise). Browsing open groups is `GET /api/v1/groups`.
21. **Staff have their own context.** *Changed after the refactor.* The source handled a signed-in admin like a client, so an admin without a client profile was sent to the client intake. `GET /api/v1/me` now answers `contextRole: "admin"` with `profile: null` for `admin` and `super_admin`, and never `"onboarding"`. Staff have no profile to finish, and the web app sends them to `/admin`, not to an onboarding screen. `user.role` on the session is unchanged.
22. **Matches need `introMode`.** `findMatches` returns candidates only. The matches page also computes `introBookingMode` (`intro` or `full`) from the profile and `hasIntroSessionBooking`. The endpoint returns that flag. It does not redirect to the intro offer; the page does.
23. **Current 2FA calls are not the new routes.** The security page calls Better Auth `twoFactor.enable({ password })` (otpauth URI and backup codes) and then `verifyTotp({ code })`. Sign-in looks for `twoFactorRedirect`. There is no disable control and no backup-code regenerate control. The new routes are the ones in section 6 of the roadmap. Setup still takes the password the page collects today.
24. **Client JSON omits provider charge ids and ciphertext.** `getBookingById` returns Stripe ids. No page renders them. Booking JSON omits `stripeCheckoutSessionId`, `stripePaymentIntentId`, and `stripeTransferId`. Profile JSON omits `intakeNoteEncrypted` and `stripeAccountId`. The intake note is plaintext `note` on `GET /api/v1/me/intake` only, and only for the owner.

## Shared vocabularies

Concerns and specialties: `anxiety`, `depression`, `relationships`, `family`, `migration`, `identity`, `grief`, `stress`.

Dialects: `farsi`, `dari`, `english`.

Budget tiers: `standard`, `reduced`, `sliding`.

Group tracks: `anxiety`, `depression`, `relationships`, `migration`.

Report categories: `technical`, `billing`, `session`, `therapist`, `privacy`, `other`.

Vetting steps: `credentials`, `culturalReview`, `trialSessions`. Outcomes: `passed`, `failed`, `pending`.

## Checklist — source symbol → endpoint

Each of the 39 actions, `findMatches`, and the seven route modules appears once.

| Source | Endpoint |
| --- | --- |
| `updateClientProfile` | `PATCH /api/v1/me/profile` |
| `updateClientPreferences` | `PATCH /api/v1/me/preferences` |
| `saveClientIntake` | `PUT /api/v1/me/intake` |
| `chooseIntroSession` | `POST /api/v1/me/intro-offer` |
| `saveTherapistProfile` | `PUT /api/v1/me/therapist-profile` |
| `selectTherapist` | `POST /api/v1/matches/selection` |
| `clearSelectedTherapist` | `DELETE /api/v1/matches/selection` |
| `bookSession` | `POST /api/v1/bookings` |
| `bookIntroSession` | `POST /api/v1/bookings/intro` |
| `saveAvailability` | `PUT /api/v1/therapist/availability` |
| `addTimeOff` | `POST /api/v1/therapist/time-off` |
| `removeTimeOff` | `DELETE /api/v1/therapist/time-off/{id}` |
| `addBusyBlock` | `POST /api/v1/therapist/busy-blocks` |
| `removeBusyBlock` | `DELETE /api/v1/therapist/busy-blocks/{id}` |
| `saveTherapistTimezone` | `PUT /api/v1/therapist/timezone` |
| `saveCancellationPolicy` | `PUT /api/v1/therapist/cancellation-policy` |
| `rescheduleBooking` | `POST /api/v1/bookings/{id}/reschedule` |
| `cancelBooking` | `POST /api/v1/bookings/{id}/cancel` |
| `startSubscriptionCheckout` | `POST /api/v1/billing/subscription-checkout` |
| `startMonthlyPlan` | `POST /api/v1/billing/monthly-plan` |
| `setAutoRenewPreference` | `PUT /api/v1/billing/auto-renew` |
| `openBillingPortal` | `POST /api/v1/billing/portal` |
| `startPayoutOnboarding` | `POST /api/v1/billing/payout-onboarding` |
| `previewGiftCode` | `POST /api/v1/gift-codes/preview` |
| `issueGiftCode` | `POST /api/v1/admin/gift-codes` |
| `voidGiftCode` | `POST /api/v1/admin/gift-codes/{id}/void` |
| `sendClientMessage` | `POST /api/v1/messages` |
| `sendCareTeamReply` | `POST /api/v1/admin/threads/{id}/replies` |
| `checkInMood` | `POST /api/v1/progress/mood` |
| `addGoal` | `POST /api/v1/progress/goals` |
| `toggleGoal` | `POST /api/v1/progress/goals/{id}/toggle` |
| `setProgressSharing` | `PUT /api/v1/progress/sharing` |
| `submitReport` | `POST /api/v1/reports` |
| `createGroup` | `POST /api/v1/groups` |
| `scheduleGroupSession` | `POST /api/v1/groups/{id}/sessions` |
| `joinGroup` | `POST /api/v1/groups/{id}/join` |
| `leaveGroup` | `POST /api/v1/groups/{id}/leave` |
| `setVettingStep` | `POST /api/v1/admin/therapists/{id}/vetting` |
| `disconnectCalendar` | `DELETE /api/v1/calendar/connections/{provider}` |
| `findMatches` | `GET /api/v1/matches` |
| `src/app/api/auth/[...all]/route.ts` | Identity routes below (sign-up, sign-in, sign-out, session, password, email verify, two-factor). One module, not one path |
| `src/app/api/stripe/webhook/route.ts` | `POST /api/stripe/webhook` |
| `src/app/api/cron/reminders/route.ts` | `GET /api/cron/reminders` |
| `src/app/api/calendar/[token]/route.ts` | `GET /api/calendar/{token}` |
| `src/app/api/calendar-sync/[provider]/start/route.ts` | `GET /api/calendar-sync/{provider}/start` |
| `src/app/api/calendar-sync/[provider]/callback/route.ts` | `GET /api/calendar-sync/{provider}/callback` |
| `src/app/api/dev/emails/route.ts` | `GET /api/dev/emails` |

`POST /api/v1/auth/refresh`, `POST /api/paypal/webhook`, `GET /api/v1/billing/gateways`, and `GET`/`PUT /api/v1/admin/settings` have no source symbol. They are specified in the roadmap and kept below.

## Public and identity

### `GET /healthz`

New. No auth. Success `{ "ok": true }`. 503 when the database ping fails. No secrets in the body.

### `POST /api/v1/auth/sign-up`

Replaces Better Auth sign-up (`authClient.signUp.email` in `sign-up-form.tsx`). No auth.

Request: `name` (required string, the form does not set a max), `email`, `password` (minimum 8), `role` `client` or `therapist`, optional `locale` (`fa` or `en`, the language of the confirmation mail), and `consents` (array of strings). `consents` must contain `terms` and `age_18`, or the answer is 400 `consent_required`; a client may add `health_data`; any other kind is dropped. Each kept kind is written to `consent_events` with the current consent version inside the sign-up transaction. Any other role is stored as `client`. Admin is not accepted at sign-up.

Success: `{ ok: true, accessToken, user: { id, role, name, email, twoFactorEnabled } }` and the two cookies, unless the account already has verified TOTP, in which case the two-factor challenge body below. A new account does not have TOTP. Sign-in is not blocked on `emailVerified`.

Errors: 400 `weak_password` for a password under 8 characters, 409 `email_taken` for an address that already has an account, 400 `invalid` for any other rejected body. A new account is mailed a 24-hour `verify-email` link.

### `POST /api/v1/auth/sign-in`

Replaces Better Auth sign-in (`authClient.signIn.email`). No auth.

Request: `email`, `password`. The sign-in form's role toggle is copy only and is not sent.

Throttle: 10 attempts per email in any 15 minutes, counted before the password is checked; a successful sign-in clears the count. Past it: 429 `too_many`, even with the right password. nginx also limits auth POSTs per address (30 a minute, burst 20; its 429 has no JSON body).

Success when 2FA is off: `{ ok: true, accessToken, user: { id, role, name, email, twoFactorEnabled } }` plus cookies.

Success when TOTP is verified: `{ ok: true, twoFactorRequired: true, challengeToken }`. No access token and no access cookie. `challengeToken` is a 5-minute JWT, `typ=2fa`, accepted only by verify. Today's client checks `twoFactorRedirect` instead; the new field is `twoFactorRequired`.

Errors: `unauthorized` for rejected credentials (unknown email and wrong password use the same code), `invalid` for a bad body. Today's form shows Better Auth's message; it does not use this envelope.

### `POST /api/v1/auth/refresh`

New. Refresh JWT (cookie or bearer). Rotates: the presented `jti` is revoked and a new pair is issued. Reuse of an already-rotated refresh token revokes the whole family.

Success: the same access-token body as sign-in, plus new cookies. Errors: `unauthorized`.

### `POST /api/v1/auth/sign-out`

Replaces Better Auth sign-out. Refresh JWT. Revokes the refresh family and clears both cookies. Success `{ ok: true }`. Errors: `unauthorized`.

### `GET /api/v1/auth/session`

Replaces `getSession` as the roadmap describes it. Access JWT, optional. No token: `{ ok: true, user: null }` and HTTP 200, not 401.

Success with a token: `{ ok: true, user: { id, role, name, email, twoFactorEnabled } }`. Errors: `unauthorized` for a present but bad token.

### `POST /api/v1/auth/password/forgot`

No auth. Request: `email`, optional `locale` (`fa` or `en`). Success is always `{ ok: true }`, whether or not the email exists. For a known, changeable account it mails a one-hour, single-use `password-reset` link after the response. At most 5 requests per email per hour issue a token; past that the answer is still `{ ok: true }` and nothing is issued.

### `POST /api/v1/auth/password/reset`

No auth. Request: `token`, `password` (minimum 8). Re-hashes with argon2id and revokes every refresh token for that user. Success `{ ok: true }`. Errors: `weak_password` for a short password (checked before the token), `invalid` (bad body, unknown token, or expired token — one code, so tokens are not enumerated).

### `POST /api/v1/auth/email/verify`

No auth. Request: `token`. Success `{ ok: true }`. Errors: `invalid`. The web page posts only on a click, so a mail scanner opening the link confirms nothing. Sign-in stays allowed when email is unverified.

### `POST /api/v1/auth/two-factor/setup`

Access JWT. Replaces the start of `twoFactor.enable({ password })`.

Request: `password`. Success `{ ok: true, totpUri, secret }` where `secret` is the query param the page already shows from the otpauth URI. Errors: `unauthorized`, `invalid` (wrong password).

### `POST /api/v1/auth/two-factor/enable`

Access JWT. Replaces `verifyTotp({ code })` during setup.

Request: `code`. Success `{ ok: true, backupCodes }` (shown once). Errors: `unauthorized`, `invalid`.

### `POST /api/v1/auth/two-factor/verify`

`typ=2fa` JWT only. Replaces the second sign-in step (`two-factor/page.tsx`, `verifyTotp({ code })`).

Request: `code` (TOTP or an unused backup code). Success: the sign-in access-token body and cookies. A backup code works once. A TOTP code also works once: `two_factor.last_used_step` (migration 00013) records the 30-second step of the last accepted code, and a code from that step or an earlier one is `invalid`, here, at enable, and at disable. One step of clock skew either way is accepted. Errors: `unauthorized`, `invalid`.

### `POST /api/v1/auth/two-factor/disable`

Access JWT. No current UI. Request: `code` (current TOTP). Success `{ ok: true }`. Errors: `unauthorized`, `invalid`.

### `POST /api/v1/auth/two-factor/backup-codes`

Access JWT. No current regenerate control. Setup's enable response is the only place codes are issued today. Success `{ ok: true, backupCodes }` once. Errors: `unauthorized`.

## Client and therapist profile

### `GET /api/v1/me`

Access JWT. Replaces `getAccountContext` and `getAccountDetails`.

Success:

```json
{
  "ok": true,
  "user": { "id": "", "name": "", "email": "", "role": "client", "image": null, "twoFactorEnabled": false },
  "account": {
    "name": "",
    "email": "",
    "emailVerified": false,
    "phone": null,
    "image": null,
    "twoFactorEnabled": false,
    "createdAt": ""
  },
  "contextRole": "client",
  "profile": {}
}
```

`contextRole` is `client`, `therapist`, `onboarding`, or `admin`. `profile` is the client or therapist profile object (the field lists on the intake and therapist-profile reads, without `note` plaintext and without ciphertext), or `null` when `contextRole` is `onboarding` or `admin`. `admin` is for `admin` and `super_admin` only; it has no profile and nothing to onboard (correction 21). Errors: `unauthorized`.

### `PATCH /api/v1/me/profile`

Client. Replaces `updateClientProfile`.

Request: `name` 1…80 trimmed; `phone` optional, default `""`, max 20, empty or E.164 `+[1-9]\d{7,14}` (empty clears the number); `concerns` min 1, max 8, from the concern list; `preferredDialect`; `budgetTier`.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`, `no_profile`.

### `PATCH /api/v1/me/preferences`

Client. Replaces `updateClientPreferences`.

Request: `timezone` length 1…64 and resolvable by `Intl.DateTimeFormat`; `preferredLocale` `fa` or `en`; `shareProgressWithTherapist` boolean.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`, `no_profile`.

### `PUT /api/v1/me/intake`

Client. Replaces `saveClientIntake`. Creates the profile when missing.

Request: `concerns` min 1 max 8; `preferredDialect`; `budgetTier`; `timezone` length 1…64 and resolvable as an IANA zone (the source did not check; see correction 9); `preferredLocale`; optional `note` trimmed, max 2000.

An empty note does not run crisis detection. A non-empty note does: keywords first; no API key means keywords only; classifier doubt flags. The flag never rejects the write.

Success `{ ok: true, crisisFlagged }`. Errors: `unauthorized`, `invalid`.

### `GET /api/v1/me/intake`

Client. Replaces the client-profile fields onboarding and the dashboard read. Decrypt `note` only for the owner. Do not return `intakeNoteEncrypted`.

Success `{ ok: true, profile }` with `id`, `concerns`, `preferredDialect`, `budgetTier`, `timezone`, `preferredLocale`, `note` (string or null), `intakeCrisisFlagged`, `introOfferAnsweredAt`, `introSessionOptIn`, `shareProgressWithTherapist`, `autoRenewOptIn`, `autoSubscriptionActivatedAt`, `selectedTherapistId`. Errors: `unauthorized`, `no_profile`.

### `POST /api/v1/me/intro-offer`

Client. Replaces `chooseIntroSession`.

Request: `optIn` boolean. Stamps `introOfferAnsweredAt`. Skipping does not burn the intro.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`, `no_profile`.

### `PUT /api/v1/me/therapist-profile`

Therapist. Replaces `saveTherapistProfile`. Creates the row when missing. An update resets `vettingStatus` and all three steps to `pending`.

Request: `headline` 1…120; `bio` 1…2000; optional `nameFa` and `headlineFa` max 120; optional `bioFa` max 2000; `specialties` min 1, no max, from the concern list; `dialects` min 1; optional `approaches` 0…6 distinct keys from `onboarding.Approaches`; `licenseCountry` an ISO 3166-1 alpha-2 code from `onboarding.Countries` (any case, stored uppercased; retired codes such as `SU` are refused); optional `licenseRegion` max 64; `licenseNumber` 1…64; optional `sessionPriceCents` integer 1000…50000 (left out, the active single-session plan's price is stored: RONAS sets the price, and every charge uses that plan anyway); `timezone` length 1…64 and resolvable (see correction 9). Currency is set to `USD` by the action, not taken from the body.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`.

### `GET /api/v1/me/therapist-profile`

Therapist. Owner read of `getTherapistProfile`.

Success `{ ok: true, profile }` with `id`, `headline`, `bio`, `nameFa`, `headlineFa`, `bioFa`, `specialties`, `dialects`, `approaches`, `licenseCountry`, `licenseRegion`, `licenseNumber`, `sessionPriceCents`, `currency`, `timezone`, `payoutsEnabled`, `vettingStatus`, `vettingCredentials`, `vettingCulturalReview`, `vettingTrialSessions`, `cancellationWindowHours`. No `stripeAccountId`. Errors: `unauthorized`, `no_profile`.

## Matching

### `GET /api/v1/matches`

Client with an intake profile. Replaces `findMatches`. No query and no body. Needs are the stored concerns, dialect, budget tier, and timezone.

Success `{ ok: true, matches, others, selectedTherapistId, introMode }`. Each match is `therapistId`, `name`, `nameFa`, `headline`, `headlineFa`, `bio`, `bioFa`, `specialties`, `dialects`, `approaches` (shown only, never scored), `sessionPriceCents`, `currency`, `timezone`, `score`, `sharedConcerns`. The tier price cap and discount come from the admin pricing settings, the same ones every charge uses. `introMode` is `intro` or `full`. Order is the deterministic score, or an exact permutation from the model when a key is set and there are at least two candidates. Any other model result keeps the deterministic order. No jurisdiction filter. `others` (same fields, `score` 0) lists the approved therapists outside `matches` who have at least one open slot (the window `GET /therapists/{id}/slots` uses), so a client with few or no matches can still choose someone. It ignores the dialect and price filter, never reaches the model, and is ordered by most shared concerns, then oldest profile. A failed availability read leaves that therapist out and never fails the list. Errors: `unauthorized`, `no_profile`.

### `POST /api/v1/matches/selection`

Client. Replaces `selectTherapist`.

Request: `{ "therapistId": "<uuid>" }`. The id must be an approved therapist.

Success `{ ok: true }`. The source updates by user id and still returns ok when no client profile row exists. Errors: `unauthorized`, `invalid`.

### `DELETE /api/v1/matches/selection`

Client. Replaces `clearSelectedTherapist`. No body. Success `{ ok: true }`. Errors: `unauthorized`.

## Scheduling and bookings

### `GET /api/v1/therapists/{id}/slots`

Client. Replaces `getOpenSlots` and, on the same pages, `getBookableTherapist`.

Success `{ ok: true, startsAtMs: [0], therapist }`. `therapist` is `id`, `name`, `nameFa`, `headline`, `timezone`, `sessionPriceCents`, `currency`, `cancellationWindowHours`. Slots are open instants inside the 14-day horizon, step 60 minutes, lead time 2 hours, minus bookings, time off, and busy blocks. Errors: `unauthorized`, `not_found`.

### `GET /api/v1/therapists/{id}/recurring`

Client. Replaces `getRecurringSeriesBySlot` and `getRecurringSeries`.

No `startsAtMs`: `{ ok: true, seriesBySlot }` keyed by slot milliseconds, each value `[{ "startsAtMs": 0, "available": true }]`, for the current open slots. This is what `/book` loads.

With `startsAtMs`: `{ ok: true, occurrences: [{ "startsAtMs": 0, "available": true }] }` for that anchor (4 local weeks). Errors: `unauthorized`, `not_found`, `invalid` when `startsAtMs` is not a positive integer.

### `GET /api/v1/bookings`

Client. Replaces `getUpcomingClientBookings` and `getBookingHistory`. Query `scope` is required: `upcoming` or `history`.

`upcoming`: status `pending` or `confirmed`, `startsAt` from one hour ago forward. Each item: `id`, `startsAt`, `startsAtMs`, `durationMin`, `status`, `priceCents`, `currency`, `paymentStatus`, `isIntroSession`, `counterpartName`, `counterpartNameFa`.

`history`: status `confirmed` or `completed`, `startsAt` before now, newest first, limit 20. Each item: `id`, `startsAt`, `startsAtMs`, `therapistName`.

Success `{ ok: true, bookings }`. Errors: `unauthorized`, `no_profile`, `invalid` (missing or unknown scope).

### `GET /api/v1/bookings/{id}`

Participant. Replaces `getBookingById` for the session page, the pay page, and reschedule. Non-participants get `not_found`.

Success `{ ok: true, booking }` with `id`, `clientId`, `therapistId`, `startsAt`, `startsAtMs`, `durationMin`, `format`, `status`, `priceCents`, `currency`, `isIntroSession`, `videoRoomUrl`, `paymentStatus`, `giftCreditCents`, `platformFeeCents`, `therapistPayoutCents`, `lateCancelled`, `packageId`, `subscriptionId`. No Stripe charge ids. Errors: `unauthorized`, `not_found`.

### `POST /api/v1/bookings`

Client. Replaces `bookSession`. Optional `gateway` and `locale` are new.

Request: `therapistId` uuid; `startsAtMs` positive integer; `format` `video` (default), `audio`, or `chat`; `payWith` `single` (default) or `package`; `autoRenew` boolean default false; optional `giftCode` max 32; optional `gateway`; optional `locale`.

The client may book only `selectedTherapistId`, and only an approved therapist. `startsAtMs` must be a recomputed open slot. Payment order: subscription credit, else package credit, else charge. A gift is not combined with a package. The gift amount is re-quoted; the body has no amount. A remainder below 50 cents is treated as covered. Checkout hold is 30 minutes.

Success, one of:

- `{ ok: true, bookingId }` — a subscription or package credit, or the no-charge path (dev gateway, or `gateway: "manual"`). That path confirms the booking and leaves `paymentStatus` unpaid, which is what `/pay` quotes. It does not return `checkoutUrl`
- `{ ok: true, bookingId, giftCreditCents }` — gift covers the session
- `{ ok: true, bookingId, checkoutUrl, gateway }` — a checkout was started

Errors: `unauthorized`, `invalid`, `no_profile`, `slot_taken`, `gift_rejected` (with `reason`), `payment_failed`, `gateway_unavailable`.

### `POST /api/v1/bookings/intro`

Client. Replaces `bookIntroSession`.

Request: `therapistId`, `startsAtMs`, `format` default `video`. One live intro per client (cancelled does not count). 15 minutes, price 0, no payout, confirmed immediately.

Success `{ ok: true, bookingId }`. Errors: `unauthorized`, `invalid`, `no_profile`, `intro_used`, `slot_taken`.

### `POST /api/v1/bookings/{id}/reschedule`

Client. Replaces `rescheduleBooking`.

Request: `startsAtMs`. The booking must be that client's, `confirmed`, and still in the future. The new time must be an open slot with the same therapist. Payment is unchanged. A new Daily room is created. Reminder timestamps are cleared.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`, `too_late`, `slot_taken`.

### `POST /api/v1/bookings/{id}/cancel`

Client or that booking's therapist. Replaces `cancelBooking`. No body. A booking the caller is not in, a missing booking, and an admin who is not that therapist are all `not_found` (audit change: the source answered `invalid`, `unauthorized`, and `too_late`, which told a stranger whether an id was a real booking). A malformed id is `invalid`. The participant check runs before the time check.

`too_late` when `startsAt` is not in the future, or the body is present and invalid. A client cancel inside the therapist's window (0…168 hours, default 24) sets `lateCancelled` and does not refund. Any other cancel refunds Stripe and releases gift credit.

Success `{ ok: true }`. Errors: `unauthorized` (no valid token), `invalid`, `not_found`, `too_late`, `refund_failed`.

### `GET /api/v1/therapist/bookings`

Therapist. Replaces `getUpcomingTherapistBookings`.

Success `{ ok: true, bookings }` of `id`, `startsAt`, `startsAtMs`, `durationMin`, `status`, `priceCents`, `currency`, `isIntroSession`, `counterpartName`. Same upcoming window as the client list (`pending`/`confirmed`, from one hour ago). Errors: `unauthorized`, `no_profile`.

### `GET /api/v1/therapist/earnings`

Therapist. Replaces `getTherapistEarnings`.

Success `{ ok: true, deliveredCents, upcomingCents, currency }`. Sums `therapistPayoutCents` for `confirmed` or `completed` bookings that are `paid` or `covered`. Delivered means `completed` or already started. Currency defaults to `USD` when there are no rows. Errors: `unauthorized`, `no_profile`.

### `GET /api/v1/therapist/availability`

Therapist. Replaces `getTherapistAvailability`, plus timezone and cancellation hours from the profile (the query does not return those; the page reads them from the profile).

Success `{ ok: true, timezone, cancellationWindowHours, windows, timeOff, busyBlocks }`. Windows: `weekday`, `startMinute`, `endMinute`. Time off: `id`, `startDate`, `endDate`, `note`. Busy blocks from today on in the therapist's zone: `id`, `date`, `startMinute`, `endMinute`, `reason`, `note`. Errors: `unauthorized`, `no_profile`.

### `PUT /api/v1/therapist/availability`

Therapist. Replaces `saveAvailability`.

Request: `windows` of `{ weekday: 0…6, startMinute, endMinute }`, minutes 0…1440, `startMinute < endMinute`, at most 4 per weekday, no overlaps on a weekday, at most 28 windows. Replaces the whole set. Existing bookings are not deleted.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`, `no_profile`.

### `POST /api/v1/therapist/time-off`

Therapist. Replaces `addTimeOff`.

Request: `startDate`, `endDate` as `yyyy-MM-dd`, `startDate <= endDate`, optional `note` max 80. Cap 40 ranges.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`, `no_profile`, `too_many`.

### `DELETE /api/v1/therapist/time-off/{id}`

Therapist. Replaces `removeTimeOff`. Success `{ ok: true }` even when the id is not owned. Errors: `unauthorized`, `invalid`, `no_profile`.

### `POST /api/v1/therapist/busy-blocks`

Therapist. Replaces `addBusyBlock`.

Request: `date` `yyyy-MM-dd`; `startMinute`; `endMinute`; `reason` `own_client`, `other_clinic`, or `other` (default); optional `note` max 80. `startMinute < endMinute`. Not in the past in the therapist's zone. At most 365 days ahead. Cap 200 from today on. No overlap on that date. Does not cancel bookings inside the block.

Success `{ ok: true, bookedInside }`. Errors: `unauthorized`, `invalid`, `no_profile`, `past`, `too_far`, `too_many`, `overlap`.

### `DELETE /api/v1/therapist/busy-blocks/{id}`

Therapist. Replaces `removeBusyBlock`. Success `{ ok: true }` even when the id is not owned. Errors: `unauthorized`, `invalid`, `no_profile`.

### `PUT /api/v1/therapist/timezone`

Therapist. Replaces `saveTherapistTimezone`.

Request: `timezone` length 1…64, resolvable by `Intl`. Stored windows stay wall-clock; booked instants do not move.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`, `no_profile`.

### `PUT /api/v1/therapist/cancellation-policy`

Therapist. Replaces `saveCancellationPolicy`.

Request: `windowHours` integer 0…168. Success `{ ok: true }`. Errors: `unauthorized`, `invalid`, `no_profile`.

## Payments

`gateway` on the checkout routes is new. So is `GET /api/v1/billing/gateways`.

### `GET /api/v1/billing`

Client. Replaces `getSubscriptionCredits`, `getPackageCredits`, `getClientSubscription`, `getAutoRenewOptIn`, and `getSessionModelState`, plus enabled gateways.

Success `{ ok: true, subscription, credits, packages, autoRenew, model, gateways }`.

- `subscription`: the `active` or `past_due` row (`id`, `plan`, `status`, `sessionsPerPeriod`, `priceCents`, `currency`, `currentPeriodStart`, `currentPeriodEnd`) or null. No Stripe customer id.
- `credits`: `{ used, remaining }` for the active subscription, or null.
- `packages`: `{ packages, remaining, next }`. Each package credit is `id`, `sessionsTotal`, `used`, `remaining`, `sessionPriceCents`, `currency`, `expiresAt`.
- `autoRenew`: `{ optedIn, activatedAt }`.
- `model`: the `SessionModelState` fields (`subscriptionRemaining`, `packageRemaining`, `creditSource`, `singlePriceCents`, `packageUnitPriceCents`, `packageTotalCents`, `sessionsPerPackage`, `subscriptionPriceCents`, `currency`, `deliveredSessions`, `planReady`, `autoRenewOptIn`, `hasSubscription`), or null when the client has no selected approved therapist (prices need that row).
- `gateways`: `{ enabled: ["stripe"], default: "stripe" }`. No secrets. When manual is enabled, also `manual: { email, details }`: `email` falls back to `pay@ronas.care` when unset or malformed; `details` (the bank details) is null when unset. WhatsApp was removed (audit F-23): `payments.manual_whatsapp` and `MANUAL_PAYMENT_WHATSAPP` no longer exist, and saving that key is `invalid`.

Errors: `unauthorized`, `no_profile`.

### `GET /api/v1/billing/gateways`

New. Client. Success `{ ok: true, enabled, default }` and the same `manual` object when manual is enabled. No secrets. Errors: `unauthorized`.

### `GET /api/v1/billing/manual-payment`

Client. Not in section 8. `/pay` with `?plan=care` or with no booking needs it. See correction 16.

Query `plan` absent: general quote. `plan=care` or `plan=care_monthly`: Care plan at `subscriptionPriceForTier`.

Success `{ ok: true, kind, reference, amountCents, currency, itemKey, email, details, mailto }`. The app shows `details` (the bank details) and `reference` to put on the transfer; `mailto` is an email draft for questions. `kind` is `general` or `plan`. `amountCents` is null for general. `itemKey` is `itemGeneral` or `itemPlan`. Link bodies contain the reference and, when there is an amount, the integer minor units and currency. No name, no session time. Errors: `unauthorized`, `no_profile`, `invalid`.

### `POST /api/v1/billing/subscription-checkout`

Client. Replaces `startSubscriptionCheckout`. Body may include `gateway` and `locale`. No other fields.

Success `{ ok: true, checkoutUrl, gateway }`. Errors: `unauthorized`, `no_profile`, `already_subscribed`, `not_configured`, `payment_failed`, `gateway_unavailable`.

### `POST /api/v1/billing/monthly-plan`

Client. Replaces `startMonthlyPlan`. Optional `gateway` and `locale`.

Request: `startsAtMs` positive integer; `format` default `video`.

Success `{ ok: true, reserved, skipped }` when existing credits are spent or the dev gateway confirms with no charge. Success `{ ok: true, checkoutUrl, gateway }` when a subscription checkout starts. Errors: `unauthorized`, `invalid`, `no_profile`, `no_therapist`, `no_credits`, `slot_taken`, `payment_failed`, `gateway_unavailable`.

### `PUT /api/v1/billing/auto-renew`

Client. Replaces `setAutoRenewPreference`.

Request: `enabled` boolean. Turning it on may activate immediately when the client is already past the package threshold.

Success `{ ok: true, enabled, activated }`. `activated` is true only when activation returned `activated`. Errors: `unauthorized`, `invalid`, `no_profile`.

### `POST /api/v1/billing/portal`

Client. Replaces `openBillingPortal`. Optional `locale`. No other body.

Stripe subscription: `{ ok: true, url, gateway: "stripe" }`. PayPal subscription: `{ ok: true, url, gateway: "paypal" }` (the PayPal manage URL; the source only knows Stripe). Errors: `unauthorized`, `not_configured`, `no_customer`, `gateway_unavailable`.

### `POST /api/v1/billing/payout-onboarding`

Therapist. Replaces `startPayoutOnboarding`. Optional `locale`.

Success `{ ok: true, url, gateway: "stripe" }`. Stripe Connect only. Errors: `unauthorized`, `not_configured`, `no_profile`.

### `POST /api/v1/gift-codes/preview`

Client. Replaces `previewGiftCode`.

Request: `code` trimmed, 1…32. The server re-quotes against the selected therapist's sliding-scale session price. It does not accept an amount.

Throttle: 20 previews per client account per hour; past it, 429 `too_many`.

Success `{ ok: true, preview: { code, creditCents, chargeCents, currency } }`. `code` is the normalized form, not the grouped display form.

Errors: `unauthorized`, `not_found` (also the schema failure and an unknown code), `no_profile` (no selected therapist, or that therapist is not approved), `already_covered`, and the quote reasons `void`, `expired`, `spent`, `currency`, `recipient`, `too_small`.

### `GET /api/v1/bookings/{id}/manual-payment`

Client owner. Replaces the booking branch of `/pay` (`quoteUnpaidBooking`, `manualPaymentChannels`, `paymentReference`).

When the booking is the caller's, `paymentStatus` is `unpaid`, and status is `pending` or `confirmed`: `kind` is `session` or `package` (a still-pending package is quoted as the package total, reference from the package id). Otherwise the response is the general quote, not `not_found`.

Success fields match `GET /api/v1/billing/manual-payment`. `itemKey` is `itemSession`, `itemPackage`, or `itemGeneral`. Errors: `unauthorized`, `no_profile`.

### `GET /api/v1/admin/settings`

New. Admin. Returns booleans, the default gateway, PayPal client id, PayPal env, manual email and bank details, and `secretSet: true|false` per secret key. Never returns a secret value. Keys are the table in roadmap section 8.1. Errors: `unauthorized`.

### `PUT /api/v1/admin/settings`

New. Admin. Partial object. Omitted secret stays. A secret set to `""` clears the override and falls back to the environment. Disabling the current default without a new default is `invalid`. Writes an audit row `settings.update` with key names only, not values.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`.

### `POST /api/stripe/webhook`

Replaces `src/app/api/stripe/webhook/route.ts`. Stripe signature on the raw body. Not under `/api/v1`. Not the `{ ok }` envelope.

Handled events: `checkout.session.completed`, `checkout.session.expired`, `customer.subscription.created`, `customer.subscription.updated`, `customer.subscription.deleted`, `account.updated`. Other types still return `{ "received": true }`. Replay is idempotent on the Stripe id via `payment_events`.

### `POST /api/paypal/webhook`

New. PayPal verification on the raw body, using the webhook id, before any booking change. Not under `/api/v1`. Not the `{ ok }` envelope. A second delivery of the same PayPal id does not create a second booking.

### `GET /api/cron/reminders`

Replaces `src/app/api/cron/reminders/route.ts`. `Authorization: Bearer <CRON_SECRET>`. That secret is not a user JWT and is not accepted on `/api/v1`.

Sends the 24h and 1h `session-reminder` once each (columns `reminder24hSentAt` and `reminder1hSentAt`), marks every `confirmed` booking whose scheduled end is at least 2 hours ago as `completed`, then runs `sweepAutoSubscriptions`. Success `{ processed, autoSubscriptions, completed }`. Missing or wrong secret is 401 `{ "error": "unauthorized" }`. The API also runs the same work itself every 5 minutes; both are idempotent, so an outside scheduler is optional.

## Care delivery

Join window for both token routes: from 15 minutes before `startsAt` until 15 minutes after `startsAt + duration`. Outside it, `403` and `outside_window`.

### `POST /api/v1/sessions/{bookingId}/token`

Participant, and the booking status is `confirmed`. Replaces `createMeetingToken` on the session page.

Success `{ ok: true, token, roomUrl }`. `token` is null when Daily is unset or minting fails; the page then shows video unavailable and does not treat that as an error. `isTherapist` on the token is true for the therapist participant. Errors: `unauthorized`, `not_found`, `outside_window`.

### `GET /api/v1/messages`

Client. Replaces `getOrCreateThread` and `getThreadMessages`. The first read creates the thread, matching the messages page.

Success `{ ok: true, threadId, messages }`. Each message: `id`, `senderRole` (`client` or `care_team`), `body` (decrypted), `crisisFlagged`, `createdAt`. Limit 200, oldest first. Errors: `unauthorized`, `no_profile`.

### `POST /api/v1/messages`

Client. Replaces `sendClientMessage`.

Request: `body` trimmed, 1…4000. Crisis detection runs and never rejects the write.

Success `{ ok: true, crisisFlagged }`. Errors: `unauthorized`, `invalid`, `no_profile`.

### `GET /api/v1/progress`

Client. Replaces `getMoodEntries` and `getGoals`.

Success `{ ok: true, moods, goals }`. Moods: last 30 days, limit 100, `id`, `score`, `note` (decrypted or null), `createdAt`. Goals: `id`, `title` (decrypted), `status` (`active` or `done`), `createdAt`. Errors: `unauthorized` (wrong role or missing profile, matching `requireClient`). This read does not write an audit row. The client's own progress is not the shared-progress read.

### `POST /api/v1/progress/mood`

Client. Replaces `checkInMood`. Request: `score` integer 1…5; optional `note` trimmed max 1000. Success `{ ok: true }`. Errors: `unauthorized`, `invalid`.

### `POST /api/v1/progress/goals`

Client. Replaces `addGoal`. Request: `title` trimmed 1…200. Success `{ ok: true }`. Errors: `unauthorized`, `invalid`.

### `POST /api/v1/progress/goals/{id}/toggle`

Client. Replaces `toggleGoal`. Flips `active`/`done`. Success `{ ok: true }`. Errors: `unauthorized`, `invalid`.

### `PUT /api/v1/progress/sharing`

Client. Replaces `setProgressSharing`. Request: `share` boolean. Success `{ ok: true }`. Errors: `unauthorized`, `invalid`.

### `GET /api/v1/reports`

Client. Replaces `getClientReports`. Success `{ ok: true, reports }` of `id`, `category`, `subject`, `body` (both decrypted), `status`, `crisisFlagged`, `createdAt`. The current type does not include `bookingId`. Errors: `unauthorized`, `no_profile`.

### `POST /api/v1/reports`

Client. Replaces `submitReport`.

Request: `category`; `subject` trimmed 3…120; `body` trimmed 10…4000; optional `bookingId` uuid. A booking id that is not the reporter's is stored as null and the report is still filed. Cap 5 in the trailing 24 hours. Crisis detection does not block the insert. The support email, when `SUPPORT_EMAIL` is set, carries the report id, category, and crisis flag only.

Success `{ ok: true, crisisFlagged }`. Errors: `unauthorized`, `invalid`, `no_profile`, `too_many`.

### `GET /api/v1/groups`

Access JWT with a client or therapist profile. Replaces `listOpenGroups` and `getGroupsFacilitatedBy`.

Success `{ ok: true, open, facilitated }`. `open` items: `id`, `track`, `title`, `titleFa`, `description`, `descriptionFa`, `capacity`, `priceCents`, `currency`, `curriculum` (`title`, `titleFa`), `memberCount`, `facilitatorName`, `facilitatorNameFa`, `isMember`, `nextSessionAt`. A therapist caller is passed as no client id, so `isMember` is false, matching the page. `facilitated` is present for a therapist profile (approved or not) and is `id`, `track`, `title`, `titleFa`, `description`, `descriptionFa`, `capacity`, `priceCents`, `currency`, `isOpen`, `curriculum`, `createdAt`. It is an empty array for a client. Errors: `unauthorized`, `no_profile`.

### `GET /api/v1/groups/{id}`

Active member or the facilitator. Replaces `getGroup`, `getUpcomingGroupSessions`, and `isGroupMember` as the detail page uses them.

Success `{ ok: true, group, sessions, isMember, isFacilitator }`. Group fields match the facilitated shape above. Sessions: `id`, `startsAt`, `startsAtMs`, `durationMin`, `status`, `videoRoomUrl`, scheduled and from one hour ago forward. Anyone else, including a signed-in non-member, gets `not_found`. Errors: `unauthorized`, `not_found`.

### `POST /api/v1/groups`

Approved therapist. Replaces `createGroup`.

Request: `track`; `title` trimmed 3…120; optional `titleFa` max 120; optional `description` and `descriptionFa` max 1000; `capacity` integer 2…12 default 8; `priceCents` integer 0…50000 default 0; `curriculum` max 16 of `{ title: 1…200, titleFa: max 200 or null }`, default `[]`. Currency is copied from the therapist profile.

Success `{ ok: true, groupId }`. Errors: `unauthorized`, `invalid`.

### `POST /api/v1/groups/{id}/sessions`

Facilitating therapist (approved, and `facilitatorId` is the caller). Replaces `scheduleGroupSession`.

Request: `startsAtMs` positive integer and in the future; `durationMin` integer 30…120 default 60. A Daily room is created on the server. Failure to create the room still inserts the session with a null URL.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`.

### `POST /api/v1/groups/{id}/join`

Client. Replaces `joinGroup`. Optional `gateway` and `locale` when the price is above 0. Path supplies the id; no body is required otherwise.

An active membership returns `{ ok: true }`. Price 0, or the dev gateway with no charge, returns `{ ok: true }` and sets the membership active (`payment_provider=none` when the price is 0). A priced checkout returns `{ ok: true, checkoutUrl, gateway }`. Pending membership holds a seat. Enrollment hold is 30 minutes.

Errors: `unauthorized`, `invalid`, `no_profile`, `full`, `payment_failed`, `gateway_unavailable`.

### `POST /api/v1/groups/{id}/leave`

Client. Replaces `leaveGroup`. No body. Deletes the membership row. Success `{ ok: true }` even when the caller was not a member. Errors: `unauthorized`, `invalid`, `no_profile`.

### `POST /api/v1/group-sessions/{id}/token`

Active member or facilitator, session status `scheduled`. Replaces `createMeetingToken` on the group session page. Same success and errors as the 1:1 token route. `isTherapist` on the token is true for the facilitator.

## Therapist and admin reads of client content

### `GET /api/v1/therapist/clients`

Therapist. Replaces `getTherapistClients`. Success `{ ok: true, clients }` of `clientId`, `name`, `sharing`. Clients who selected this therapist. Errors: `unauthorized`, `no_profile`.

### `GET /api/v1/therapist/clients/{clientId}/progress`

The selected therapist, and `shareProgressWithTherapist` is true. Replaces `getSharedProgress`. Writes one audit row `progress.view` (actor, action, subject client id, time; no payload).

Success `{ ok: true, clientName, moods, goals }` with the same mood and goal fields as `GET /api/v1/progress`. Otherwise `not_found` (missing client, not the selected therapist, or sharing off — one code). Errors: `unauthorized`, `not_found`.

### Safety follow-ups (audit J-04)

A crisis flag on an intake note, a client message, or a report opens one `safety_follow_ups` row (one open row per flagged record) after the write, and staff get a content-free alert at `SAFETY_ALERT_EMAIL` (else `SUPPORT_EMAIL`) and `SAFETY_ALERT_PHONE`: a reference `SF-XXXXXXXX`, the source, the due time (4 hours, pending clinical sign-off), and the queue link. A failure here is logged and never fails or rolls back the client's write.

- `GET /api/v1/admin/safety?status=open|closed` (`safety:read`): `{ ok: true, followUps: [{ id, reference, source, status, clientName, clientEmail, ownerName, outcome, dueAt, overdue, createdAt, closedAt }], outcomes }`. Open rows sort by due time; closed shows the latest 100. No flagged text is returned. Bad status: `invalid`.
- `POST /api/v1/admin/safety/:id/claim` (`safety:manage`): sets the caller as owner. `not_found`, or 409 `closed`.
- `POST /api/v1/admin/safety/:id/close` (`safety:manage`): `{ outcome }`, one of `contacted_safe`, `referred_emergency`, `no_risk_found`, `unreachable`, `duplicate`. There is no free-text note. Errors `invalid`, `not_found`, 409 `closed`.

`GET /api/v1/admin/overview` adds `care.openSafety`.

### Consent and data rights (audit F-07, F-08)

Health-data writes need the client's current `health_data` consent: `PUT /me/intake`, `POST /messages`, `POST /progress/mood`, `POST /progress/goals`, `POST /reports`. Without it they answer 403 `consent_required`. Reads never need it.

- `GET /api/v1/me/consents` (any signed-in account): `{ ok: true, version, consents: [{ kind, granted, version, at }] }`, the latest event per kind.
- `POST /api/v1/me/consents` (client): `{ kind: "health_data", granted: bool }`. Appends a `granted` or `withdrawn` event. Any other kind: `invalid`.
- `GET /api/v1/me/export` (any signed-in account except the protected super admin): `{ ok: true, export }`, the account, consent history, and for a client the profile with the decrypted intake note, messages, mood, goals, reports, sessions, and safety follow-up status; for a therapist the profile and sessions. Five per hour per account, then `too_many`.
- `POST /api/v1/me/delete` (client): `{ password }`. Errors `invalid`, `wrong_password`, 409 `has_upcoming_sessions` (a pending or confirmed future booking), `too_many` (10 per 15 minutes). Deletes the care thread and messages, mood, goals, reports, group memberships, sign-in credentials, two-factor, refresh tokens, calendar connections and verification rows; clears the intake note and preferences; records `health_data` withdrawn; renames the user to a placeholder with a `@deleted.invalid` address. Booking, payment, gift, consent and safety rows stay. Clears the auth cookies. A therapist or staff token gets 401 `unauthorized`.

### `GET /api/v1/admin/threads`

Admin. Replaces `listThreadsForCareTeam`. Success `{ ok: true, threads }` of `id`, `lastMessageAt`, `clientName`. No message body. Newest activity first. Errors: `unauthorized`.

### `GET /api/v1/admin/threads/{id}`

Admin. Replaces `readThreadAsCareTeam`. Writes audit `messages.read` and sets `readAt` on unread client messages in the thread.

Success `{ ok: true, thread: { id, clientId, lastMessageAt, createdAt }, clientName, messages }` with decrypted message fields as on `GET /api/v1/messages`. Errors: `unauthorized`, `not_found`.

### `POST /api/v1/admin/threads/{id}/replies`

Admin (`role=admin`, which is already what `sendCareTeamReply` checks). Replaces `sendCareTeamReply`.

Request: `body` trimmed 1…4000. Sends `new-message` and, when the client has a phone, an SMS. Neither includes the message body.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`.

### `GET /api/v1/admin/therapists/queue`

Admin (`therapists:read`). The vetting page's query (`GET /api/v1/admin/therapists?queue=true` is the same). Success `{ ok: true, therapists }` of `id`, `name`, `email`, `headline`, `licenseCountry`, `licenseRegion`, `licenseNumber`, `vettingStatus`, `vettingCredentials`, `vettingCulturalReview`, `vettingTrialSessions`, `payoutsEnabled`, ordered by `createdAt`. Errors: `unauthorized`.

### `POST /api/v1/admin/therapists/{id}/vetting`

Admin. Replaces `setVettingStep`. This is the call that must not honor `ADMIN_AUTH_DISABLED`.

Request: `step` (`credentials`, `culturalReview`, `trialSessions`); `outcome` `passed`, `failed`, or `pending`. A step is rejected with `step_locked` unless every earlier step is `passed`. An outcome other than `passed` resets later steps to `pending`. Overall status is derived, never posted.

Two rules (audit G-10, `domain/vetting.CheckDecision`): `credentials` cannot pass without a `license` document on file (409 `documents_required`), and a decision that would make the therapist `approved` must come from a different reviewer than the one who last passed `credentials` (409 `second_reviewer_required`; `therapist_profiles.vetting_credentials_by` holds that reviewer, and a pass with no recorded reviewer must be re-run). Every decision writes a `therapist_status_logs` row with `stage` = the step and `outcome`.

Success `{ ok: true }`. Errors: `unauthorized`, `invalid`, `step_locked`, `documents_required`, `second_reviewer_required`.

### Vetting documents, history, and notes (audit G-10)

- `GET /api/v1/therapist/documents` (therapist with 2FA): `{ ok, documents: [{ id, kind, fileName, contentType, sizeBytes, sha256, createdAt }], kinds, maxBytes }`. `no_profile` before the therapist profile exists.
- `POST /api/v1/therapist/documents` (therapist with 2FA): multipart `kind` (`license`, `identity`, `qualification`, `insurance`, `other`) and `file`, at most 5 MB (nginx allows 6 MB on this route only). The type is sniffed from the bytes: PDF, JPEG, or PNG, else 415 `unsupported_type`. 413 `too_large`, 409 `too_many_documents` (20), `invalid`. 201 `{ ok, document }`. The bytes are stored as `v1:` ciphertext.
- `DELETE /api/v1/therapist/documents/:docId` (therapist): 409 `locked` once credentials have passed; `not_found`.
- `GET /api/v1/admin/therapists/:id/documents` (`therapists:vet`): the list, never the bytes.
- `GET /api/v1/admin/therapists/:id/documents/:docId` (`therapists:vet`): the file as an attachment (`nosniff`, sandboxed CSP). Each read writes an `admin.document_read` row to `admin_actions` in the same transaction. `not_found` for a document under another therapist.
- `GET /api/v1/admin/therapists/:id/status-history`: `{ ok, history: [{ id, fromStatus, toStatus, stage, outcome, note, reviewerName, createdAt }] }`, newest first. `stage` is a step, `note`, or `licence_changed`.
- `POST /api/v1/admin/therapists/:id/status` (`therapists:vet`): `{ note }` (1–2000 characters) adds a note. It changes no status: any `toStatus` is 400 `status_derived`.
- `POST /api/v1/admin/therapists` and `PATCH /api/v1/admin/therapists/:id` ignore every vetting field. A created therapist starts `pending`; a PATCH that changes `licenseCountry`, `licenseRegion`, or `licenseNumber` resets every step to `pending` and logs `licence_changed`.

### `DELETE /api/v1/admin/users/:id` (audit J-14)

`users:delete`; a staff account also needs `roles:manage`. Erases rather than deletes, through the same code as `POST /api/v1/me/delete` (`privacy.EraseAccount`), so bookings, payments, gifts, consent history, audit rows, and safety follow-ups keep their references:

- every role: name and email become a placeholder; phone, image, password, two-factor, refresh tokens, calendar links and feed, verification rows, and staff role assignments are removed.
- client: care thread, mood, goals, reports, group places, intake note, and preferences are removed; health-data consent is recorded as withdrawn.
- therapist: profile text, schedule, payout account, and vetting documents are removed; the profile becomes `rejected`, so it is never matched again. The status log stays.

Errors: 409 `has_upcoming_sessions` (the client or therapist has a pending or confirmed future booking; cancel it first), 403 `protected_account`, `not_found`, `invalid`, `forbidden`.

### Admin audit log (audit G-17)

Every successful `POST`, `PUT`, `PATCH`, or `DELETE` under `/api/v1/admin/` writes an `admin_actions` row (migration 00011; `audit_logs` keeps the reads of client records and is unchanged): `action` `admin.mutation`, `detail` the method and route pattern (`PATCH /api/v1/admin/users/:id`), `subject_id` the first id in the path. No body, query, or response is stored. A refused request (status 400 or above) writes nothing.

- `GET /api/v1/admin/audit` (`audit:read`, granted to the default admin role by migration 00011): `{ ok, entries: [{ id, actorName, actorEmail, action, detail, subjectId, subjectClientId, createdAt }], pageSize }`, newest 100 across `audit_logs` and `admin_actions`. `?before=<RFC3339>` pages back; `?actor=<id>` and `?subject=<id>` narrow. Bad values: `invalid`.

### `POST /api/v1/admin/gift-codes`

Admin. Replaces `issueGiftCode`.

Request: `amountCents` integer 100…500000; `currency` three letters, stored uppercased; optional `recipientEmail` (email max 160, or `""`); optional `note` trimmed max 120; optional `expiresOn` (`yyyy-MM-dd` or `""`). Expiry is the following UTC midnight, so the named day still works. The plaintext code is returned once, in display groups of four. It is not logged.

Success `{ ok: true, code }`. Errors: `unauthorized`, `invalid`.

### `POST /api/v1/admin/gift-codes/{id}/void`

Admin. Replaces `voidGiftCode`. No body. Sets `status` to `void`. Credit already held on a booking stays held. Success `{ ok: true }` even when the id does not exist. Errors: `unauthorized`, `invalid`.

### `GET /api/v1/admin/gift-codes`

Admin. Not in section 8. The gift-code page needs it. See correction 17.

Success `{ ok: true, codes, currencies }`. `codes` is the newest 50: `id`, `code` (the page renders `formatGiftCode`), `amountCents`, `remainingCents`, `currency`, `recipientEmail`, `note`, `status`, `expiresAt`, `createdAt`. `currencies` is the sorted set of therapist profile currencies, or `["USD"]` when none exist. Do not log codes. Errors: `unauthorized`.

### `GET /api/v1/admin/overview`

Admin (`admin` or `super_admin`). New after the refactor; the admin cockpit opens on it. Counts only: no name, email, or content field appears.

Success `{ ok: true, accounts, therapists, bookings, care, billing }`:

- `accounts`: `clients`, `therapists`, `staff`, `newLast7Days`, `newLast30Days` (accounts by role, and sign-ups).
- `therapists`: `pending`, `inReview`, `approved`, `rejected`, `awaiting` (pending plus in review), `payoutsNotSet` (approved without payouts connected).
- `bookings`: `upcomingConfirmed`, `next7Days`, `completed30Days`, `cancelled30Days`.
- `care`: `threads`, `awaitingReply` (threads whose newest message is from a client), `openReports`, `crisisFlagged30d` (flagged messages and reports in the last 30 days).
- `billing`: `activeGiftCodes`, `activeSubscriptions`, `payoutsOwed` (bookings with `payout_state = owed`).

Errors: `unauthorized`.

## Calendars and dev

### `/api/v1/calendar/feed-token` (audit J-09, migration 00012)

Only the SHA-256 hex of the feed token is stored (`user.calendar_token_hash`); the old `calendar_token` column is always null (migration 00012 hashed every existing token in place, so subscribed calendars kept working). The token is therefore shown once.

- `GET`: participant JWT. `{ ok: true, active }`, whether a feed address exists. Never returns the token.
- `POST`: participant JWT, refused for a protected account (`protected_account`). Makes a new token (32 random bytes, hex, 64 characters), replaces any earlier one (whose address then answers 404), and returns `{ ok: true, token }`. The feed URL is `{APP_BASE_URL}/api/calendar/{token}`.
- `DELETE`: participant JWT, refused for a protected account. Turns the feed off. `{ ok: true }`.
- A password reset (`POST /api/v1/auth/password/reset`) and account erasure also turn the feed off.

Errors: `unauthorized`, `protected_account`, `calendar_failed`.

### `GET /api/v1/calendar/connections`

Access JWT. Not in section 8. See correction 18.

Success `{ ok: true, available, connected }`. Each is an array of `google` and/or `outlook`. `available` is the providers with client id and secret configured. `connected` is the rows for this user. No tokens. Errors: `unauthorized`.

### `DELETE /api/v1/calendar/connections/{provider}`

Access JWT. Replaces `disconnectCalendar`. `provider` is `google` or `outlook`. Deletes that user's row. Synced event rows cascade. Success `{ ok: true }` even when no row existed. Errors: `unauthorized`, `invalid`.

### `GET /api/calendar-sync/{provider}/start`

Access JWT (cookie, because this is a browser navigation). Replaces the OAuth start route.

`provider` is `google` or `outlook`. Unknown provider: 404 `{ "error": "unknown provider" }`. Unconfigured: 503 and `not_configured`. No session: redirect to `/sign-in`. Otherwise set an HttpOnly `SameSite=Lax` state cookie (`calsync_state_{provider}`, max age 600 seconds, path `/`) and redirect to the provider.

### `GET /api/calendar-sync/{provider}/callback`

Access JWT plus query `code` and `state`. Replaces the callback route. Compares `state` to the cookie, then deletes the cookie. Tokens are encrypted at rest with the app cipher.

Success and failure both redirect to `{APP_BASE_URL}/dashboard?calendar=connected` or `?calendar=error`. Unknown provider: 404 `{ "error": "unknown provider" }`. No session: redirect to `/sign-in`. A bad or missing code/state is `calendar=error`, not a JSON error.

### `GET /api/calendar/{token}`

Capability token. Replaces the ICS route. No user JWT.

Token missing, shorter than 32 characters, or unknown (its SHA-256 matches no `calendar_token_hash`): 404 empty body. Success is `text/calendar; charset=utf-8`, `Content-Disposition: attachment; filename="ronas.ics"`, `Cache-Control: private, max-age=300`. Events are confirmed or completed sessions since seven days ago, for the owner as client or as therapist. Summary is exactly `RONAS session`. No names and no clinical fields.

### `GET /api/dev/emails`

Non-production only. Replaces the dev gallery. 404 `{ "error": "not found" }` when `NODE_ENV` is `production`.

No query: HTML index of every registry template in `fa` and `en`. Query `t` is the template name, `l` is `fa` or else `en`, `format=text` returns plain text, otherwise HTML. Unknown `t`: 404 `{ "error": "unknown template", "known": [...] }`. This route renders templates. It is not a product send-site.

## Pricing and Packages

### `GET /api/v1/pricing`

Public, no auth. Returns the active plans, packages, baseline session rate, and budget tier discounts/caps for client-facing displays (landing page, plan picker, booking).

Success:
```json
{
  "ok": true,
  "plans": [
    {
      "id": "uuid",
      "key": "care_monthly",
      "type": "plan",
      "name": "RONAS Care",
      "nameFa": "روناس کِر",
      "description": "...",
      "descriptionFa": "...",
      "priceCents": 12900,
      "currency": "USD",
      "interval": "month",
      "sessionsCount": 4,
      "discountBps": 0,
      "validityDays": 30,
      "stripePriceId": "price_...",
      "stripeProductId": "prod_..."
    }
  ],
  "packages": [
    {
      "id": "uuid",
      "key": "package_4",
      "type": "package",
      "name": "4-Session Package",
      "nameFa": "بسته ۴ جلسه‌ای",
      "priceCents": 18000,
      "currency": "USD",
      "interval": null,
      "sessionsCount": 4,
      "discountBps": 1000,
      "validityDays": 120,
      "stripePriceId": "price_...",
      "stripeProductId": "prod_..."
    }
  ],
  "sessionPriceCents": 5000,
  "currency": "USD",
  "tierDiscounts": {
    "standard": 0,
    "reduced": 2000,
    "sliding": 4000
  },
  "tierMaxPrices": {
    "standard": 6500,
    "reduced": 5000,
    "sliding": 4000
  }
}
```

### `GET /api/v1/admin/pricing`

Admin JWT (`role=admin` or `role=super_admin`). Returns full pricing configuration including inactive items, Stripe configuration status, and fee parameters.

Success `{ ok: true, plans, packages, rates, sessionPriceCents, currency, platformFeeBps, tierDiscounts, tierMaxPrices, stripeConfigured }`.
Errors: `unauthorized`.

### `PUT /api/v1/admin/pricing/plans/:id`

Admin JWT. Updates an existing plan or package. If amount or interval changes, it marks the plan as needing Stripe sync.

Body: optional fields `{ name, nameFa, description, descriptionFa, priceCents, sessionsCount, discountBps, validityDays, active }`.
Success: `{ ok: true, plan }`.
Errors: `unauthorized`, `not_found`, `invalid`.

### `POST /api/v1/admin/pricing/plans/:id/sync`

Admin JWT. Syncs a specific plan or package with Stripe (creates/updates Stripe Product and creates/activates Price ID, archiving previous Price IDs if amount/interval changed).

Success: `{ ok: true, plan }`.
Errors: `unauthorized`, `not_found`, `gateway_unavailable`.

### `POST /api/v1/admin/pricing/sync`

Admin JWT. Syncs all active plans and packages with Stripe.

Success: `{ ok: true, plans }`.
Errors: `unauthorized`, `gateway_unavailable`.

### `GET /api/v1/admin/calendar/events`

Admin (`calendar:read`). Query: optional `therapistId`; optional `start` and `end` (RFC3339; default the last 7 days to a month ahead; `end` after `start`, at most 366 days apart); optional `status` `active` (default: pending, confirmed, completed), `cancelled` (every `cancelled_*`), or `all`. Success `{ ok: true, events }` sorted by `startsAt`: bookings (`type: "booking"`, `clientName`) and, except with `cancelled`, time off (`type: "time_off"`, `status: "blocked"`, `note`). Errors: `invalid` (bad date, range, or status), `unauthorized`, `forbidden`.

### `PUT /api/v1/admin/pricing/tiers`

Admin JWT. Updates the baseline session price, the budget-tier discounts, and the tier matching caps. Every charge, quote, and the matching filter read these through `pricing.Tiers`, so the public pricing shows what is charged.

Body: `{ sessionPriceCents, platformFeeBps, tierDiscounts, tierMaxPrices }`. `tierDiscounts` and `tierMaxPrices` take only `standard`, `reduced`, `sliding`; a discount is 0…10000 bps and a cap 1…100000 minor units. `platformFeeBps` may only repeat the fixed 2500 (every split uses `domain.PlatformFeeBps`). Anything else is `invalid` and nothing is stored.
Success: `{ ok: true }`.
Errors: `unauthorized`, `invalid`.

## Security review changes (phase 10)

Behaviour added by the source review; the per-route sections above still describe the rest.

- **Identity routes** (`/api/v1/auth/*` with a body) need `Content-Type: application/json`, else 415 `invalid`.
- **`POST /api/v1/auth/sign-out`** reads the `ronas_refresh` cookie first and a bearer only without one; both cookies are cleared on every answer.
- **Two-factor** `verify`, `enable`, and `disable`: 5 attempts per account per 15 minutes, then 429 `too_many`; a success resets the count. `enable` revokes every refresh family of the account except the caller's (from the refresh cookie). `backup-codes` needs an access token with `twoFactor: true`, else 403 `two_factor_required`.
- **Admin roles:** `POST /admin/roles`, `PUT /admin/roles/:id`, `POST /admin/users/:id/role`, and a staff `role` on `POST /admin/users` or `PATCH /admin/users/:id` answer 403 `beyond_grant` when they would give or touch keys the caller does not hold. `PUT` on the built-in admin role: 403 `system_role`; a `PUT` without `permissions` keeps the role's keys. `POST /admin/users/:id/role`: the caller's own id is 403 `forbidden`, the super admin 403 `protected_account`, a non-staff account 400 `invalid`.
- **`PATCH /api/v1/admin/users/:id`**: `email` or `emailVerified` needs `roles:manage` (else 403 `forbidden`); a new email revokes the account's refresh tokens and pending reset and verification links. A role change of one's own account is 403 `forbidden`.
- **`GET /api/v1/admin/users/:id`**: `detail` is `{ user: { id, name, email, emailVerified, role, phone, twoFactorEnabled, createdAt }, clientProfile?: { id, timezone, selectedTherapistId, hasIntake }, therapistProfile?: { id, vettingStatus, timezone }, bookingsCount }`.
- **`POST /api/v1/admin/assignments`**: an unapproved therapist is 404 `not_found`; a change of therapist turns the client's progress sharing off. `POST /api/v1/matches/selection` and `DELETE` do the same.
- **`POST /api/v1/admin/therapists/:id/vetting`**: a reviewer acting on their own therapist profile gets 403 `self_review`.
- **`PUT /api/v1/progress/sharing`** and **`PATCH /api/v1/me/preferences`** turning sharing on need health-data consent (403 `consent_required`); turning it off does not. **`GET /api/v1/therapist/clients/:clientId/progress`** is `not_found` unless the therapist is approved and the client's latest health-data consent is a grant. `GET /api/v1/matches` skips the model reorder without that consent.
- **`POST /api/v1/bookings/:id/reschedule`** inside the therapist's cancellation window: 409 `too_late`.
- **Webhooks:** see the Payments bullet in `CLAUDE.md` (Stripe `payment_status`, `async_payment_succeeded`, PayPal order binding, refund of a payment for a cancelled booking).

## Security review follow-ups (phase 11)

- **`PATCH /api/v1/me/profile`**: when `concerns` differ from the stored set (order ignored, a duplicate counts as a change) the request needs health-data consent, else 403 `consent_required`. A name, phone, dialect, or tier edit with the same concerns does not.
- **`POST /api/v1/progress/goals/:id/toggle`** needs health-data consent (403 `consent_required`).
- **`GET /api/v1/me/export`** adds `calendarConnections` (`provider`, `connectedAt`; never a token); under `client`: `groups`, `packages`, `subscriptions`, `giftCredit` (no code), `vouchers`; under `therapist`: `availability`, `timeOff`, `documents` (kind, file name, type, size, date; never the file).
- **`POST /api/v1/admin/sessions/:id/refund`**: when the gateway refunded but the booking could not be updated, 500 `refund_unrecorded`; the audit log still records the call. Staff must not retry it.
- **`GET /api/v1/admin/settings`** adds `testMode`: enabled gateways on test credentials (`stripe` with an `sk_test_`/`rk_test_` key, `paypal` on `sandbox`).
- **Manual payment references** are `RNS-<kind>-` plus the first 10 hex characters of the record id (was 6); an old reference is the start of the new one.

## Payment reconciliation (phase 12)

- **Webhooks:** Stripe `charge.refunded`, `charge.dispute.created`, `charge.dispute.closed`; PayPal `PAYMENT.CAPTURE.REFUNDED`, `PAYMENT.CAPTURE.REVERSED`, `CUSTOMER.DISPUTE.CREATED`, `CUSTOMER.DISPUTE.RESOLVED`. They match bookings and packages by payment intent or capture id. A full refund or a lost dispute sets `paymentStatus: refunded` (an active package becomes `refunded`, an owed or held payout `none`); an opened dispute sets `disputed` and an owed payout `held`; a won dispute restores `paid` (or `covered`) and `owed`. A partial refund changes nothing. The booking's own status never changes here. Subscribe the webhook endpoints to these events in each provider's dashboard.
- **`POST /api/v1/sessions/:bookingId/token`**: 403 `payment_required` when the booking's `paymentStatus` is not `paid` or `covered`.
- **`POST /api/v1/bookings`** and **`POST /api/v1/billing/monthly-plan`** with `gateway: "manual"`: 409 `transfer_too_soon` for a first session under 72 hours away; 409 `unpaid_limit` when the client would hold more than 2 upcoming unpaid transfer sessions (a monthly plan counts all its sessions). A transfer booking is stored with `paymentProvider: manual`. The dev gateway stores `paymentStatus: paid`.
- **`GET /api/v1/bookings/:id/manual-payment`** adds `payBy` (RFC3339 UTC, 48 hours before the start) for a transfer session; it is released then if unpaid.
- **`PATCH /api/v1/admin/sessions/:id`**: a field equal to its current value is no change. Allowed: `status` confirmed to `completed` after the session ended; `paymentStatus` unpaid to `paid` for a `manual` booking that is confirmed or completed (payout becomes `owed`, a pending package waiting for the transfer becomes active and the session `covered`); `format` (`video`, `audio`, `chat`) of a pending or confirmed session that has not started. Anything else: 409 `invalid_transition`; an unknown format: 400 `invalid`.
- **`GET /api/v1/admin/overview`**: `billing` adds `paymentIssues` and `awaitingTransfer`.

## Admin revamp and super admin override (phase 13)

- **`GET /api/v1/admin/permissions`**: each item is `{ key, name, module, description }` (camelCase; it was the Go field names before, which left the permission matrix empty).
- **`GET /api/v1/admin/roles`**: `permissions` is always a list (never `null`) and each role adds `members`, the number of staff accounts assigned to it.
- **`DELETE /api/v1/admin/roles/:id`** (`roles:manage`): deletes a custom role within the caller's grant. 409 `role_in_use` while any account holds it; 403 `system_role` for the built-in role.
- **`PUT /api/v1/admin/roles/:id`**: the built-in admin role is editable by the super admin; anyone else still gets 403 `system_role`.
- **`GET /api/v1/admin/me/permissions`**: the super admin's list also holds `override`.
- **Override routes** (only a caller holding `override`, i.e. the super admin; others get 403 `forbidden`). Each needs `reason` (10–300 characters after trimming; 400 `reason_required`) and writes one `admin.override` audit row with what changed and the reason; nothing changed is 409 `no_change`.
  - **`POST /api/v1/admin/therapists/:id/override`** `{ credentials, culturalReview, trialSessions, reason }`, each `pending`, `passed`, or `failed` (400 `invalid` otherwise). Writes the steps and the derived status without the step order, licence document, or second reviewer; credentials passed here record the super admin as their reviewer. Answers `{ ok, vettingStatus }`.
  - **`POST /api/v1/admin/sessions/:id/override`** `{ status?, paymentStatus?, payoutState?, format?, reason }`, each within the bookings CHECK values. Writes the stored values only: no money moves, nothing is sent, calendars are untouched.
  - **`POST /api/v1/admin/therapists/:id/documents`** multipart `kind`, `file`, `reason`: files a document for the therapist without the 20-file cap (size and type rules still apply). 201 `{ ok, document }`.
- **`GET /api/v1/admin/audit`** accepts `?action=` (`admin.override`, `admin.mutation`, `admin.document_read`, `messages.read`, `progress.view`; anything else 400 `invalid`).
