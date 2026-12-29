import Markdown, { type MarkdownToJSX } from "markdown-to-jsx/react";
import { memo, type ReactNode } from "react";
import { Boundary } from "./Boundary";
import { Copy } from "./ui/Values";

function Pre({ children }: { children?: ReactNode }) {
  // markdown-to-jsx renders a fence as <pre><code class="lang-x">text</code></pre>.
  const code = children as { props?: { className?: string; children?: ReactNode } } | undefined;
  const [, lang = ""] = code?.props?.className?.match(/lang(?:uage)?-(\S+)/) ?? [];
  return (
    <div className="cb">
      <div className="cb-h">
        <span>{lang}</span>
        <Copy value={String(code?.props?.children ?? "")} label="Copy the code" />
      </div>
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

// The sanitizer has already dropped any other href; such a link is its text.
function A({ href, title, children }: { href?: string; title?: string; children?: ReactNode }) {
  if (!href) return <>{children}</>;
  if (href.startsWith("#")) return <a href={href} title={title}>{children}</a>;
  return (
    <a href={href} title={title} target="_blank" rel="noreferrer noopener">
      {children}
    </a>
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

// Web and mail links and in-page anchors only: file:, data:, vscode: and other handlers stay text.
function safeUrl(value: string): string | null {
  const v = value.trim();
  return v.startsWith("#") || /^(https?|mailto):/i.test(v) ? v : null;
}

const OPTIONS: MarkdownToJSX.Options = {
  // Raw HTML in agent output stays text: nothing from the log becomes markup.
  disableParsingRawHTML: true,
  ignoreHTMLBlocks: true,
  forceBlock: true,
  sanitizer: safeUrl,
  overrides: {
    pre: Pre,
    code: Code,
    table: Table,
    a: A,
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
