import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { Md } from "./Md";

const html = (text: string) => renderToStaticMarkup(<Md text={text} />);

describe("Md", () => {
  it("drops attributes after a fence's language instead of throwing on them", () => {
    let out = "";
    expect(() => (out = html('```css style="color:red" onclick="x" id="y"\na{}\n```'))).not.toThrow();
    expect(out).toContain('<code class="language-css lang-css">a{}');
    expect(out).not.toMatch(/style=|onclick|id="y"/);
  });
});
