"use client";

import { motion, useReducedMotion } from "motion/react";
import type { ReactNode } from "react";

const ease = [0.16, 1, 0.3, 1] as const;

const motionMap = {
  div: motion.div,
  ol: motion.ol,
  li: motion.li,
  article: motion.article,
  nav: motion.nav,
} as const;

type MotionTag = keyof typeof motionMap;

type RevealStaggerProps = {
  children: ReactNode;
  className?: string;
  stagger?: number;
  as?: MotionTag;
  "aria-label"?: string;
};

export function RevealStagger({
  children,
  className,
  stagger = 0.09,
  as = "div",
  "aria-label": ariaLabel,
}: RevealStaggerProps) {
  const reduce = useReducedMotion();
  const Component = motionMap[as];

  return (
    <Component
      className={className}
      aria-label={ariaLabel}
      initial="hidden"
      whileInView="show"
      viewport={{ once: true, amount: 0.12 }}
      variants={{
        hidden: {},
        show: {
          transition: { staggerChildren: reduce ? 0 : stagger },
        },
      }}
    >
      {children}
    </Component>
  );
}

type RevealStaggerItemProps = {
  children: ReactNode;
  className?: string;
  as?: MotionTag;
};

export function RevealStaggerItem({
  children,
  className,
  as = "div",
}: RevealStaggerItemProps) {
  const reduce = useReducedMotion();
  const Component = motionMap[as];

  return (
    <Component
      className={className}
      // The `hidden` variant is serialized into SSR markup, so it must not
      // depend on `reduce` (null on the server) — reduced motion is expressed
      // via a zero-duration transition instead, which never reaches the HTML.
      variants={{
        hidden: { opacity: 0, y: 22 },
        show: {
          opacity: 1,
          y: 0,
          transition: reduce ? { duration: 0 } : { duration: 0.55, ease },
        },
      }}
    >
      {children}
    </Component>
  );
}
