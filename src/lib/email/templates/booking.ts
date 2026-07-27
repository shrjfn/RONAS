import { btn, callout, details, divider, h, note, p } from "../blocks";
import type { EmailContent, Locale } from "../types";

/**
 * Session lifecycle mail, client-facing.
 *
 * Deliberately anonymous: no therapist name, no session type, no note from the
 * intake. A booking email proves only that the reader has an appointment at a
 * given time — everything identifying sits behind the link, past auth. All
 * `*Label` props arrive pre-formatted in the recipient's own timezone and
 * locale (see `format.ts`); templates never touch a raw Date.
 */

/* ── Booking confirmed ──────────────────────────────────────────────────── */

export function bookingConfirmed({
  locale,
  whenLabel,
  durationLabel,
  sessionUrl,
  calendarUrl,
}: {
  locale: Locale;
  whenLabel: string;
  durationLabel: string;
  sessionUrl: string;
  /** ICS download, so the time lands in the reader's own calendar. */
  calendarUrl?: string;
}): EmailContent {
  const fa = locale === "fa";
  const blocks = fa
    ? [
        h("جلسه شما ثبت شد"),
        p("زمان زیر به وقت محلی خودتان نوشته شده است."),
        details([
          { label: "زمان", value: whenLabel },
          { label: "مدت", value: durationLabel },
        ]),
        p("چند دقیقه پیش از شروع، از همین پیوند وارد اتاق جلسه می‌شوید. به نصب هیچ برنامه‌ای نیاز نیست."),
        btn("صفحه‌ی جلسه", sessionUrl),
      ]
    : [
        h("Your session is booked"),
        p("The time below is shown in your own timezone."),
        details([
          { label: "When", value: whenLabel },
          { label: "Length", value: durationLabel },
        ]),
        p("Join from the same link a few minutes before it starts. There's nothing to install."),
        btn("View session", sessionUrl),
      ];

  if (calendarUrl) {
    blocks.push(btn(fa ? "افزودن به تقویم" : "Add to calendar", calendarUrl, "quiet"));
  }
  blocks.push(
    divider(),
    note(
      fa
        ? "اگر برنامه‌تان عوض شد، تا ۲۴ ساعت پیش از جلسه می‌توانید بدون هزینه لغو یا جابه‌جا کنید."
        : "Plans change — you can cancel or move the session free of charge up to 24 hours beforehand."
    )
  );

  return fa
    ? { subject: "جلسه شما ثبت شد", preheader: `زمان جلسه: ${whenLabel}`, blocks }
    : { subject: "Your session is booked", preheader: `Session time: ${whenLabel}`, blocks };
}

/* ── Booking cancelled ──────────────────────────────────────────────────── */

export function bookingCancelled({
  locale,
  whenLabel,
  by,
  refundNote,
  rebookUrl,
}: {
  locale: Locale;
  whenLabel: string;
  /** `you` — the recipient cancelled; `them` — the other party did. */
  by: "you" | "them";
  /** Pre-formatted refund or credit outcome, if the policy produced one. */
  refundNote?: string;
  rebookUrl: string;
}): EmailContent {
  const fa = locale === "fa";
  const blocks = fa
    ? [
        h("جلسه لغو شد"),
        p(
          by === "you"
            ? `جلسه‌ی ${whenLabel} به درخواست شما لغو شد و از تقویم هر دو طرف برداشته شد.`
            : `جلسه‌ی ${whenLabel} از سوی درمانگر لغو شد. بابت این تغییر متأسفیم.`
        ),
      ]
    : [
        h("Session cancelled"),
        p(
          by === "you"
            ? `Your session on ${whenLabel} has been cancelled and removed from both calendars.`
            : `Your session on ${whenLabel} was cancelled by your therapist. We're sorry for the change.`
        ),
      ];

  if (refundNote) blocks.push(callout(refundNote, "info"));
  blocks.push(
    p(
      fa
        ? "هر وقت خواستید می‌توانید زمان تازه‌ای بردارید — پرونده و پیام‌های شما سر جای خودشان هستند."
        : "You can book another time whenever you're ready — your history and messages stay exactly where they are."
    ),
    btn(fa ? "رزرو زمان تازه" : "Book another time", rebookUrl)
  );

  return fa
    ? { subject: "جلسه شما لغو شد", preheader: `جلسه‌ی ${whenLabel} دیگر برگزار نمی‌شود.`, blocks }
    : { subject: "Your session was cancelled", preheader: `The ${whenLabel} session is no longer going ahead.`, blocks };
}

