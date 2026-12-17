"use client";

import { useEffect, useId, useRef } from "react";
import { useTranslations } from "next-intl";
import { IconClose } from "@/components/icons";

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

/**
 * A modal dialog for admin forms and confirmations. It traps focus, closes on
 * Escape and on the backdrop, returns focus to what opened it, and stops the
 * page behind from scrolling (RULES R5.2). Render it only while open.
 */
export function Dialog({
  title,
  description,
  onClose,
  size = "md",
  tone = "default",
  footer,
  children,
}: {
  title: string;
  description?: string;
  onClose: () => void;
  size?: "sm" | "md" | "lg" | "xl";
  /** `danger` marks a destructive confirmation or an override */
  tone?: "default" | "danger";
  footer?: React.ReactNode;
  children?: React.ReactNode;
}) {
  const t = useTranslations("Admin.shell");
  const panel = useRef<HTMLDivElement>(null);
  const close = useRef(onClose);
  const titleId = useId();
  const descId = useId();

  useEffect(() => {
    close.current = onClose;
  }, [onClose]);

  useEffect(() => {
    const opener = document.activeElement as HTMLElement | null;
    const root = panel.current;
    // First field if there is one, else the panel itself.
    const first = root?.querySelector<HTMLElement>("input, select, textarea") ?? root;
    first?.focus();
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";

    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.stopPropagation();
        close.current();
        return;
      }
      if (event.key !== "Tab" || !root) return;
      const items = Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(
        (el) => el.offsetParent !== null,
      );
      if (items.length === 0) {
        event.preventDefault();
        return;
      }
      const head = items[0];
      const tail = items[items.length - 1];
      if (event.shiftKey && document.activeElement === head) {
        event.preventDefault();
        tail.focus();
      } else if (!event.shiftKey && document.activeElement === tail) {
        event.preventDefault();
        head.focus();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = overflow;
      opener?.focus?.();
    };
  }, []);

  const width = { sm: "max-w-md", md: "max-w-lg", lg: "max-w-2xl", xl: "max-w-4xl" }[size];

  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center p-0 sm:items-center sm:p-6">
      <button
        type="button"
        tabIndex={-1}
        aria-label={t("closeDialog")}
        onClick={() => close.current()}
        className="absolute inset-0 cursor-default bg-band/60"
      />
      <div
        ref={panel}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={description ? descId : undefined}
        tabIndex={-1}
        className={`relative flex max-h-[92dvh] w-full ${width} flex-col overflow-hidden rounded-t-card border bg-surface shadow-2xl sm:rounded-card ${
          tone === "danger" ? "border-danger" : "border-line"
        }`}
      >
        <div className="flex items-start justify-between gap-4 border-b border-line px-5 py-4 sm:px-6">
          <div className="min-w-0">
            <h2 id={titleId} className="display text-xl font-semibold text-ink">
              {title}
            </h2>
            {description && (
              <p id={descId} className="mt-1 text-sm text-mist">
                {description}
              </p>
            )}
          </div>
          <button
            type="button"
            onClick={() => close.current()}
            aria-label={t("closeDialog")}
            className="-me-2 -mt-1 inline-flex size-11 shrink-0 items-center justify-center rounded-btn text-mist transition hover:bg-canvas hover:text-ink"
          >
            <IconClose size={20} />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto px-5 py-5 sm:px-6">{children}</div>
        {footer && (
          <div className="flex flex-wrap items-center justify-end gap-2 border-t border-line bg-canvas px-5 py-3 sm:px-6">
            {footer}
          </div>
        )}
      </div>
    </div>
  );
}
