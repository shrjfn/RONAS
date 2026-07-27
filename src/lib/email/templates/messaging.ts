import { btn, divider, h, note, p } from "../blocks";
import type { EmailContent, Locale } from "../types";

/**
 * Message notifications.
 *
 * The message body is never included, not even a preview — thread content is
 * encrypted at rest and reading it requires an audit-logged access, which an
 * email would quietly route around. The notification says only that something
 * is waiting.
 */

export function newMessage({
  locale,
  from,
  messagesUrl,
}: {
  locale: Locale;
  /** Role, not a name: "your care team" / "a client". */
  from: "care-team" | "client";
  messagesUrl: string;
}): EmailContent {
  const fa = locale === "fa";
  const sender = fa
    ? from === "care-team"
      ? "تیم درمان شما"
      : "یکی از مراجعان"
    : from === "care-team"
      ? "your care team"
      : "a client";

  return fa
    ? {
        subject: "پیام تازه‌ای در روناس دارید",
        preheader: "برای خواندن پیام وارد حساب خود شوید.",
        blocks: [
          h("پیام تازه‌ای دارید"),
          p(`${sender} برای شما پیام گذاشته است. متن پیام‌ها رمزنگاری‌شده‌اند و تنها درون روناس خوانده می‌شوند — در ایمیل چیزی از آن نمی‌آید.`),
          btn("خواندن پیام", messagesUrl),
          divider(),
          note("پیام‌ها برای همراهی میان جلسه‌ها هستند، نه برای وضعیت‌های فوری. اگر جانتان یا جان کسی در خطر است، با اورژانس محلی تماس بگیرید."),
        ],
      }
    : {
        subject: "You have a new message on RONAS",
        preheader: "Sign in to read it.",
        blocks: [
          h("You have a new message"),
          p(`${sender} has left you a message. Messages are encrypted and only readable inside RONAS — none of the content travels by email.`),
          btn("Read message", messagesUrl),
          divider(),
          note("Messages are for support between sessions, not emergencies. If you or someone else is in danger, contact your local emergency number."),
        ],
      };
}
