import { btn, callout, code, h, note, p } from "../blocks";
import { formatNumber } from "../format";
import type { EmailContent, Locale } from "../types";

/**
 * Account and security mail.
 *
 * These are the only templates a signed-out person can receive, so they carry
 * no account detail beyond the address they were sent to — a verification or
 * reset link in the wrong inbox must not also disclose who the account
 * belongs to or that they are in therapy.
 */

/* ── Verify a new email address ─────────────────────────────────────────── */

export function verifyEmail({
  locale,
  url,
  expiresMinutes,
}: {
  locale: Locale;
  url: string;
  expiresMinutes: number;
}): EmailContent {
  const n = formatNumber(expiresMinutes, locale);
  return locale === "fa"
    ? {
        subject: "ایمیل خود را تأیید کنید",
        preheader: "یک مرحله تا فعال‌سازی حساب روناس.",
        blocks: [
          h("یک مرحله تا شروع"),
          p("برای اینکه مطمئن شویم این نشانی متعلق به شماست، ایمیل خود را تأیید کنید. تا پیش از آن، حساب شما محدود می‌ماند."),
          btn("تأیید ایمیل", url),
          note(`این پیوند تا ${n} دقیقه معتبر است. اگر شما در روناس ثبت‌نام نکرده‌اید، این پیام را نادیده بگیرید.`),
        ],
      }
    : {
        subject: "Verify your email address",
        preheader: "One step left to activate your RONAS account.",
        blocks: [
          h("One step to get started"),
          p("Confirm this address belongs to you so we can activate your account. Until then, access stays limited."),
          btn("Verify email", url),
          note(`This link works for ${n} minutes. If you didn't sign up for RONAS, you can ignore this message.`),
        ],
      };
}

/* ── Password reset ─────────────────────────────────────────────────────── */

export function passwordReset({
  locale,
  url,
  expiresMinutes,
}: {
  locale: Locale;
  url: string;
  expiresMinutes: number;
}): EmailContent {
  const n = formatNumber(expiresMinutes, locale);
  return locale === "fa"
    ? {
        subject: "بازنشانی گذرواژه",
        preheader: "پیوند بازنشانی گذرواژه شما.",
        blocks: [
          h("گذرواژه تازه"),
          p("درخواست بازنشانی گذرواژه برای این نشانی ثبت شد. برای انتخاب گذرواژه‌ی تازه روی دکمه‌ی زیر بزنید."),
          btn("انتخاب گذرواژه تازه", url),
          note(`این پیوند تا ${n} دقیقه و تنها یک بار کار می‌کند.`),
          callout("اگر این درخواست از سوی شما نبوده، کاری لازم نیست؛ گذرواژه‌ی فعلی بدون تغییر می‌ماند.", "warn"),
        ],
      }
    : {
        subject: "Reset your password",
        preheader: "Your password reset link.",
        blocks: [
          h("Set a new password"),
          p("We received a request to reset the password for this address. Choose a new one using the button below."),
          btn("Choose a new password", url),
          note(`This link works for ${n} minutes and can only be used once.`),
          callout("If you didn't ask for this, no action is needed — your current password stays unchanged.", "warn"),
        ],
      };
}

/* ── Password changed ───────────────────────────────────────────────────── */

export function passwordChanged({
  locale,
  whenLabel,
  supportUrl,
}: {
  locale: Locale;
  whenLabel: string;
  supportUrl: string;
}): EmailContent {
  return locale === "fa"
    ? {
        subject: "گذرواژه شما تغییر کرد",
        preheader: "تأیید تغییر گذرواژه حساب.",
        blocks: [
          h("گذرواژه شما تغییر کرد"),
          p(`گذرواژه‌ی حساب شما در ${whenLabel} تغییر کرد. اگر خودتان این کار را کرده‌اید، همه‌چیز مرتب است.`),
          callout("اگر این تغییر کار شما نبوده، همین حالا با ما تماس بگیرید — حساب شما ممکن است در دسترس دیگری باشد.", "urgent"),
          btn("تماس با پشتیبانی", supportUrl, "quiet"),
        ],
      }
    : {
        subject: "Your password was changed",
        preheader: "Confirmation of a password change on your account.",
        blocks: [
          h("Your password was changed"),
          p(`The password on your account was changed on ${whenLabel}. If that was you, there's nothing to do.`),
          callout("If it wasn't you, contact us straight away — someone else may have access to your account.", "urgent"),
          btn("Contact support", supportUrl, "quiet"),
        ],
      };
}

/* ── Sign-in from a new device ──────────────────────────────────────────── */

export function newDeviceSignIn({
  locale,
  whenLabel,
  device,
  secureUrl,
}: {
  locale: Locale;
  whenLabel: string;
  /** e.g. "Chrome on macOS" — never an IP address or geolocated place. */
  device: string;
  secureUrl: string;
}): EmailContent {
  return locale === "fa"
    ? {
        subject: "ورود تازه به حساب شما",
        preheader: "ورودی از دستگاهی که نمی‌شناسیم ثبت شد.",
        blocks: [
          h("ورود از یک دستگاه تازه"),
          p(`در ${whenLabel} از ${device} به حساب شما وارد شدند. اگر خودتان بوده‌اید، این پیام را نادیده بگیرید.`),
          callout("اگر شما نبوده‌اید، گذرواژه را تغییر دهید و ورود دومرحله‌ای را روشن کنید.", "warn"),
          btn("بررسی امنیت حساب", secureUrl),
        ],
      }
    : {
        subject: "New sign-in to your account",
        preheader: "We noticed a sign-in from a device we don't recognise.",
        blocks: [
          h("A new device signed in"),
          p(`Your account was accessed from ${device} on ${whenLabel}. If that was you, you can ignore this message.`),
          callout("If it wasn't you, change your password and turn on two-factor authentication.", "warn"),
          btn("Review account security", secureUrl),
        ],
      };
}

/* ── Two-factor turned on (mandatory for therapists) ────────────────────── */

export function twoFactorEnabled({
  locale,
  recoveryCode,
  securityUrl,
}: {
  locale: Locale;
  /** A single display copy of one recovery code. Never send the full set. */
  recoveryCode: string;
  securityUrl: string;
}): EmailContent {
  return locale === "fa"
    ? {
        subject: "ورود دومرحله‌ای فعال شد",
        preheader: "کد بازیابی خود را جایی امن نگه دارید.",
        blocks: [
          h("ورود دومرحله‌ای فعال شد"),
          p("از این پس برای ورود، افزون بر گذرواژه به کد یک‌بارمصرف اپلیکیشن احرازهویت نیاز دارید."),
          code(recoveryCode, "اگر به گوشی خود دسترسی نداشتید، با این کد بازیابی می‌توانید وارد شوید:"),
          callout("این کد تنها یک بار کار می‌کند و دوباره نمایش داده نمی‌شود. آن را جایی امن — نه در همین صندوق ایمیل — نگه دارید.", "warn"),
          btn("مدیریت تنظیمات امنیتی", securityUrl, "quiet"),
        ],
      }
    : {
        subject: "Two-factor authentication is on",
        preheader: "Save your recovery code somewhere safe.",
        blocks: [
          h("Two-factor authentication is on"),
          p("From now on, signing in needs a one-time code from your authenticator app as well as your password."),
          code(recoveryCode, "If you ever lose access to your phone, this recovery code will get you in:"),
          callout("It works once and won't be shown again. Store it somewhere safe — not in this inbox.", "warn"),
          btn("Manage security settings", securityUrl, "quiet"),
        ],
      };
}
