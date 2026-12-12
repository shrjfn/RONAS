# Source security review, December 2026 (G-29, code half)

A read of the Go API and the web app, done as four separate reviews: authentication, object-level access control, the admin surface, and payments plus the web app. Each finding below was checked against the code before it was fixed or listed. This is not a penetration test. The staging pentest in G-29 still needs an outside tester.

## Fixed in phase 10

| # | Severity | Finding | Fix |
|---|---|---|---|
| S-01 | High | Sign-out did nothing when the browser held an access token: the bearer header won over the refresh cookie, the refresh parse failed, and nothing was revoked or cleared | Sign-out reads the refresh cookie first, clears both cookies on every answer; the web app sends no bearer on sign-out |
| S-02 | High | No attempt limit on TOTP codes (sign-in verify, enable, disable); `failed_verification_count` was written but never read | 5 tries per account per 15 minutes, then `too_many` |
| S-03 | High | `roles:manage` was full admin: it could give its own role any key, assign itself the built-in admin role, create full admins, and wipe the built-in role's keys with a description-only edit | Grants stay within the caller's own keys; built-in role read-only; no self-assignment; only staff targets; a description edit keeps keys |
| S-04 | High | `users:update` alone could change a client's email and verified flag, then reset the password and read their health data | Email and verified flag need `roles:manage`; an email change ends the account's sessions and voids pending links |
| S-05 | High | A cancelled booking whose Stripe checkout was still open was confirmed when the client later paid it: with a gift code, a repeatable discount, an overpaid therapist, and a double-booked slot | A payment for a cancelled booking is recorded and refunded; the booking stays cancelled |
| S-06 | Medium | Login CSRF: identity routes parsed any content type, so a cross-site `text/plain` form could sign a visitor into an attacker's account | Identity routes accept only `application/json` |
| S-07 | Medium | A session opened before TOTP enrolment became a two-factor session on its next refresh | Enrolment revokes every other session; new backup codes need a two-factor token |
| S-08 | Medium | Progress sharing followed the client to any therapist they selected next, and an admin could assign an unvetted therapist | Changing therapist turns sharing off; assignment needs an approved therapist; the read needs an approved therapist |
| S-09 | Medium | Withdrawing health-data consent did not stop a therapist reading shared progress, nor the client's concerns going to the matching model | Both stop without current consent; turning sharing on needs consent |
| S-10 | Medium | Admin permissions came from the token's role claim; an erased staff account fell back to the full default admin set for the token's life | Permissions read the database role; erasure demotes a staff account to client |
| S-11 | Medium | PayPal confirmed on any capture naming a booking in `custom_id`, whatever order it belonged to | Capture and confirmation need the order id the booking's own checkout stored |
| S-12 | Medium | Stripe confirmed `checkout.session.completed` even when a delayed method had not paid yet | Confirms only when `payment_status` is not `unpaid`; `async_payment_succeeded` confirms the rest |
| S-13 | Medium | The dev gateway and the public dev encryption key switched on whenever `APP_ENV` was not exactly `production` (empty or misspelt included) | Only `development` or `test` are non-production |
| S-14 | Medium | `GET /admin/users/:id` returned whole models: calendar token hash, intake ciphertext, payment customer id, clinical concerns | Named fields only |
| S-15 | Low-medium | Rescheduling ignored the cancellation window, so move-then-cancel turned a late cancellation into a refund | No reschedule inside the window |
| S-16 | Low | Changing a plan's price kept charging its old synced Stripe Price | A price, count, or discount change drops the synced Price |
| S-17 | Low | Calendar OAuth accepted a therapist or staff token without two-factor | Same two-factor rule as the other participant routes |
| S-18 | Low | A staff account with a therapist profile could review its own vetting steps | `self_review` refusal |

Tests: `apps/api/internal/auth/hardening_test.go` and `apps/api/internal/integration/phase10_test.go`.

## Open: needs a decision

| # | Severity | Finding | Decision needed |
|---|---|---|---|
| D-01 | Medium | Bank transfer (manual gateway) confirms sessions, monthly series, and group seats unpaid, with no cap, no payment deadline, and video access before payment. Monthly-plan rows are stored as provider `none`, so they are hard to reconcile | How many unpaid bookings a client may hold, when an unpaid one is released, whether a session can start unpaid |
| D-02 | Medium | `PATCH /admin/sessions/:id` writes status, payment status, and start time with no state rules (mark paid without payment, move a session with no availability check) | Which transitions staff may make by hand; whether manual reconciliation needs its own route |
| D-03 | Medium | Stripe dashboard refunds and chargebacks are not handled; the booking stays paid and the payout stays sent | Refund and dispute policy (G-11) |
| D-04 | Low | Consent version is not compared: consent given under an older text passes forever | Whether a version bump re-asks everyone (needs a re-consent screen) |
| D-05 | Low | Budget tier (up to the sliding-scale discount) is self-declared and can change before each purchase | Whether tiers need evidence or a cooldown |
| D-06 | Low | `PATCH /me/profile` writes concerns without the consent gate | Whether withdrawal should block or erase concerns |
| D-07 | Low | The data export misses group places, packages, subscriptions, gift redemptions, calendar links, and a therapist's schedule and document list | Confirm the export scope with counsel, then add them |
| D-08 | Low | The CSP limits framing and base URI but not scripts | A nonce-based script policy needs Next.js middleware changes and testing |
| D-09 | Low | Test Stripe keys and PayPal sandbox are accepted in production | Refuse them, or warn in admin settings |
| D-10 | Low | Anyone can lock an account's sign-in for 15 minutes with 10 bad passwords (the limit is per email) | Accept, or add a per-address limit with a softer per-account one |
| D-11 | Low | Two tabs refreshing with the same refresh token at once sign the user out everywhere (no grace period) | A short reuse grace window, weighed against reuse detection |
| D-12 | Low | Manual payment references use 6 hex characters and can collide after a few thousand bookings | Longer references for new bookings |
| D-13 | Low | A client can select any approved therapist, not only the ones matching offered | Whether selection must come from the match list |
| D-14 | Low | An admin refund that moves money but then fails to update the booking answers 4xx, so no audit row is written | Audit on side effects, not only on 2xx |

## Checked and sound

JWT algorithm pinning, `typ` checks and separate secrets; argon2id passwords and timing-safe sign-in; reset and verification tokens (hashed, single use, expiring); refresh rotation with reuse detection; backup codes (hashed, single use); CORS (one exact origin); cookies (HttpOnly, Secure from the base URL, SameSite=Lax); no client-controlled price, currency, or amount anywhere in a charge; webhook signatures on the raw body and idempotency; gift-code entropy, rate limits, and single redemption; cron secret compared in constant time; calendar OAuth state; no SSRF (every outbound URL is fixed); AES-256-GCM with random nonces; no secret in any API response; every admin route permission-gated and audited; parameterised SQL throughout; booking and group locks against double booking; no IDOR on any non-admin route; no XSS sink or open redirect in the web app.
