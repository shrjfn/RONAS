/**
 * Content model for transactional email.
 *
 * Templates never emit HTML directly. They return an ordered list of blocks,
 * and `render.ts` turns the same list into both the HTML and the plain-text
 * part — so the two can never drift apart, and a template author cannot
 * accidentally ship markup that breaks in Outlook.
 */

export type Locale = "fa" | "en";

export type Block =
  | { kind: "heading"; text: string }
  | { kind: "text"; text: string }
  | { kind: "button"; label: string; href: string; variant?: "primary" | "quiet" }
  | { kind: "details"; rows: { label: string; value: string }[] }
  | { kind: "callout"; text: string; tone?: "info" | "warn" | "urgent" }
  | { kind: "code"; value: string; caption?: string }
  | { kind: "divider" }
  | { kind: "note"; text: string };

export type EmailContent = {
  /** Subject line. Visible in shared inboxes — keep it free of health context. */
  subject: string;
  /** Inbox preview text. Same rule as the subject. */
  preheader: string;
  blocks: Block[];
};

export type RenderedEmail = {
  subject: string;
  html: string;
  text: string;
};
