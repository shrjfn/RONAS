import { useLocale } from "next-intl";
import { Link } from "@/i18n/navigation";
import { IconArrow } from "@/components/icons";
import type { IconComponent } from "../nav";

/**
 * The building blocks every admin module is assembled from, so a module reads
 * like the others: a page header, panels, stat tiles, status pills, a data
 * table frame, and calm empty, loading, and error states. No state and no
 * effects, so server and client components can both use them.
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
    <header className="flex flex-wrap items-end justify-between gap-x-6 gap-y-4 border-b border-line pb-6">
      <div className="min-w-0">
        {eyebrow && <p className="eyebrow">{eyebrow}</p>}
        <h1 className="display mt-2 text-3xl font-semibold text-ink sm:text-4xl">{title}</h1>
        {description && <p className="mt-2 max-w-2xl text-sm leading-relaxed text-mist">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </header>
  );
}

/** A titled surface: header row (title, optional description and actions), body, optional footer. */
export function Panel({
  title,
  description,
  actions,
  footer,
  padded = true,
  id,
  className = "",
  children,
}: {
  title?: string;
  description?: string;
  actions?: React.ReactNode;
  footer?: React.ReactNode;
  /** false when the body is a table that runs to the panel's edges */
  padded?: boolean;
  id?: string;
  className?: string;
  children: React.ReactNode;
}) {
  const headingId = id ? `${id}-title` : undefined;
  return (
    <section aria-labelledby={title ? headingId : undefined} className={`card flex flex-col ${className}`}>
      {(title || actions) && (
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-line px-5 py-4 sm:px-6">
          <div className="min-w-0">
            {title && (
              <h2 id={headingId} className="display text-lg font-semibold text-ink">
                {title}
              </h2>
            )}
            {description && <p className="mt-1 text-sm text-mist">{description}</p>}
          </div>
          {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
        </div>
      )}
      <div className={`flex-1 ${padded ? "px-5 py-5 sm:px-6" : ""}`}>{children}</div>
      {footer && <div className="border-t border-line px-5 py-3 sm:px-6">{footer}</div>}
    </section>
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
    <Panel title={title} footer={href && linkLabel ? <ArrowLink href={href}>{linkLabel}</ArrowLink> : undefined}>
      {children}
    </Panel>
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
      className="inline-flex min-h-11 items-center gap-1.5 text-sm font-semibold text-brand-deep hover:underline"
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
  const waiting = tone === "attention" && value > 0;
  return (
    <div className="flex items-center justify-between gap-4 border-t border-line py-2.5 text-sm first:border-t-0 first:pt-0 last:pb-0">
      <dt className="text-mist">{label}</dt>
      <dd className={`display text-lg font-semibold tabular-nums ${waiting ? "text-warning-ink" : "text-ink"}`}>
        {num.format(value)}
      </dd>
    </div>
  );
}

/** A headline number with an icon, an optional hint, and an optional link. */
export function KpiCard({
  label,
  value,
  href,
  icon: Icon,
  hint,
  tone = "default",
}: {
  label: string;
  value: number;
  href?: string;
  icon?: IconComponent;
  hint?: string;
  tone?: "default" | "attention";
}) {
  const num = new Intl.NumberFormat(useLocale());
  const waiting = tone === "attention" && value > 0;
  const body = (
    <>
      <div className="flex items-start justify-between gap-3">
        <p className="text-sm font-medium text-mist">{label}</p>
        {Icon && (
          <span className={`icon-tile size-9 shrink-0 ${waiting ? "bg-warning-wash text-warning-ink" : ""}`}>
            <Icon size={18} />
          </span>
        )}
      </div>
      <p className={`display mt-3 text-3xl font-semibold tabular-nums ${waiting ? "text-warning-ink" : "text-ink"}`}>
        {num.format(value)}
      </p>
      {hint && <p className="mt-1 text-xs text-mist">{hint}</p>}
    </>
  );
  return href ? (
    <Link href={href} className="card card-hover group block p-5">
      {body}
    </Link>
  ) : (
    <div className="card p-5">{body}</div>
  );
}

export type Tone = "neutral" | "brand" | "success" | "warning" | "danger" | "info";

/** A status pill: always a word, never colour alone (RULES R5.4). */
export function StatusPill({
  tone = "neutral",
  dot = true,
  children,
}: {
  tone?: Tone;
  dot?: boolean;
  children: React.ReactNode;
}) {
  return <span className={`pill pill-${tone} ${dot ? "pill-dot" : ""}`}>{children}</span>;
}

/** An inline notice: what happened or what to know, in a calm tone. */
export function Notice({
  tone = "info",
  title,
  children,
  role,
}: {
  tone?: "info" | "warning" | "danger" | "success";
  title?: string;
  children?: React.ReactNode;
  role?: "alert" | "status";
}) {
  const ground = {
    info: "border-line bg-info-wash text-info-ink",
    warning: "border-line bg-warning-wash text-warning-ink",
    danger: "border-danger bg-danger-wash text-danger-ink",
    success: "border-line bg-success-wash text-success-ink",
  }[tone];
  return (
    <div role={role} className={`rounded-card border px-4 py-3 text-sm ${ground}`}>
      {title && <p className="font-semibold">{title}</p>}
      {children && <div className={title ? "mt-1 text-ink" : ""}>{children}</div>}
    </div>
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
      className={`rounded-card border px-6 py-8 text-center ${
        tone === "error" ? "border-danger bg-danger-wash" : "border-dashed border-line-strong bg-surface"
      }`}
    >
      <p className={`display text-lg font-semibold ${tone === "error" ? "text-danger-ink" : "text-ink"}`}>{title}</p>
      {body && (
        <p className={`mx-auto mt-1 max-w-prose text-sm ${tone === "error" ? "text-ink" : "text-mist"}`}>{body}</p>
      )}
      {children && <div className="mt-4 flex justify-center">{children}</div>}
    </div>
  );
}

/** The frame of a data table: a card that scrolls sideways on small screens. */
export function TableShell({
  caption,
  toolbar,
  footer,
  children,
}: {
  /** read by screen readers only */
  caption?: string;
  toolbar?: React.ReactNode;
  footer?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <div className="card overflow-hidden">
      {toolbar && <div className="border-b border-line px-4 py-3 sm:px-5">{toolbar}</div>}
      <div className="overflow-x-auto">
        <table className="admin-table">
          {caption && <caption className="sr-only">{caption}</caption>}
          {children}
        </table>
      </div>
      {footer && <div className="border-t border-line px-4 py-3 sm:px-5">{footer}</div>}
    </div>
  );
}

/** A full-width row that says there is nothing here, or that rows are loading. */
export function TableMessageRow({
  colSpan,
  loading = false,
  title,
  body,
}: {
  colSpan: number;
  loading?: boolean;
  title: string;
  body?: string;
}) {
  if (loading) {
    return (
      <>
        {[0, 1, 2].map((i) => (
          <tr key={i} aria-hidden={i > 0 ? true : undefined}>
            <td colSpan={colSpan}>
              {i === 0 && <span className="sr-only" role="status">{title}</span>}
              <div className="flex items-center gap-4">
                <span className="skeleton h-4 w-1/4" />
                <span className="skeleton h-4 w-1/3 opacity-70" />
                <span className="skeleton h-4 w-1/6 opacity-50" />
              </div>
            </td>
          </tr>
        ))}
      </>
    );
  }
  return (
    <tr>
      <td colSpan={colSpan} className="py-12 text-center">
        <p className="font-semibold text-ink">{title}</p>
        {body && <p className="mx-auto mt-1 max-w-md text-sm text-mist">{body}</p>}
      </td>
    </tr>
  );
}

/** A row of filters and actions above a list. */
export function Toolbar({ children, end }: { children?: React.ReactNode; end?: React.ReactNode }) {
  return (
    <div className="flex flex-wrap items-center gap-3">
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-3">{children}</div>
      {end && <div className="flex flex-wrap items-center gap-2">{end}</div>}
    </div>
  );
}

/** A labelled form field with optional help and error text wired for screen readers. */
export function Field({
  id,
  label,
  help,
  error,
  children,
}: {
  id: string;
  label: string;
  help?: string;
  error?: string | null;
  children: React.ReactNode;
}) {
  return (
    <div>
      <label htmlFor={id} className="block text-sm font-semibold text-ink">
        {label}
      </label>
      <div className="mt-1.5">{children}</div>
      {help && !error && (
        <p id={`${id}-help`} className="mt-1.5 text-xs text-mist">
          {help}
        </p>
      )}
      {error && (
        <p id={`${id}-error`} role="alert" className="mt-1.5 text-xs font-medium text-danger-ink">
          {error}
        </p>
      )}
    </div>
  );
}
