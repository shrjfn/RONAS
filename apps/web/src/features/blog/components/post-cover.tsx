import type { CoverMotif, CoverTone } from "../content/types";

/*
  Covers are drawn rather than photographed.

  Stock photography of "wellbeing" is the single fastest way to make a mental
  health site look like every other mental health site, and commissioning real
  photography for each article is not something a young practice can sustain.
  So each post carries a geometric mark instead: three motifs drawn from
  Persian ornament — a rising dawn, an eight-point star, and a lattice — over
  one of four tones from the existing palette. Twelve combinations is enough
  that an index page never repeats itself, and every one of them is on-brand by
  construction.

  The motifs are symmetric about the vertical axis, so they need no mirroring
  under `dir="rtl"`.
*/

type Palette = { from: string; to: string; ink: string; border: string };

const TONES: Record<CoverTone, Palette> = {
  sage: {
    from: "var(--brand-tint)",
    to: "var(--brand-wash)",
    ink: "var(--brand-deep)",
    border: "var(--line)",
  },
  moss: {
    from: "var(--band)",
    to: "var(--band-2)",
    ink: "var(--highlight)",
    border: "transparent",
  },
  gold: {
    from: "color-mix(in srgb, var(--gold-soft) 34%, var(--canvas))",
    to: "var(--brand-wash)",
    ink: "var(--gold-ink)",
    border: "var(--line)",
  },
  mist: {
    from: "var(--brand-tint-deep)",
    to: "var(--brand-tint)",
    ink: "var(--brand-deep)",
    border: "var(--line)",
  },
};

/** A sun clearing the horizon — nested arcs on a baseline. */
function Dawn() {
  return (
    <>
      {[26, 42, 58, 74, 90].map((r, i) => (
        <path
          key={r}
          d={`M ${100 - r} 96 A ${r} ${r} 0 0 1 ${100 + r} 96`}
          opacity={0.5 - i * 0.07}
        />
      ))}
      <path d="M 4 96 H 196" opacity={0.55} />
      <circle cx="100" cy="96" r="7" opacity={0.4} />
    </>
  );
}

/** An eight-point star — two squares crossed, the plainest gereh figure. */
function Star() {
  return (
    <>
      <g transform="translate(100 62)">
        <rect x="-30" y="-30" width="60" height="60" opacity={0.55} />
        <rect x="-30" y="-30" width="60" height="60" transform="rotate(45)" opacity={0.55} />
        <rect x="-16" y="-16" width="32" height="32" transform="rotate(45)" opacity={0.3} />
        <circle r="46" opacity={0.18} />
      </g>
      <path d="M 4 108 H 196" opacity={0.4} />
    </>
  );
}

/**
 * A running lattice — diamonds on a half-drop grid. One path per row: a
 * square of side 24 turned 45 degrees is a diamond reaching 12·√2 from its
 * centre, so each row draws the same figure as six rotated rects at a fraction
 * of the markup (it is sent twice, in the HTML and in the React payload).
 */
const HALF_DIAGONAL = 16.97;

function latticeRow(row: number): string {
  const d = HALF_DIAGONAL;
  let path = "";
  for (let col = 0; col < 6; col++) {
    const x = 16 + col * 34 + (row % 2 ? 17 : 0);
    const y = 26 + row * 34;
    path += `M${x} ${(y - d).toFixed(2)}l${d} ${d}l${-d} ${d}l${-d} ${-d}z`;
  }
  return path;
}

function Lattice() {
  return (
    <>
      {[0, 1, 2].map((row) => (
        <path key={row} d={latticeRow(row)} opacity={Number((0.42 - row * 0.09).toFixed(2))} />
      ))}
    </>
  );
}

const MOTIFS: Record<CoverMotif, () => React.ReactElement> = {
  dawn: Dawn,
  star: Star,
  lattice: Lattice,
};

export function PostCover({
  motif,
  tone,
  className = "",
}: {
  motif: CoverMotif;
  tone: CoverTone;
  className?: string;
}) {
  const palette = TONES[tone];
  const Motif = MOTIFS[motif];

  return (
    <div
      aria-hidden
      className={`relative overflow-hidden ${className}`}
      style={{
        backgroundImage: `linear-gradient(140deg, ${palette.from} 0%, ${palette.to} 100%)`,
        borderBottom: `1px solid ${palette.border}`,
      }}
    >
      <svg
        viewBox="0 0 200 125"
        preserveAspectRatio="xMidYMid slice"
        className="absolute inset-0 h-full w-full"
        fill="none"
        stroke={palette.ink}
        strokeWidth={0.9}
        strokeLinecap="round"
        focusable="false"
      >
        <Motif />
      </svg>
    </div>
  );
}
