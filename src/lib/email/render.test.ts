import { describe, expect, it } from "vitest";
import { renderEmail, templateNames } from "./index";
import { previewProps } from "./previews";
import type { Locale } from "./types";

const LOCALES: Locale[] = ["en", "fa"];

describe("email templates", () => {
  for (const locale of LOCALES) {
    const fixtures = previewProps(locale);

    for (const name of templateNames) {
      describe(`${name} (${locale})`, () => {
        const email = renderEmail(name, fixtures[name] as never);

        it("has a subject, HTML part and text part", () => {
          expect(email.subject.trim().length).toBeGreaterThan(0);
          expect(email.html).toContain("<!doctype html>");
          expect(email.text.trim().length).toBeGreaterThan(0);
        });

        it("sets the document direction from the locale", () => {
          expect(email.html).toContain(`<html lang="${locale}" dir="${locale === "fa" ? "rtl" : "ltr"}">`);
        });

        it("carries inbox preview text", () => {
          expect(email.html).toMatch(/mso-hide:all;">[^<]+</);
        });

        it("closes every style attribute it opens", () => {
          // A double quote inside a font stack ends the attribute early and
          // silently drops every declaration after it — the kind of break that
          // only shows up once a message is already in someone's inbox.
          for (const attr of email.html.matchAll(/style="([^"]*)"/g)) {
            expect(attr[1].trim()).toMatch(/^(\s*[a-zA-Z-]+\s*:[^;]*;)+$/);
          }
        });

        it("uses no CSS logical properties, which email clients ignore", () => {
          expect(email.html).not.toMatch(/margin-inline|padding-inline|inset-inline/);
        });

        it("links absolutely — a relative href is dead in an inbox", () => {
          for (const href of email.html.matchAll(/href="([^"]+)"/g)) {
            expect(href[1]).toMatch(/^https?:\/\//);
          }
        });

        it("puts every content link in the plain-text part too", () => {
          // The masthead and footer links are chrome, and their text-part
          // equivalents are the words themselves, not bare URLs.
          const chrome = [`/${locale}`, "/dashboard/settings"];
          const contentLinks = [...email.html.matchAll(/href="([^"]+)"/g)]
            .map((m) => m[1])
            .filter((url) => !chrome.some((suffix) => url.endsWith(suffix)));
          for (const url of new Set(contentLinks)) {
            expect(email.text).toContain(url);
          }
        });

        it("gives the wordmark alt text and fixed dimensions", () => {
          const img = email.html.match(/<img[^>]+logo-[a-z]{2}-(sage|white)\.png[^>]*>/g);
          expect(img).toHaveLength(2); // masthead and footer band
          for (const tag of img ?? []) {
            expect(tag).toMatch(/alt="[^"]+"/);
            expect(tag).toMatch(/width="\d+" height="\d+"/);
          }
        });
      });
    }
  }
});
