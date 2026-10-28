"use client";

import { useEffect, useRef, useState } from "react";

/**
 * The payment reference plus a copy button. The code itself is always LTR —
 * `RNS-S-9F3C1B` must not be reordered by the RTL paragraph direction.
 */
export function CopyReference({
  reference,
  copyLabel,
  copiedLabel,
}: {
  reference: string;
  copyLabel: string;
  copiedLabel: string;
}) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => () => {
    if (timer.current) clearTimeout(timer.current);
  }, []);

  return (
    <div className="flex flex-wrap items-center gap-3">
      <code
        dir="ltr"
        className="rounded-xl bg-canvas px-4 py-2 font-mono text-lg font-semibold tracking-wider"
      >
        {reference}
      </code>
      <button
        type="button"
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(reference);
          } catch {
            // Clipboard blocked (insecure context, denied permission) — the
            // reference is on screen to copy by hand, so fail quietly.
            return;
          }
          setCopied(true);
          if (timer.current) clearTimeout(timer.current);
          timer.current = setTimeout(() => setCopied(false), 2000);
        }}
        className="rounded-full border border-line px-5 py-2 text-sm font-medium transition hover:bg-canvas active:scale-[0.98]"
      >
        {copied ? copiedLabel : copyLabel}
      </button>
      <span role="status" aria-live="polite" className="sr-only">
        {copied ? copiedLabel : ""}
      </span>
    </div>
  );
}
