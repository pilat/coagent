import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, describe, expect, it } from "vitest";
import { saveLocalMsgs, type LocalMsg } from "../lib/store";
import { YouRow } from "./Rows";

beforeEach(() => localStorage.clear());

describe("input file names in the thread", () => {
  it("updates a local row's browser name from the uploaded path despite its original message prop", () => {
    const original: LocalMsg = {
      ikey: "upload", text: "", at: 0, after: "0", status: "sending",
      files: [{ name: "report?.pdf", size: 12 }],
    };
    saveLocalMsgs("7", [original]);
    const draw = () => renderToStaticMarkup(<YouRow m={original} at="" rootKey="7" sid={7n} />);
    expect(draw()).toContain("report?.pdf · 12 bytes");
    saveLocalMsgs("7", [{
      ...original, files: [{ name: "report?.pdf", size: 12, path: "/input/random/report_.pdf" }],
    }]);
    const uploaded = draw();
    expect(uploaded).toContain("report_.pdf · 12 bytes");
    expect(uploaded).not.toContain("report?.pdf");
    expect(original.files?.[0].path).toBeUndefined();
  });
});
