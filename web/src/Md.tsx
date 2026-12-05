import Markdown, { type MarkdownToJSX } from "markdown-to-jsx/react";
import { memo, type ReactNode } from "react";

function Pre({ children }: { children?: ReactNode }) {
  // markdown-to-jsx renders a fence as <pre><code class="lang-x">; the demo's block wants a header line.
  let lang = "";
  const kid = children as { props?: { className?: string } } | undefined;
  const cls = kid?.props?.className ?? "";
  const m = cls.match(/lang(?:uage)?-(\S+)/);
  if (m) lang = m[1];
  return (
    <div className="cb">
      {lang ? <div className="cb-h">{lang}</div> : null}
      <pre>{children}</pre>
    </div>
  );
}

function Table({ children }: { children?: ReactNode }) {
  return (
    <div className="tw">
      <table>{children}</table>
    </div>
  );
}

const OPTIONS: MarkdownToJSX.Options = {
  // Raw HTML in agent output stays text: nothing from the log becomes markup.
  disableParsingRawHTML: true,
  ignoreHTMLBlocks: true,
  forceBlock: true,
  overrides: {
    pre: Pre,
    table: Table,
    a: { props: { target: "_blank", rel: "noreferrer noopener" } },
  },
};

export const Md = memo(function Md({ text }: { text: string }) {
  return <Markdown options={OPTIONS}>{text}</Markdown>;
});
