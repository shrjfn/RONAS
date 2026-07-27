import { btn, callout, details, divider, h, note, p } from "../blocks";
import type { EmailContent, Locale } from "../types";

/**
 * Group session mail.
 *
 * `groupTitle` is optional and defaults to omitted on purpose: a title like
 * "Grief circle" in a subject line discloses the reader's situation to anyone
 * glancing at their inbox. Pass it only where the product has decided that
 * telling two concurrent groups apart is worth that trade.
 */

/* ── Enrolled in a group ────────────────────────────────────────────────── */

export function groupEnrolled({
  locale,
  startsWhenLabel,
  cadenceLabel,
  groupTitle,
  groupUrl,
}: {
  locale: Locale;
  startsWhenLabel: string;
  /** e.g. "Weekly, 6 sessions" — schedule shape, not subject matter. */
  cadenceLabel: string;
  groupTitle?: string;
  groupUrl: string;
}): EmailContent {
  const fa = locale === "fa";
  const rows = fa
    ? [
        ...(groupTitle ? [{ label: "گروه", value: groupTitle }] : []),
        { label: "نخستین نشست", value: startsWhenLabel },
        { label: "دوره", value: cadenceLabel },
      ]
    : [
        ...(groupTitle ? [{ label: "Group", value: groupTitle }] : []),
        { label: "First session", value: startsWhenLabel },
        { label: "Schedule", value: cadenceLabel },
      ];

  return fa
    ? {
        subject: "جای شما در گروه رزرو شد",
        preheader: `نخستین نشست: ${startsWhenLabel}`,
        blocks: [
          h("جای شما رزرو شد"),
          details(rows),
          p("زمان‌ها به وقت محلی خودتان نوشته شده‌اند. پیش از هر نشست یادآوری می‌فرستیم."),
          btn("صفحه‌ی گروه", groupUrl),
          divider(),
          note("در گروه، نام دیگر شرکت‌کنندگان تنها در همان اتاق دیده می‌شود و بیرون از روناس جایی ثبت نمی‌شود."),
        ],
      }
    : {
        subject: "Your place in the group is booked",
        preheader: `First session: ${startsWhenLabel}`,
        blocks: [
          h("Your place is booked"),
          details(rows),
          p("Times are shown in your own timezone. We'll remind you before each session."),
          btn("Group page", groupUrl),
          divider(),
          note("Inside a group, other participants' names are visible only in the room itself and are never recorded outside RONAS."),
        ],
      };
}

/* ── Group session starting ─────────────────────────────────────────────── */

export function groupSessionStarting({
  locale,
  whenLabel,
  groupTitle,
  joinUrl,
}: {
  locale: Locale;
  whenLabel: string;
  groupTitle?: string;
  joinUrl: string;
}): EmailContent {
  const fa = locale === "fa";
  const which = groupTitle ? (fa ? `گروه ${groupTitle}` : `your ${groupTitle} group`) : fa ? "گروه شما" : "your group";

  return fa
    ? {
        subject: "نشست گروه تا کمی دیگر",
        preheader: `زمان نشست: ${whenLabel}`,
        blocks: [
          h("نشست گروه تا کمی دیگر"),
          p(`${which} در ${whenLabel} آغاز می‌شود.`),
          btn("ورود به نشست", joinUrl),
          note("اگر نتوانستید بیایید، اشکالی ندارد؛ خلاصه‌ای از نشست در صفحه‌ی گروه می‌ماند."),
        ],
      }
    : {
        subject: "Your group session starts soon",
        preheader: `Session time: ${whenLabel}`,
        blocks: [
          h("Your group session starts soon"),
          p(`${which} starts at ${whenLabel}.`),
          btn("Join session", joinUrl),
          note("If you can't make it, that's alright — a summary stays on the group page."),
        ],
      };
}

/* ── A waitlisted place opened up ───────────────────────────────────────── */

export function groupWaitlistOpen({
  locale,
  claimByLabel,
  startsWhenLabel,
  groupTitle,
  claimUrl,
}: {
  locale: Locale;
  claimByLabel: string;
  startsWhenLabel: string;
  groupTitle?: string;
  claimUrl: string;
}): EmailContent {
  const fa = locale === "fa";
  const rows = fa
    ? [
        ...(groupTitle ? [{ label: "گروه", value: groupTitle }] : []),
        { label: "نخستین نشست", value: startsWhenLabel },
      ]
    : [
        ...(groupTitle ? [{ label: "Group", value: groupTitle }] : []),
        { label: "First session", value: startsWhenLabel },
      ];

  return fa
    ? {
        subject: "جایی در گروه آزاد شد",
        preheader: `تا ${claimByLabel} فرصت دارید جای خود را بگیرید.`,
        blocks: [
          h("جایی برای شما باز شد"),
          p("شما در فهرست انتظار بودید و اکنون جایی آزاد شده است."),
          details(rows),
          callout(`این جا تا ${claimByLabel} برای شما نگه داشته می‌شود و پس از آن به نفر بعدی می‌رسد.`, "warn"),
          btn("گرفتن جای خود", claimUrl),
        ],
      }
    : {
        subject: "A place has opened up",
        preheader: `You have until ${claimByLabel} to take it.`,
        blocks: [
          h("A place has opened up"),
          p("You were on the waiting list, and a spot is now free."),
          details(rows),
          callout(`We'll hold it for you until ${claimByLabel}, then it passes to the next person.`, "warn"),
          btn("Take your place", claimUrl),
        ],
      };
}
