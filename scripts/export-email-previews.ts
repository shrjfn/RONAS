import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { renderEmail, templateNames, type TemplateName } from "../src/lib/email";
import { previewProps } from "../src/lib/email/previews";
import type { Locale } from "../src/lib/email/types";

/**
 * Renders every email template with fixture data into static HTML files under
 * `public/docs/emails/`, so the whole set can be reviewed (and shared) without
 * a dev server: `pnpm email:export`, then open `public/docs/emails/index.html`.
 * Living under `public/` also makes the gallery reachable from the running app
 * at `/docs/emails/index.html` (linked from the admin panel).
 *
 * The generated files mirror the dev gallery at `/api/dev/emails`. Logo images
 * are re-pointed at `public/email/` relatively so they render straight from
 * the repo; app links keep the configured origin — they are not the point of
 * a visual preview.
 */

const LOCALES: Locale[] = ["en", "fa"];

const GROUPS: { title: string; names: TemplateName[] }[] = [
  {
    title: "Account & security",
    names: ["verify-email", "password-reset", "password-changed", "new-device-sign-in", "two-factor-enabled"],
  },
  { title: "Onboarding", names: ["welcome", "matches-ready", "intake-abandoned"] },
  {
    title: "Sessions — client",
    names: ["booking-confirmed", "booking-cancelled", "booking-rescheduled", "session-reminder", "session-no-show"],
  },
  {
    title: "Billing",
    names: ["payment-receipt", "payment-failed", "subscription-renewing", "subscription-cancelled", "payout-sent"],
  },
  { title: "Messaging", names: ["new-message"] },
  {
    title: "Therapist operations",
    names: ["booking-new-therapist", "application-approved", "application-rejected", "licence-expiring"],
  },
  { title: "Groups", names: ["group-enrolled", "group-session-starting", "group-waitlist-open"] },
];

const root = fileURLToPath(new URL("..", import.meta.url));
const outDir = join(root, "public", "docs", "emails");
mkdirSync(outDir, { recursive: true });

const origin = process.env.BETTER_AUTH_URL ?? "http://localhost:3000";
/**
 * Logos must render both from the repo checkout (no server) and when served at
 * `/docs/emails/`; from either place `../../email/` resolves to the logo dir.
 */
const toStatic = (html: string) => html.replaceAll(`${origin}/email/`, "../../email/");

function renderOne<N extends TemplateName>(name: N, locale: Locale) {
  return renderEmail(name, previewProps(locale)[name]);
}

const subjects: Record<string, Record<Locale, string>> = {};

for (const name of templateNames) {
  subjects[name] = { en: "", fa: "" };
  for (const locale of LOCALES) {
    const email = renderOne(name, locale);
    subjects[name][locale] = email.subject;
    writeFileSync(join(outDir, `${name}.${locale}.html`), toStatic(email.html));
    writeFileSync(join(outDir, `${name}.${locale}.txt`), `${email.subject}\n\n${email.text}`);
  }
}

const esc = (s: string) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/"/g, "&quot;");

const sidebar = GROUPS.map(
  (group) => `
      <div class="group">
        <div class="group-title">${esc(group.title)}</div>
        ${group.names
          .map((name) => `<button class="tpl" data-name="${esc(name)}" type="button">${esc(name)}</button>`)
          .join("\n        ")}
      </div>`
).join("");

