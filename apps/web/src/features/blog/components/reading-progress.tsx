"use client";

import { motion, useScroll, useSpring } from "motion/react";

/**
 * A hairline sage rule across the top of an article, tracking how much is left.
 * Purely decorative — it duplicates information the scrollbar already gives —
 * so it is hidden from assistive technology and, via the motion-reduce media
 * query (not JS, which would desync SSR and client markup), under reduced motion.
 */
export function ReadingProgress() {
  const { scrollYProgress } = useScroll();
  const scaleX = useSpring(scrollYProgress, { stiffness: 180, damping: 30, mass: 0.4 });

  return (
    <motion.div
      aria-hidden
      style={{ scaleX }}
      className="fixed inset-x-0 top-0 z-[60] h-[3px] origin-[0_50%] bg-brand motion-reduce:hidden rtl:origin-[100%_50%]"
    />
  );
}
