import { useLocale } from "next-intl";

export type PipelineSegment = {
  key: string;
  label: string;
  value: number;
  /** a background utility from the token set, e.g. `bg-brand` */
  swatch: string;
};

/**
 * A proportional bar with a legend. Segments grow with `flex-grow`, so the bar
 * fills from the reading-start edge in both directions without any physical
 * positioning. Every segment is also written out in the legend, so colour is
 * never the only carrier of the number.
 */
export function PipelineBar({
  segments,
  emptyLabel,
}: {
  segments: PipelineSegment[];
  emptyLabel: string;
}) {
  const num = new Intl.NumberFormat(useLocale());
  const total = segments.reduce((sum, s) => sum + s.value, 0);

  return (
    <div>
      {total === 0 ? (
        <p className="text-sm text-mist">{emptyLabel}</p>
      ) : (
        <div className="flex h-2.5 w-full gap-0.5 overflow-hidden rounded-full bg-canvas" aria-hidden>
          {segments
            .filter((s) => s.value > 0)
            .map((s) => (
              <span key={s.key} className={`${s.swatch} block h-full`} style={{ flexGrow: s.value }} />
            ))}
        </div>
      )}
      <ul className="mt-4 grid grid-cols-2 gap-x-6 gap-y-2 text-sm">
        {segments.map((s) => (
          <li key={s.key} className="flex items-center gap-2">
            <span aria-hidden className={`${s.swatch} h-2.5 w-2.5 shrink-0 rounded-full`} />
            <span className="flex-1 text-mist">{s.label}</span>
            <span className="font-semibold tabular-nums">{num.format(s.value)}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
