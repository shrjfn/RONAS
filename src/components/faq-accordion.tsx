"use client";

import { useId, useState } from "react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { IconMinus, IconPlus } from "@/components/icons";

type FaqItem = {
  key: string;
  question: string;
  answer: string;
};

export function FaqAccordion({ items }: { items: FaqItem[] }) {
  const [open, setOpen] = useState<string | null>(null);
  const reduce = useReducedMotion();
  const base = useId();

  return (
    <div className="mx-auto max-w-2xl space-y-3">
      {items.map((item) => {
        const isOpen = open === item.key;
        const panelId = `${base}-${item.key}`;

        return (
          <div
            key={item.key}
            className="card card-hover overflow-hidden"
            style={{ borderRadius: "var(--radius-btn)" }}
          >
            <h3>
              <button
                type="button"
                onClick={() => setOpen(isOpen ? null : item.key)}
                aria-expanded={isOpen}
                aria-controls={panelId}
                className="flex w-full items-center justify-between gap-4 px-6 py-4 text-start"
              >
                <span className="text-sm font-medium text-ink">{item.question}</span>
                <motion.span
                  animate={{ rotate: isOpen ? 180 : 0 }}
                  transition={{ duration: reduce ? 0 : 0.25 }}
                  className="shrink-0 text-brand"
                >
                  {isOpen ? <IconMinus size={16} /> : <IconPlus size={16} />}
                </motion.span>
              </button>
            </h3>

            <AnimatePresence initial={false}>
              {isOpen ? (
                <motion.div
                  id={panelId}
                  initial={{ height: 0, opacity: 0 }}
                  animate={{ height: "auto", opacity: 1 }}
                  exit={{ height: 0, opacity: 0 }}
                  transition={{ duration: reduce ? 0 : 0.3, ease: "easeInOut" }}
                  className="overflow-hidden"
                >
                  <p className="px-6 pb-5 text-sm leading-relaxed text-mist">{item.answer}</p>
                </motion.div>
              ) : null}
            </AnimatePresence>
          </div>
        );
      })}
    </div>
  );
}
