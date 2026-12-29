import { describe, expect, it } from "vitest";
import { render } from "./test/render";
import { Md } from "./Md";

const html = (text: string) => render(<Md text={text} />);

describe("Md", () => {
  it("drops attributes after a fence's language instead of throwing on them", () => {
    let out = "";
    expect(() => (out = html('```css style="color:red" onclick="x" id="y"\na{}\n```'))).not.toThrow();
    expect(out).toContain('<code class="language-css lang-css">a{}');
    expect(out.slice(out.indexOf("<pre"), out.indexOf("</pre>"))).not.toMatch(/style=|onclick|id="y"/);
  });

  it("links http, https, mailto and in-page anchors", () => {
    expect(html("[a](https://example.com/x)")).toContain('href="https://example.com/x"');
    expect(html("[a](http://example.com)")).toContain('href="http://example.com"');
    expect(html("[a](mailto:me@example.com)")).toContain('href="mailto:me@example.com"');
    expect(html("[a](#notes)")).toContain('href="#notes"');
  });

  it("renders any other scheme as plain text", () => {
    for (const url of ["ms-msdt:/id", "vscode://file/etc/passwd", "file:///etc/passwd", "javascript:alert(1)", "data:image/svg+xml;base64,PHN2Zy8+"]) {
      const out = html(`[label](${url}) and <${url}>`);
      expect(out, url).not.toContain("href");
      expect(out, url).toContain("label");
    }
  });

  it("renders an image with another scheme as its alt text", () => {
    const out = html("![chart](data:image/svg+xml;base64,PHN2Zy8+)");
    expect(out).not.toMatch(/href|src/);
    expect(out).toContain("chart");
  });
});
