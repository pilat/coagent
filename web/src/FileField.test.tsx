import { useState } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it, vi } from "vitest";
import { FileField } from "./FileField";
import { MAX_FILE } from "./lib/files";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useState: vi.fn() }));

afterEach(() => vi.resetAllMocks());

it("keeps the oversize error and selected files untouched on plain-text paste", () => {
  let selected: File[] = [];
  const onChange = vi.fn((next: File[]) => { selected = next; });
  const setError = vi.fn();
  setError.mockImplementation((next) => vi.mocked(useState).mockReturnValue([next, setError]));
  vi.mocked(useState).mockReturnValue([{ files: selected, text: "" }, setError]);
  const draw = () => FileField({ files: selected, onChange, children: null });
  const preventDefault = vi.fn();
  draw().props.onPaste({
    clipboardData: { types: ["Files"], files: [{ name: "large.mov", size: MAX_FILE + 1 }] },
    preventDefault,
  });
  expect(renderToStaticMarkup(draw())).toContain("large.mov is 8.0 MB");
  onChange.mockClear();
  draw().props.onPaste({ clipboardData: { types: ["text/plain"], files: [] }, preventDefault });
  expect.soft(onChange).not.toHaveBeenCalled();
  expect.soft(renderToStaticMarkup(draw())).toContain("large.mov is 8.0 MB");
  expect(preventDefault).not.toHaveBeenCalled();
});
