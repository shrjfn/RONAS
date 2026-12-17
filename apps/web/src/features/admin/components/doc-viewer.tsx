import { getTranslations } from "next-intl/server";
import { AdminPageHeader } from "./admin-ui";
import { DocFrame } from "./doc-frame";

/**
 * Renders a static export from public/docs inside the admin shell, so the
 * sidebar stays alongside while reading. The document flows as part of the
 * page rather than sitting in a scroll pane of its own. `section` deep-links
 * to an anchor in the document; it is validated by the route before it gets
 * here.
 */
export async function DocViewer({
  title,
  src,
  section,
  fill,
  eyebrow,
  description,
  back,
}: {
  title: string;
  src: string;
  section?: string;
  /** Set for documents that are an app in their own right — see DocFrame. */
  fill?: boolean;
  eyebrow?: string;
  description?: string;
  /** A way back to where the document was opened from, shown beside the title. */
  back?: React.ReactNode;
}) {
  const t = await getTranslations("Admin");

  return (
    <div className="space-y-6">
      <AdminPageHeader
        eyebrow={eyebrow}
        title={title}
        description={description}
        actions={
          <>
            {back}
            <a
              href={src}
              target="_blank"
              rel="noopener"
              className="btn btn-secondary inline-flex min-h-11 items-center px-4 text-sm"
            >
              {t("openInNewTab")}
            </a>
          </>
        }
      />
      <div className="card overflow-hidden">
        <DocFrame src={src} title={title} section={section} fill={fill} />
      </div>
    </div>
  );
}
