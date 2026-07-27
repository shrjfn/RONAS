"use client";

import { motion, useReducedMotion } from "motion/react";
import type { ReactNode } from "react";

type RevealSectionProps = {
  children: ReactNode;
  className?: string;
  delay?: number;
  as?: "div" | "section" | "article" | "aside" | "footer";
};

export function RevealSection({
  children,
  className,
  delay = 0,
  as = "div",
}: RevealSectionProps) {
  const reduce = useReducedMotion();
  const Component = motion[as];

  return (
    <Component
      className={className}
      // `initial` is serialized into SSR markup, so it must not depend on
      // `reduce` (null on the server) — reduced motion is expressed via a
      // zero-duration transition instead, which never reaches the HTML.
      initial={{ opacity: 0, y: 24 }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, amount: 0.18 }}
      transition={
        reduce
          ? { duration: 0 }
          : { duration: 0.65, delay, ease: [0.16, 1, 0.3, 1] }
      }
    >
      {children}
    </Component>
  );
}
