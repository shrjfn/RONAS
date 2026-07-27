import { NextResponse } from "next/server";
import { renderEmail, templateNames, type TemplateName } from "@/lib/email";
import { previewProps } from "@/lib/email/previews";
import type { Locale } from "@/lib/email/types";

/**
 * Template gallery for development: `/api/dev/emails`.
 *
 * Every template rendered with fixture data in both locales, so RTL mirroring
 * and Persian digits can be checked without triggering a real send. Disabled
 * outside development — the fixture copy is not something to expose publicly.
 */

const LOCALES: Locale[] = ["en", "fa"];

/**
 * Templates build absolute URLs from `BETTER_AUTH_URL`, which is what a real
 * send needs. In development that rarely matches the port `next dev` actually
 * picked, so the wordmark and every link would point at whatever else is
 * listening there. Previews are re-pointed at the origin they were requested
 * from, which is by definition this server.
 */
function localise(html: string, req: Request) {
  const configured = process.env.BETTER_AUTH_URL ?? "http://localhost:3000";
  const here = new URL(req.url).origin;
  return configured === here ? html : html.replaceAll(configured, here);
}

function isTemplate(value: string | null): value is TemplateName {
  return !!value && (templateNames as string[]).includes(value);
}

function index() {
  const rows = templateNames
    .map(
      (name) => `<tr>
        <td>${name}</td>
        ${LOCALES.map(
          (l) =>
            `<td><a href="?t=${name}&l=${l}">html</a> · <a href="?t=${name}&l=${l}&format=text">text</a></td>`
        ).join("")}
      </tr>`
    )
    .join("");

  return `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>RONAS email templates</title>
  <style>
    body{font:14px/1.6 -apple-system,Segoe UI,Roboto,sans-serif;background:#fafaf8;color:#203621;padding:40px;}
    h1{font:600 20px/1.3 Georgia,serif;margin:0 0 4px;}
    p{color:#6b816b;margin:0 0 24px;}
    table{border-collapse:collapse;background:#fff;border:1px solid #e4ede4;border-radius:8px;overflow:hidden;}
    th,td{padding:9px 16px;text-align:left;border-bottom:1px solid #f1f6f1;}
    th{font-size:11px;letter-spacing:.08em;text-transform:uppercase;color:#8b9d8b;}
    tr:last-child td{border-bottom:0;}
    a{color:#578257;}
  </style></head><body>
  <h1>Email templates</h1>
  <p>${templateNames.length} templates × ${LOCALES.length} locales, rendered with fixture data.</p>
  <table><tr><th>Template</th>${LOCALES.map((l) => `<th>${l}</th>`).join("")}</tr>${rows}</table>
  </body></html>`;
}

export function GET(req: Request) {
  if (process.env.NODE_ENV === "production") {
    return NextResponse.json({ error: "not found" }, { status: 404 });
  }

  const params = new URL(req.url).searchParams;
  const name = params.get("t");
  if (!name) {
    return new NextResponse(index(), { headers: { "content-type": "text/html; charset=utf-8" } });
  }
  if (!isTemplate(name)) {
    return NextResponse.json({ error: "unknown template", known: templateNames }, { status: 404 });
  }

  const locale: Locale = params.get("l") === "fa" ? "fa" : "en";
  const props = previewProps(locale)[name];
  const email = renderEmail(name, props);

  if (params.get("format") === "text") {
    return new NextResponse(localise(`${email.subject}\n\n${email.text}`, req), {
      headers: { "content-type": "text/plain; charset=utf-8" },
    });
  }
  return new NextResponse(localise(email.html, req), {
    headers: { "content-type": "text/html; charset=utf-8" },
  });
}
