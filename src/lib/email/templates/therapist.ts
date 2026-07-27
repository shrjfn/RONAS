import { btn, callout, details, divider, h, note, p } from "../blocks";
import { formatNumber } from "../format";
import type { EmailContent, Locale } from "../types";

/**
 * Therapist-facing operational mail.
 *
 * A client is never named or numbered here. An email saying "X booked a
 * session with you" identifies X as someone in therapy to anyone who sees the
 * therapist's screen; the identity stays behind the dashboard link.
 */

/* ── A client booked a slot ─────────────────────────────────────────────── */

export function bookingNewForTherapist({
  locale,
  whenLabel,
  durationLabel,
  isFirstSession,
  dashboardUrl,
}: {
  locale: Locale;
  whenLabel: string;
  durationLabel: string;
  /** Flags an intake to prepare for, without saying anything about who. */
  isFirstSession: boolean;
  dashboardUrl: string;
}): EmailContent {
  const fa = locale === "fa";
  const blocks = fa
    ? [
        h("جلسه‌ی تازه‌ای در تقویم شما"),
        details([
          { label: "زمان", value: whenLabel },
          { label: "مدت", value: durationLabel },
        ]),
      ]
    : [
        h("A new session on your calendar"),
        details([
          { label: "When", value: whenLabel },
          { label: "Length", value: durationLabel },
        ]),
      ];

  if (isFirstSession) {
    blocks.push(
      callout(
        fa ? "این نخستین جلسه‌ی این مراجع است؛ پرسش‌نامه‌ی آشنایی در داشبورد آماده است." : "This is a first session — the intake summary is waiting in your dashboard.",
        "info"
      )
    );
  }
  blocks.push(btn(fa ? "دیدن در داشبورد" : "Open dashboard", dashboardUrl));

  return fa
    ? { subject: "جلسه‌ی تازه‌ای رزرو شد", preheader: `زمان: ${whenLabel}`, blocks }
    : { subject: "New session booked", preheader: `When: ${whenLabel}`, blocks };
}

/* ── Vetting outcome: approved ──────────────────────────────────────────── */

export function applicationApproved({
  locale,
  onboardingUrl,
}: {
  locale: Locale;
  onboardingUrl: string;
}): EmailContent {
  return locale === "fa"
    ? {
        subject: "درخواست شما پذیرفته شد",
        preheader: "پروفایل و تقویم خود را کامل کنید تا مراجعان را ببینید.",
        blocks: [
          h("به روناس خوش آمدید"),
          p("بررسی مدارک و پروانه‌ی کار شما به پایان رسید و درخواستتان پذیرفته شد."),
          p("پیش از آنکه در فهرست پیشنهادها بیایید، سه کار مانده: کامل‌کردن پروفایل، تعیین ساعت‌های آزاد، و روشن‌کردن ورود دومرحله‌ای که برای همه‌ی درمانگران الزامی است."),
          btn("کامل‌کردن پروفایل", onboardingUrl),
          divider(),
          note("پروانه‌ی کار شما تعیین می‌کند در کدام کشورها به شما مراجع پیشنهاد می‌شود؛ این فیلتر پیش از هر پیشنهادی اعمال می‌شود."),
        ],
      }
    : {
        subject: "Your application is approved",
        preheader: "Set up your profile and calendar to start receiving clients.",
        blocks: [
          h("Welcome to RONAS"),
          p("We've finished checking your credentials and licence, and your application is approved."),
          p("Three things before you appear in matches: complete your profile, set your available hours, and turn on two-factor authentication — required for every therapist account."),
          btn("Complete your profile", onboardingUrl),
          divider(),
          note("Your licence determines which countries you're matched in; that filter runs before any suggestion is made."),
        ],
      };
}

/* ── Vetting outcome: not approved ──────────────────────────────────────── */

export function applicationRejected({
  locale,
  reasonLabel,
  reapplyAfterLabel,
  contactUrl,
}: {
  locale: Locale;
  /** A short published-criteria reason, e.g. "licence not verifiable". */
  reasonLabel: string;
  reapplyAfterLabel?: string;
  contactUrl: string;
}): EmailContent {
  const fa = locale === "fa";
  const blocks = fa
    ? [
        h("درباره‌ی درخواست شما"),
        p("از وقتی که برای درخواست گذاشتید سپاسگزاریم. در این مرحله نتوانستیم درخواست شما را بپذیریم."),
        details([{ label: "دلیل", value: reasonLabel }]),
      ]
    : [
        h("About your application"),
        p("Thank you for the time you put into applying. We're not able to move forward at this stage."),
        details([{ label: "Reason", value: reasonLabel }]),
      ];

  if (reapplyAfterLabel) {
    blocks.push(
      p(
        fa
          ? `اگر این مورد برطرف شد، از ${reapplyAfterLabel} می‌توانید دوباره درخواست بدهید.`
          : `If that changes, you're welcome to apply again from ${reapplyAfterLabel}.`
      )
    );
  }
  blocks.push(btn(fa ? "پرسش درباره‌ی این تصمیم" : "Ask about this decision", contactUrl, "quiet"));

  return fa
    ? { subject: "نتیجه‌ی درخواست همکاری", preheader: "درباره‌ی درخواست شما در روناس.", blocks }
    : { subject: "Your RONAS application", preheader: "An update on your application.", blocks };
}

/* ── Licence about to lapse ─────────────────────────────────────────────── */

export function licenceExpiring({
  locale,
  expiresOnLabel,
  daysLeft,
  credentialsUrl,
}: {
  locale: Locale;
  expiresOnLabel: string;
  daysLeft: number;
  credentialsUrl: string;
}): EmailContent {
  const n = formatNumber(daysLeft, locale);
  const urgent = daysLeft <= 7;
  return locale === "fa"
    ? {
        subject: "پروانه‌ی کار شما رو به انقضاست",
        preheader: `${n} روز تا انقضای پروانه.`,
        blocks: [
          h("پروانه‌ی کار شما رو به انقضاست"),
          details([
            { label: "تاریخ انقضا", value: expiresOnLabel },
            { label: "روزهای باقی‌مانده", value: n },
          ]),
          callout(
            "پس از انقضا، نام شما از فهرست پیشنهادها برداشته می‌شود و رزرو تازه‌ای انجام نمی‌گیرد. جلسه‌های ثبت‌شده دست‌نخورده می‌مانند.",
            urgent ? "urgent" : "warn"
          ),
          btn("بارگذاری پروانه‌ی تازه", credentialsUrl),
        ],
      }
    : {
        subject: "Your licence is expiring",
        preheader: `${n} days until your licence lapses.`,
        blocks: [
          h("Your licence is expiring"),
          details([
            { label: "Expires", value: expiresOnLabel },
            { label: "Days left", value: n },
          ]),
          callout(
            "Once it lapses you'll be removed from matching and won't take new bookings. Sessions already on your calendar are unaffected.",
            urgent ? "urgent" : "warn"
          ),
          btn("Upload renewed licence", credentialsUrl),
        ],
      };
}
