import { describe, expect, it } from "vitest";
import { MAX_FILE, addFiles, pastedFiles } from "./files";

describe("pastedFiles", () => {
  it.each([
    ["a screenshot", ["Files"], "image.png", "image/png"],
    ["a copied file", ["Files"], "report.pdf", "application/pdf"],
    ["copy image", ["Files", "text/html"], "image.jpg", "image/jpeg"],
  ] as const)("takes %s", (_kind, types, name, type) => {
    const file = new File(["body"], name, { type });
    expect(pastedFiles({ types, files: [file] } as unknown as DataTransfer)).toEqual([file]);
  });

  it("leaves Excel or Word cells as text even beside their image", () => {
    const file = new File(["body"], "cells.png", { type: "image/png" });
    expect(pastedFiles({ types: ["Files", "text/plain", "text/html"], files: [file] } as unknown as DataTransfer)).toEqual([]);
  });
});

describe("addFiles", () => {
  it("takes a file at the bound and reports each file over it", () => {
    const at = { name: "at.bin", size: MAX_FILE } as File;
    const over = { name: "over.bin", size: MAX_FILE + 1 } as File;
    const video = { name: "video.mov", size: 31 * 1024 * 1024 } as File;
    const result = addFiles([at, over, video]);
    expect(result.taken).toEqual([at]);
    expect(result.error).toBe(
      "over.bin is 8.0 MB; the browser can send at most 8.0 MB. Put a bigger file into the project's folder and write its path.\n" +
      "video.mov is 31.0 MB; the browser can send at most 8.0 MB. Put a bigger file into the project's folder and write its path.",
    );
  });
});
