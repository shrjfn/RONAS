import { btn, divider, h, note, p } from "../blocks";
import { formatNumber } from "../format";
import type { EmailContent, Locale } from "../types";

/**
 * Onboarding mail.
 *
 * Nothing here may echo an intake answer back to the reader. "Three therapists
 * match what you told us" is fine; naming the concern, the modality, or the
 * language preference is not — the inbox is not a private surface.
 */

/* ── Welcome, sent once the account exists ──────────────────────────────── */

export function welcome({
  locale,
  firstName,
  startUrl,
}: {
  locale: Locale;
  firstName: string;
  startUrl: string;
}): EmailContent {
  return locale === "fa"
    ? {
        subject: "به روناس خوش آمدید",
        preheader: "حساب شما آماده است — از اینجا شروع کنید.",
        blocks: [
          h(`${firstName} عزیز، خوش آمدید`),
          p("روناس جایی است برای گفت‌وگو به زبان خودتان، با درمانگرانی که پیشینه‌ی شما را می‌شناسند و لازم نیست چیزی را برایشان ترجمه کنید."),
          p("سه گام تا نخستین جلسه: پرسش‌های کوتاه آشنایی، دیدن درمانگرهای پیشنهادی، و انتخاب زمانی که به وقت محلی خودتان مناسب است."),
          btn("ادامه‌ی ثبت‌نام", startUrl),
          divider(),
          note("هر جای این راه که سؤالی داشتید، همین ایمیل را پاسخ دهید."),
        ],
      }
    : {
        subject: "Welcome to RONAS",
        preheader: "Your account is ready — here's where to start.",
        blocks: [
          h(`Welcome, ${firstName}`),
          p("RONAS is a place to talk in your own language, with therapists who already know the context you're coming from — nothing to translate first."),
          p("Three steps to your first session: a short set of questions, a look at the therapists we suggest, and a time that works in your own timezone."),
          btn("Continue setting up", startUrl),
          divider(),
          note("If anything is unclear along the way, just reply to this email."),
        ],
      };
}

/* ── Matches are ready after intake ─────────────────────────────────────── */

export function matchesReady({
  locale,
  count,
  matchesUrl,
}: {
  locale: Locale;
  count: number;
  matchesUrl: string;
}): EmailContent {
  const n = formatNumber(count, locale);
  return locale === "fa"
    ? {
        subject: "درمانگرهای پیشنهادی شما آماده‌اند",
        preheader: "فهرست کوتاهی که با پاسخ‌های شما جور است.",
        blocks: [
          h("پیشنهادهای شما آماده است"),
          p(`بر پایه‌ی آنچه گفتید، ${n} درمانگر پیدا کردیم که پروانه‌ی کارشان در محل زندگی شما معتبر است و وقت آزاد دارند.`),
          p("پیش از رزرو می‌توانید معرفی هرکدام را بخوانید. اگر هیچ‌کدام مناسب نبود، می‌توانید پاسخ‌هایتان را ویرایش کنید و فهرست تازه بگیرید."),
          btn("دیدن درمانگرها", matchesUrl),
          note("این فهرست را برای شما نگه می‌داریم؛ عجله‌ای نیست."),
        ],
      }
    : {
        subject: "Your therapist matches are ready",
        preheader: "A short list based on what you told us.",
        blocks: [
          h("Your matches are ready"),
          p(`Based on your answers, we found ${n} therapists who are licensed where you live and have availability.`),
          p("You can read each of their introductions before booking anything. If none of them feel right, edit your answers and we'll put together a new list."),
          btn("See your matches", matchesUrl),
          note("We'll keep this list for you — there's no rush."),
        ],
      };
}

/* ── Nudge after an abandoned intake ────────────────────────────────────── */

export function intakeAbandoned({
  locale,
  resumeUrl,
}: {
  locale: Locale;
  resumeUrl: string;
}): EmailContent {
  return locale === "fa"
    ? {
        subject: "هر وقت آماده بودید، ادامه دهید",
        preheader: "پاسخ‌های نیمه‌تمام شما ذخیره شده است.",
        blocks: [
          h("از همان‌جا که ماندید"),
          p("ثبت‌نام شما نیمه‌تمام ماند. پاسخ‌هایتان ذخیره شده و هر وقت خواستید می‌توانید ادامه دهید — چند دقیقه بیشتر وقت نمی‌گیرد."),
          btn("ادامه‌ی پاسخ‌ها", resumeUrl),
          note("اگر پشیمان شده‌اید، کاری لازم نیست. این آخرین یادآوری ماست."),
        ],
      }
    : {
        subject: "Pick up whenever you're ready",
        preheader: "Your answers so far are saved.",
        blocks: [
          h("Right where you left off"),
          p("You started signing up but didn't finish. Your answers are saved, and you can carry on whenever you like — it only takes a few more minutes."),
          btn("Finish your answers", resumeUrl),
          note("If you've changed your mind, there's nothing to do. This is the only reminder we'll send."),
        ],
      };
}
