import { create } from "@bufbuild/protobuf";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { OutputKind, OutputRowSchema, OutputType } from "../gen/coagent/v1/coagent_pb";
import { OutRow } from "./Rows";

describe("a sent file row", () => {
  it("shows the stored name, size and download button before the notice branch", () => {
    const row = create(OutputRowSchema, {
      id: 42n, sessionId: 7n, type: OutputType.MESSAGE, kind: OutputKind.NOTICE,
      content: "📎 report_.pdf (1.0MB) → /private/sent-files/7/random/report_.pdf",
      file: { path: "/private/sent-files/7/random/report_.pdf", sizeBytes: 1048576n },
    });
    const html = renderToStaticMarkup(<OutRow row={row} at="12:34" />);
    expect(html).toContain("row k-file");
    expect(html).toContain("📎 report_.pdf");
    expect(html).toContain("1.0 MB");
    expect(html).toContain("Download</button>");
    expect(html).toContain("12:34");
    expect(html).not.toContain("/private");
    expect(html).not.toContain("Daemon");
  });

  it("keeps the full long name as text", () => {
    const name = "a".repeat(180) + ".pdf";
    const row = create(OutputRowSchema, {
      type: OutputType.MESSAGE, kind: OutputKind.NOTICE, file: { path: `/sent-files/${name}`, sizeBytes: 12n },
    });
    expect(renderToStaticMarkup(<OutRow row={row} at="" />)).toContain(name);
  });
});
