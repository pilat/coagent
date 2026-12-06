import Markdown, { type MarkdownToJSX } from "markdown-to-jsx/react";
import { memo, type ReactNode } from "react";
import { Boundary } from "./Boundary";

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

// A fence's info string after the language becomes attributes on <code>; a style string there throws in React.
function Code({ className, children }: { className?: string; children?: ReactNode }) {
  return <code className={className}>{children}</code>;
}

function Table({ children }: { children?: ReactNode }) {
  return (
    <div className="tw">
      <table>{children}</table>
    </div>
  );
}

// A remote image would load from a host the model chose, so an image is a link the reader may follow.
function Img({ alt, src }: { alt?: string; src?: string }) {
  if (!src) return alt ?? null;
  return (
    <a href={src} target="_blank" rel="noreferrer noopener">
      {alt || src}
    </a>
  );
}

const OPTIONS: MarkdownToJSX.Options = {
  // Raw HTML in agent output stays text: nothing from the log becomes markup.
  disableParsingRawHTML: true,
  ignoreHTMLBlocks: true,
  forceBlock: true,
  overrides: {
    pre: Pre,
    code: Code,
    table: Table,
    a: { props: { target: "_blank", rel: "noreferrer noopener" } },
    img: Img,
  },
};

export const Md = memo(function Md({ text }: { text: string }) {
  return (
    <Boundary reset={text} fallback={<div className="md-raw">{text}</div>}>
      <Markdown options={OPTIONS}>{text}</Markdown>
    </Boundary>
  );
});
