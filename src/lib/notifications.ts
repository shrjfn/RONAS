import "server-only";
import { renderEmail, type TemplateName, type TemplateProps } from "./email";

/**
 * Transactional email (Resend) and SMS (Twilio) via their REST APIs.
 * Both are optional in dev: without keys the senders are no-ops returning
 * false. Message bodies must never contain health context — times and a
 * link only (see CLAUDE.md privacy rules).
 */

export async function sendEmail(opts: {
  to: string;
  subject: string;
  text: string;
  /** Optional HTML part; the text part is always sent as the fallback. */
  html?: string;
}): Promise<boolean> {
  const key = process.env.RESEND_API_KEY;
  const from = process.env.RESEND_FROM ?? "RONAS <no-reply@ronas.com>";
  if (!key) return false;
  const res = await fetch("https://api.resend.com/emails", {
    method: "POST",
    headers: { Authorization: `Bearer ${key}`, "Content-Type": "application/json" },
    body: JSON.stringify({
      from,
      to: [opts.to],
      subject: opts.subject,
      text: opts.text,
      ...(opts.html ? { html: opts.html } : {}),
    }),
  });
  return res.ok;
}

/**
 * Preferred way to send: the template registry owns the subject and both
 * body parts, so no caller has to hand-assemble a message.
 */
export async function sendTemplateEmail<N extends TemplateName>(
  to: string,
  name: N,
  props: TemplateProps<N>
): Promise<boolean> {
  const { subject, html, text } = renderEmail(name, props);
  return sendEmail({ to, subject, text, html });
}

export async function sendSms(opts: { to: string; body: string }): Promise<boolean> {
  const sid = process.env.TWILIO_ACCOUNT_SID;
  const token = process.env.TWILIO_AUTH_TOKEN;
  const from = process.env.TWILIO_FROM_NUMBER;
  if (!sid || !token || !from) return false;
  const res = await fetch(`https://api.twilio.com/2010-04-01/Accounts/${sid}/Messages.json`, {
    method: "POST",
    headers: {
      Authorization: `Basic ${Buffer.from(`${sid}:${token}`).toString("base64")}`,
      "Content-Type": "application/x-www-form-urlencoded",
    },
    body: new URLSearchParams({ To: opts.to, From: from, Body: opts.body }),
  });
  return res.ok;
}
