import { execFileSync } from "node:child_process";
import { existsSync } from "node:fs";
import { mkdir, mkdtemp, readFile, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";

/**
 * Rasterises the brand wordmarks into the PNGs the email templates use.
 *
 * The app tints `logo-{locale}.svg` with a CSS mask, which no email client
 * supports — and Gmail refuses SVG outright. So each wordmark is baked into a
 * flat transparent PNG per tone: sage for the light header, white for the moss
 * footer band. Run this whenever a logo file changes:
 *
 *   node scripts/build-email-logos.mjs
 *
 * Uses headless Chrome directly rather than a rendering library, so this stays
 * dependency-free — any Chrome or Chromium on the machine will do.
 */

const ROOT = path.resolve(import.meta.dirname, "..");
const OUT = path.join(ROOT, "public", "email");

const LOCALES = ["en", "fa"];
const TONES = { sage: "#6b9b6b", white: "#ffffff" };

/** 4× the 132px display width, so the wordmark stays crisp on retina. */
const RENDER_WIDTH = 528;
/** Breathing room around the cropped wordmark, as a share of its own size. */
const MARGIN = 0.04;

/**
 * Display height per locale, not width: Persian script carries far more
 * vertical extent than the Latin wordmark, so matching widths would leave
 * "روناس" towering over "RONAS". These numbers make the two read as the same
 * size in a header.
 */
const DISPLAY_HEIGHT = { en: 26, fa: 40 };

const CANDIDATES = [
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  "/Applications/Chromium.app/Contents/MacOS/Chromium",
  `${process.env.HOME}/Library/Caches/ms-playwright/chromium-1228/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing`,
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
];

const chrome = process.env.CHROME_BIN ?? CANDIDATES.find((bin) => existsSync(bin));
if (!chrome) {
  console.error("No Chrome or Chromium found. Set CHROME_BIN to a browser binary.");
  process.exit(1);
}

const work = await mkdtemp(path.join(tmpdir(), "ronas-email-logos-"));
await mkdir(OUT, { recursive: true });

function run(args) {
  return execFileSync(chrome, ["--headless", "--disable-gpu", "--hide-scrollbars", ...args], {
    encoding: "utf8",
    stdio: ["ignore", "pipe", "ignore"],
  });
}

/**
 * The source files frame the wordmark inside a lot of empty canvas, which the
 * site absorbs with layout but an email cannot. Chrome measures the union of
 * the glyph outlines so the PNG can be cropped to the mark itself.
 */
async function measure(locale, svg) {
  const page = path.join(work, `${locale}-measure.html`);
  await writeFile(
    page,
    `<html><body>${svg}<div id="b"></div><script>
      const paths = [...document.querySelectorAll('svg path')].map((p) => p.getBBox());
      const x = Math.min(...paths.map((b) => b.x));
      const y = Math.min(...paths.map((b) => b.y));
      document.getElementById('b').textContent = JSON.stringify({
        x, y,
        w: Math.max(...paths.map((b) => b.x + b.width)) - x,
        h: Math.max(...paths.map((b) => b.y + b.height)) - y,
      });
    </script></body></html>`
  );
  const dom = run(["--virtual-time-budget=2000", "--dump-dom", `file://${page}`]);
  const found = dom.match(/<div id="b">([^<]+)<\/div>/);
  if (!found) throw new Error(`could not measure logo-${locale}.svg`);
  return JSON.parse(found[1]);
}

const sizes = {};

for (const locale of LOCALES) {
  const source = await readFile(path.join(ROOT, "public", `logo-${locale}.svg`), "utf8");
  const box = await measure(locale, source);

  const padX = box.w * MARGIN;
  const padY = box.h * MARGIN;
  const viewBox = `${box.x - padX} ${box.y - padY} ${box.w + padX * 2} ${box.h + padY * 2}`;
  const height = Math.round((RENDER_WIDTH * (box.h + padY * 2)) / (box.w + padX * 2));
  const display = DISPLAY_HEIGHT[locale];
  sizes[locale] = { width: Math.round((RENDER_WIDTH * display) / height), height: display };

  for (const [tone, colour] of Object.entries(TONES)) {
    const svg = source
      .replaceAll('fill="black"', `fill="${colour}"`)
      .replace(/viewBox="[^"]*"/, `viewBox="${viewBox}"`)
      .replace(/width="\d+" height="\d+"/, `width="${RENDER_WIDTH}" height="${height}"`);

    const page = path.join(work, `${locale}-${tone}.html`);
    await writeFile(page, `<html><body style="margin:0;line-height:0;">${svg}</body></html>`);

    const file = path.join(OUT, `logo-${locale}-${tone}.png`);
    run([
      // Transparent canvas, so the wordmark sits on any band colour and
      // survives a client flipping the card to its dark palette.
      "--default-background-color=00000000",
      `--window-size=${RENDER_WIDTH},${height}`,
      `--screenshot=${file}`,
      `file://${page}`,
    ]);
    console.log(`wrote ${path.relative(ROOT, file)} (${RENDER_WIDTH}×${height})`);
  }
}

/*
  The dimensions are written straight into the source the templates import,
  rather than left for someone to copy across by hand: a stale height is a
  stretched wordmark in every client that honours the width/height attributes,
  and the two locales do not share an aspect ratio.
*/
const generated = path.join(ROOT, "src", "lib", "email", "logo-sizes.ts");
await writeFile(
  generated,
  `// Generated by scripts/build-email-logos.mjs — do not edit by hand.
// Display dimensions of the wordmark PNGs in public/email/.
export const logoSize = ${JSON.stringify(sizes, null, 2)} as const;
`
);
console.log(`wrote ${path.relative(ROOT, generated)} ${JSON.stringify(sizes)}`);
