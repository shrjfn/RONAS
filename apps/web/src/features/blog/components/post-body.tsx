import type { Block } from "../content/types";

/*
  The block renderer.

  Article content is structured data, not markup, so nothing here is injected as
  HTML — there is no `dangerouslySetInnerHTML` anywhere in the blog and no
  sanitiser to keep correct. The trade is that the set of forms an author can
  use is fixed, which is also how the typography stays consistent.

  Everything is spaced with logical properties so the column mirrors cleanly
  under `dir="rtl"`.
*/

function Paragraph({ text, lede }: { text: string; lede: boolean }) {
  return (
    <p
      className={
        lede
          ? "text-lg leading-[1.85] text-ink sm:text-xl sm:leading-[1.8]"
          : "text-[1.0625rem] leading-[1.9] text-mist"
      }
    >
      {text}
    </p>
  );
}

export function PostBody({ body }: { body: Block[] }) {
  // The opening paragraph is set as a lede — larger, in the heading ink — which
  // gives the article a way in without needing a separate standfirst field.
  const firstParagraph = body.findIndex((block) => block.type === "p");

  return (
    <div className="space-y-6">
      {body.map((block, i) => {
        switch (block.type) {
          case "p":
            return <Paragraph key={i} text={block.text} lede={i === firstParagraph} />;

          case "h2":
            return (
              <h2 key={i} className="display pt-8 text-2xl text-ink sm:text-[1.75rem]">
                {block.text}
              </h2>
            );

          case "list":
            return (
              <ul key={i} className="space-y-3.5 ps-1">
                {block.items.map((item, j) => (
                  <li key={j} className="flex gap-3.5">
                    <span
                      aria-hidden
                      className="mt-[0.7em] h-1.5 w-1.5 shrink-0 rounded-full bg-brand-tint-deep"
                    />
                    <span className="text-[1.0625rem] leading-[1.9] text-mist">{item}</span>
                  </li>
                ))}
              </ul>
            );

          case "quote":
            return (
              <blockquote key={i} className="border-s-2 border-brand-tint-deep py-1 ps-6">
                <p className="pull-quote text-xl leading-[1.7] text-ink sm:text-2xl">
                  {block.text}
                </p>
                {block.by ? (
                  <footer className="mt-3 text-sm text-brand-deep">{block.by}</footer>
                ) : null}
              </blockquote>
            );

          case "callout":
            return (
              <aside
                key={i}
                className="rounded-card border border-line bg-brand-wash p-6 sm:p-7"
              >
                <p className="display text-lg text-ink">{block.title}</p>
                <p className="mt-2 text-[0.9375rem] leading-[1.85] text-mist">{block.text}</p>
              </aside>
            );
        }
      })}
    </div>
  );
}