/* ── Booking moved ──────────────────────────────────────────────────────── */

export function bookingRescheduled({
  locale,
  previousWhenLabel,
  whenLabel,
  sessionUrl,
  calendarUrl,
}: {
  locale: Locale;
  previousWhenLabel: string;
  whenLabel: string;
  sessionUrl: string;
  calendarUrl?: string;
}): EmailContent {
  const fa = locale === "fa";
  const blocks = fa
    ? [
        h("زمان جلسه جابه‌جا شد"),
        details([
          { label: "زمان تازه", value: whenLabel },
          { label: "زمان پیشین", value: previousWhenLabel },
        ]),
        p("اگر این زمان را در تقویم خود ذخیره کرده بودید، نسخه‌ی تازه را دوباره اضافه کنید."),
        btn("صفحه‌ی جلسه", sessionUrl),
      ]
    : [
        h("Your session has moved"),
        details([
          { label: "New time", value: whenLabel },
          { label: "Was", value: previousWhenLabel },
        ]),
        p("If you'd saved the old time to your calendar, add the new one so it doesn't sit there twice."),
        btn("View session", sessionUrl),
      ];

  if (calendarUrl) {
    blocks.push(btn(fa ? "افزودن زمان تازه به تقویم" : "Add new time to calendar", calendarUrl, "quiet"));
  }

  return fa
    ? { subject: "زمان جلسه شما تغییر کرد", preheader: `زمان تازه: ${whenLabel}`, blocks }
    : { subject: "Your session time has changed", preheader: `New time: ${whenLabel}`, blocks };
}

/* ── Reminder, 24h and 1h before ────────────────────────────────────────── */

export function sessionReminder({
  locale,
  whenLabel,
  horizon,
  sessionUrl,
}: {
  locale: Locale;
  whenLabel: string;
  horizon: "24h" | "1h";
  sessionUrl: string;
}): EmailContent {
  const soon = horizon === "1h";
  const fa = locale === "fa";

  const blocks = fa
    ? [
        h(soon ? "جلسه شما تا کمی دیگر" : "یادآوری جلسه فردا"),
        p(`جلسه‌ی شما در ${whenLabel} برگزار می‌شود.`),
        btn(soon ? "ورود به جلسه" : "صفحه‌ی جلسه", sessionUrl),
      ]
    : [
        h(soon ? "Your session starts soon" : "A reminder about tomorrow"),
        p(`Your session is at ${whenLabel}.`),
        btn(soon ? "Join session" : "View session", sessionUrl),
      ];

  return fa
    ? {
        subject: soon ? "جلسه شما تا یک ساعت دیگر" : "یادآوری جلسه روناس",
        preheader: `زمان جلسه: ${whenLabel}`,
        blocks,
      }
    : {
        subject: soon ? "Your session starts in an hour" : "RONAS session reminder",
        preheader: `Session time: ${whenLabel}`,
        blocks,
      };
}

/* ── Missed session ─────────────────────────────────────────────────────── */

export function sessionNoShow({
  locale,
  whenLabel,
  chargeNote,
  rebookUrl,
}: {
  locale: Locale;
  whenLabel: string;
  /** Pre-formatted late-cancellation charge or waiver, if the policy applied. */
  chargeNote?: string;
  rebookUrl: string;
}): EmailContent {
  const fa = locale === "fa";
  const blocks = fa
    ? [
        h("جلسه‌ی دیروز برگزار نشد"),
        p(`جلسه‌ی ${whenLabel} بدون حضور شما به پایان رسید. هر دلیلی داشته، اشکالی ندارد — هر وقت آماده بودید برمی‌گردیم سر کار.`),
      ]
    : [
        h("We missed you"),
        p(`Your ${whenLabel} session finished without you. Whatever got in the way, that's alright — we can pick things up whenever you're ready.`),
      ];

  if (chargeNote) blocks.push(callout(chargeNote, "warn"));
  blocks.push(btn(fa ? "رزرو زمان تازه" : "Book another time", rebookUrl));

  return fa
    ? { subject: "جلسه‌ی شما برگزار نشد", preheader: "هر وقت خواستید زمان تازه‌ای بردارید.", blocks }
    : { subject: "You missed your session", preheader: "Book another time whenever you're ready.", blocks };
}
