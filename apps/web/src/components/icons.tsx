/*
  A small hand-rolled stroke-icon set. Everything inherits `currentColor` and a
  1.5px stroke so icons sit at the same weight as Inter's text — heavier line
  work would shout next to this typography.
*/

type IconProps = {
  className?: string;
  size?: number;
};

function Svg({
  className,
  size = 22,
  children,
}: IconProps & { children: React.ReactNode }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.5}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden
      focusable="false"
    >
      {children}
    </svg>
  );
}

/** Two figures — the therapist roster */
export function IconPeople(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M15.5 20v-1.5a3.5 3.5 0 0 0-3.5-3.5H6a3.5 3.5 0 0 0-3.5 3.5V20" />
      <circle cx="9" cy="8" r="3.25" />
      <path d="M21.5 20v-1.5a3.5 3.5 0 0 0-2.6-3.38" />
      <path d="M16 5.13a3.25 3.25 0 0 1 0 5.74" />
    </Svg>
  );
}

/** Globe with a meridian — time zones */
export function IconGlobe(props: IconProps) {
  return (
    <Svg {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="M3 12h18" />
      <path d="M12 3a14 14 0 0 1 0 18 14 14 0 0 1 0-18Z" />
    </Svg>
  );
}

/** Speech bubble holding a heart — cultural fluency */
export function IconHeartMessage(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M21 11.5a7.5 7.5 0 0 1-10.9 6.7L4 20l1.9-5.4A7.5 7.5 0 1 1 21 11.5Z" />
      <path d="M12.6 8.6a1.6 1.6 0 0 0-2.35-.16 1.6 1.6 0 0 0 0 2.26L12.6 13l2.35-2.3a1.6 1.6 0 0 0 0-2.26 1.6 1.6 0 0 0-2.35.16Z" />
    </Svg>
  );
}

/** Shield with a tick — encryption and privacy */
export function IconShield(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M12 3 4.5 6v5.5c0 4.4 3.1 7.9 7.5 9.5 4.4-1.6 7.5-5.1 7.5-9.5V6L12 3Z" />
      <path d="m9.25 11.75 2 2 3.5-3.5" />
    </Svg>
  );
}

/** Clock — session length and scheduling */
export function IconClock(props: IconProps) {
  return (
    <Svg {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 7v5.2l3.2 1.9" />
    </Svg>
  );
}

/** Bare tick, for the credential checklist */
export function IconCheck({ className, size = 12 }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={3}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden
      focusable="false"
    >
      <path d="m5 12.5 4.5 4.5L19 7" />
    </svg>
  );
}

export function IconChevronDown(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="m6 9.5 6 6 6-6" />
    </Svg>
  );
}

export function IconPlus(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M12 5.5v13M5.5 12h13" />
    </Svg>
  );
}

export function IconMinus(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M5.5 12h13" />
    </Svg>
  );
}

/** Single figure — the account holder */
export function IconUser(props: IconProps) {
  return (
    <Svg {...props}>
      <circle cx="12" cy="8" r="3.5" />
      <path d="M4.5 20v-1a4.5 4.5 0 0 1 4.5-4.5h6a4.5 4.5 0 0 1 4.5 4.5v1" />
    </Svg>
  );
}

/** Sliders — preferences and settings */
export function IconSliders(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M4 7h9M17 7h3M4 17h3M11 17h9" />
      <circle cx="15" cy="7" r="2" />
      <circle cx="9" cy="17" r="2" />
    </Svg>
  );
}

/** Card — the plan and billing */
export function IconCard(props: IconProps) {
  return (
    <Svg {...props}>
      <rect x="3" y="5.5" width="18" height="13" rx="2.5" />
      <path d="M3 10h18M6.5 14.5h3" />
    </Svg>
  );
}

/** Flag — raising a report */
export function IconFlag(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M6 21V4" />
      <path d="M6 4.5h11l-2.2 3.75L17 12H6" />
    </Svg>
  );
}

/** Calendar — the sessions overview */
export function IconCalendar(props: IconProps) {
  return (
    <Svg {...props}>
      <rect x="3.5" y="5" width="17" height="15" rx="2.5" />
      <path d="M3.5 10h17M8 3v4M16 3v4" />
    </Svg>
  );
}

/** Rising bars — progress tracking */
export function IconChart(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M4 20h16" />
      <path d="M7.5 20v-5M12 20V8M16.5 20v-8" />
    </Svg>
  );
}

/** Wrapped box with a bow — gift codes */
export function IconGift(props: IconProps) {
  return (
    <Svg {...props}>
      <rect x="3.5" y="7.5" width="17" height="4" rx="1" />
      <path d="M5 11.5V20h14v-8.5" />
      <path d="M12 7.5V20" />
      <path d="M12 7.5c-3 0-4.5-.8-4.5-2.25C7.5 4 8.5 3.5 9.5 3.5c1.6 0 2.5 1.8 2.5 4Z" />
      <path d="M12 7.5c3 0 4.5-.8 4.5-2.25C16.5 4 15.5 3.5 14.5 3.5c-1.6 0-2.5 1.8-2.5 4Z" />
    </Svg>
  );
}

/** Page with a folded corner — docs and previews */
export function IconDoc(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M6 3.5h7.5L18 8v12.5H6V3.5Z" />
      <path d="M13.5 3.5V8H18" />
      <path d="M9 12.5h6M9 16h6" />
    </Svg>
  );
}

/** Envelope — the email templates */
export function IconMail(props: IconProps) {
  return (
    <Svg {...props}>
      <rect x="3" y="5" width="18" height="14" rx="2.5" />
      <path d="m3.75 7 8.25 6 8.25-6" />
    </Svg>
  );
}

/** Megaphone — marketing templates and campaign plans */
export function IconMegaphone(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M3.5 10.5 20.5 4.5v13.5l-17-4.5v-3Z" />
      <path d="M12 16.5a3 3 0 1 1-5.9-1" />
    </Svg>
  );
}

/** Four tiles — the admin cockpit overview */
export function IconGrid(props: IconProps) {
  return (
    <Svg {...props}>
      <rect x="3.5" y="3.5" width="7" height="7" rx="1.75" />
      <rect x="13.5" y="3.5" width="7" height="7" rx="1.75" />
      <rect x="3.5" y="13.5" width="7" height="7" rx="1.75" />
      <rect x="13.5" y="13.5" width="7" height="7" rx="1.75" />
    </Svg>
  );
}

/** Three bars — opens a navigation drawer */
export function IconMenu(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M4 7h16M4 12h16M4 17h16" />
    </Svg>
  );
}

/** A cross — closes a drawer or dialog */
export function IconClose(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="m6 6 12 12M18 6 6 18" />
    </Svg>
  );
}

/** Carousel arrow. `direction` is resolved by the caller so it can mirror in RTL. */
export function IconArrow({
  direction,
  ...props
}: IconProps & { direction: "start" | "end" }) {
  return (
    <Svg {...props}>
      {direction === "start" ? (
        <path d="M15 5.5 8.5 12l6.5 6.5" />
      ) : (
        <path d="M9 5.5 15.5 12 9 18.5" />
      )}
    </Svg>
  );
}

export function IconKey(props: IconProps) {
  return (
    <Svg {...props}>
      <circle cx="7.5" cy="15.5" r="4" />
      <path d="M10.5 12.5 19.5 3.5M16 7l2.5 2.5M13.5 9.5l2 2" />
    </Svg>
  );
}