const index = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>RONAS — Email templates</title>
<style>
  :root {
    color-scheme: light dark;
    --canvas: #fafaf8; --surface: #ffffff; --ink: #203621; --mist: #6b816b;
    --line: #e4ede4; --brand: #6b9b6b; --brand-deep: #578257; --brand-wash: #f3f7f3;
  }
  @media (prefers-color-scheme: dark) {
    :root {
      --canvas: #111d12; --surface: #172618; --ink: #e8efe7; --mist: #9db09c;
      --line: #253a26; --brand: #8dbb8d; --brand-deep: #a8cfa8; --brand-wash: #182a19;
    }
  }
  * { box-sizing: border-box; }
  body {
    margin: 0; height: 100vh; display: flex; flex-direction: column;
    background: var(--canvas); color: var(--ink);
    font: 14px/1.5 ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
  }
  header {
    display: flex; align-items: center; gap: 16px; flex-wrap: wrap;
    padding: 14px 20px; border-bottom: 1px solid var(--line); background: var(--surface);
  }
  h1 { font: 600 16px/1.2 "Iowan Old Style", Palatino, Georgia, serif; margin: 0; }
  .subject { color: var(--mist); font-size: 13px; flex: 1; min-width: 200px; }
  .toggle { display: flex; border: 1px solid var(--line); border-radius: 8px; overflow: hidden; }
  .toggle button {
    border: 0; background: transparent; color: var(--mist); font: inherit;
    padding: 5px 14px; cursor: pointer;
  }
  .toggle button.active { background: var(--brand); color: #fff; }
  .open-link { font-size: 12.5px; color: var(--brand-deep); }
  main { flex: 1; display: flex; min-height: 0; }
  nav {
    width: 250px; flex: none; overflow-y: auto; padding: 14px 10px 24px;
    border-inline-end: 1px solid var(--line);
  }
  .group-title {
    font-size: 10px; font-weight: 700; letter-spacing: 0.13em; text-transform: uppercase;
    color: var(--mist); padding: 14px 10px 5px;
  }
  .tpl {
    display: block; width: 100%; text-align: start; border: 0; background: transparent;
    color: var(--ink); font: 13px/1.4 ui-monospace, Menlo, Consolas, monospace;
    padding: 5px 10px; border-radius: 6px; cursor: pointer;
  }
  .tpl:hover { background: var(--brand-wash); }
  .tpl.active { background: var(--brand); color: #fff; }
  iframe { flex: 1; border: 0; background: var(--canvas); }
</style>
</head>
<body>
  <header>
    <h1>RONAS emails</h1>
    <span class="subject" id="subject"></span>
    <a class="open-link" id="text-link" href="#" target="_blank">plain text</a>
    <a class="open-link" id="open-link" href="#" target="_blank">open standalone</a>
    <div class="toggle" role="group" aria-label="Locale">
      <button type="button" id="btn-en" class="active">EN</button>
      <button type="button" id="btn-fa">FA</button>
    </div>
  </header>
  <main>
    <nav aria-label="Templates">${sidebar}
    </nav>
    <iframe id="preview" title="Email preview"></iframe>
  </main>
  <script>
    var SUBJECTS = ${JSON.stringify(subjects)};
    var current = "${templateNames[0]}";
    var locale = "en";
    var frame = document.getElementById("preview");
    function show() {
      frame.src = current + "." + locale + ".html";
      document.getElementById("subject").textContent = SUBJECTS[current][locale];
      document.getElementById("open-link").href = current + "." + locale + ".html";
      document.getElementById("text-link").href = current + "." + locale + ".txt";
      document.querySelectorAll(".tpl").forEach(function (b) {
        b.classList.toggle("active", b.dataset.name === current);
      });
      document.getElementById("btn-en").classList.toggle("active", locale === "en");
      document.getElementById("btn-fa").classList.toggle("active", locale === "fa");
    }
    document.querySelectorAll(".tpl").forEach(function (b) {
      b.addEventListener("click", function () { current = b.dataset.name; show(); });
    });
    document.getElementById("btn-en").addEventListener("click", function () { locale = "en"; show(); });
    document.getElementById("btn-fa").addEventListener("click", function () { locale = "fa"; show(); });
    show();
  </script>
</body>
</html>
`;

writeFileSync(join(outDir, "index.html"), index);

console.log(
  `Exported ${templateNames.length} templates × ${LOCALES.length} locales to public/docs/emails/ (${
    templateNames.length * LOCALES.length * 2 + 1
  } files).`
);
