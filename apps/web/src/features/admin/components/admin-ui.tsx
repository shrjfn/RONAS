import { useLocale } from "next-intl";
import { Link } from "@/i18n/navigation";
import { IconArrow } from "@/components/icons";

/**
 * The small building blocks every admin module is assembled from, so a new
 * module reads like the others: a header, cards, rows of figures, and a
 * calm empty or error state. Server components; no state.
 */

/** Title block at the top of an admin page. */
export function AdminPageHeader({
  eyebrow,
  title,
  description,
  actions,
}: {
  eyebrow?: string;
  title: string;
  description?: string;
  actions?: React.ReactNode;
}) {
  return (
    <header className="flex flex-wrap items-end justify-between gap-4">
      <div className="min-w-0">
        {eyebrow && <p className="eyebrow">{eyebrow}</p>}
        <h1 className="display mt-1 text-3xl font-bold sm:text-4xl">{title}</h1>
        {description && <p className="mt-2 max-w-prose text-sm text-mist">{description}</p>}
      </div>
      {actions}
    </header>
  );
}

/** A card with a heading, optional footer link, and room for rows of figures. */
export function ModuleCard({
  title,
  href,
  linkLabel,
  children,
}: {
  title: string;
  href?: string;
  linkLabel?: string;
  children: React.ReactNode;
}) {
  return (
    <section className="card flex flex-col p-6">
      <h2 className="display text-xl font-semibold">{title}</h2>
      <div className="mt-4 flex-1">{children}</div>
      {href && linkLabel && (
        <div className="mt-5 border-t border-line pt-4">
          <ArrowLink href={href}>{linkLabel}</ArrowLink>
        </div>
      )}
    </section>
  );
}

/** A text link whose arrow follows the reading direction. */
export function ArrowLink({
  href,
  children,
  back = false,
}: {
  href: string;
  children: React.ReactNode;
  /** a way back rather than on: the arrow leads the label and points the other way */
  back?: boolean;
}) {
  const rtl = useLocale() === "fa";
  // IconArrow's "start"/"end" are physical glyph directions, so the caller
  // resolves them against the reading direction.
  const forward = rtl ? "start" : "end";
  const backward = rtl ? "end" : "start";
  return (
    <Link
      href={href}
      className="inline-flex items-center gap-1.5 text-sm font-semibold text-brand-deep hover:underline"
    >
      {back && <IconArrow direction={backward} size={16} />}
      {children}
      {!back && <IconArrow direction={forward} size={16} />}
    </Link>
  );
}

/** One label and its figure, as a row of a definition list. */
export function FigureRow({
  label,
  value,
  tone = "default",
}: {
  label: string;
  value: number;
  /** `attention` colours a figure that is waiting on someone */
  tone?: "default" | "attention";
}) {
  const num = new Intl.NumberFormat(useLocale());
  return (
    <div className="flex items-baseline justify-between gap-4 border-t border-line py-2.5 text-sm first:border-t-0 first:pt-0">
      <dt className="text-mist">{label}</dt>
      <dd
        className={`display text-lg font-semibold tabular-nums ${
          tone === "attention" && value > 0 ? "text-warning-ink" : ""
        }`}
      >
        {num.format(value)}
      </dd>
    </div>
  );
}

/** A single headline number. */
export function KpiCard({
  label,
  value,
  href,
  tone = "default",
}: {
  label: string;
  value: number;
  href?: string;
  tone?: "default" | "attention";
}) {
  const num = new Intl.NumberFormat(useLocale());
  const body = (
    <>
      <p className="text-sm font-medium text-mist">{label}</p>
      <p
        className={`display mt-2 text-3xl font-semibold tabular-nums ${
          tone === "attention" && value > 0 ? "text-warning-ink" : ""
        }`}
      >
        {num.format(value)}
      </p>
    </>
  );
  return href ? (
    <Link href={href} className="card card-hover block p-5">
      {body}
    </Link>
  ) : (
    <div className="card p-5">{body}</div>
  );
}

/** A plain-language empty or error panel with an optional next step. */
export function StatePanel({
  title,
  body,
  tone = "default",
  children,
}: {
  title: string;
  body?: string;
  tone?: "default" | "error";
  children?: React.ReactNode;
}) {
  return (
    <div
      role={tone === "error" ? "alert" : undefined}
      className={`rounded-card border p-6 ${
        tone === "error" ? "border-danger bg-danger-wash" : "border-line bg-surface"
      }`}
    >
      <p className={`font-semibold ${tone === "error" ? "text-danger-ink" : ""}`}>{title}</p>
      {body && (
        <p className={`mt-1 max-w-prose text-sm ${tone === "error" ? "text-ink" : "text-mist"}`}>
          {body}
        </p>
      )}
      {children && <div className="mt-4">{children}</div>}
    </div>
  );
}
