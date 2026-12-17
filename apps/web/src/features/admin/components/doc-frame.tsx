"use client";

import { useEffect, useRef } from "react";

/** Breathing room above a section once the page has scrolled to it. */
const ANCHOR_OFFSET = 24;

/**
 * The embedded document, sized to its own content so the admin page keeps the
 * only scrollbar — no inner pane to scroll. The document is same-origin, so it
 * can be measured directly, and its in-page anchors are redirected to move the
 * parent page instead of a scroll container that no longer exists.
 */
export function DocFrame({
  src,
  title,
  section,
  fill = false,
}: {
  src: string;
  title: string;
  section?: string;
  /** For documents that lay themselves out as an app (their own panes and
   *  scrolling) rather than as a page of prose: give them the viewport. */
  fill?: boolean;
}) {
  const ref = useRef<HTMLIFrameElement>(null);

  useEffect(() => {
    const frame = ref.current;
    if (!frame) return;
    let teardownDoc: (() => void) | undefined;

    const fitViewport = () => {
      frame.style.height = `${Math.max(420, Math.round(window.innerHeight - frame.getBoundingClientRect().top - 24))}px`;
    };

    if (fill) {
      fitViewport();
      window.addEventListener("resize", fitViewport);
      return () => window.removeEventListener("resize", fitViewport);
    }

    // Measure the body, not the document element: the body tracks its content
    // while the document element stretches to whatever height we just set.
    const measure = () => {
      const doc = frame.contentDocument;
      const win = frame.contentWindow;
      if (!doc?.body || !win) return;
      const style = win.getComputedStyle(doc.body);
      const height =
        doc.body.getBoundingClientRect().height +
        parseFloat(style.marginTop || "0") +
        parseFloat(style.marginBottom || "0");
      if (height > 0) frame.style.height = `${Math.ceil(height)}px`;
    };

    const scrollTo = (target: Element) => {
      // The frame never scrolls internally, so the target's offset inside it
      // is simply its viewport rect.
      const top =
        window.scrollY +
        frame.getBoundingClientRect().top +
        target.getBoundingClientRect().top -
        ANCHOR_OFFSET;
      window.scrollTo({ top: Math.max(0, top), behavior: "smooth" });
    };

    const onLoad = () => {
      teardownDoc?.();
      teardownDoc = undefined;
      const doc = frame.contentDocument;
      const win = frame.contentWindow;
      if (!doc?.body || !win) return;

      measure();

      // The embedded document's own constructor, so it observes across realms.
      const Observer =
        (win as Window & { ResizeObserver?: typeof ResizeObserver }).ResizeObserver ??
        window.ResizeObserver;
      const observer = new Observer(measure);
      observer.observe(doc.body);

      const onClick = (event: MouseEvent) => {
        const anchor = (event.target as Element | null)?.closest?.(
          'a[href^="#"]',
        ) as HTMLAnchorElement | null;
        const id = anchor?.hash ? decodeURIComponent(anchor.hash.slice(1)) : "";
        const target = id ? doc.getElementById(id) : null;
        if (!target) return;
        event.preventDefault();
        scrollTo(target);
      };
      doc.addEventListener("click", onClick);
      teardownDoc = () => {
        observer.disconnect();
        doc.removeEventListener("click", onClick);
      };

      // Re-measure once layout has settled, then honour the ?s= deep link.
      window.requestAnimationFrame(() => {
        measure();
        const target = section ? doc.getElementById(section) : null;
        if (target) scrollTo(target);
      });
    };

    frame.addEventListener("load", onLoad);
    if (frame.contentDocument?.readyState === "complete") onLoad();
    window.addEventListener("resize", measure);

    return () => {
      frame.removeEventListener("load", onLoad);
      window.removeEventListener("resize", measure);
      teardownDoc?.();
    };
  }, [src, section, fill]);

  return (
    <iframe
      ref={ref}
      src={src}
      title={title}
      scrolling={fill ? undefined : "no"}
      className="block w-full border-0 bg-surface"
      style={{ height: "70dvh" }}
    />
  );
}
