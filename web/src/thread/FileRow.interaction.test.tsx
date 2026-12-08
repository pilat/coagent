import { create } from "@bufbuild/protobuf";
import { Children, isValidElement, useRef, useState, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it, vi } from "vitest";
import { GetOutputFileResponseSchema, OutputRowSchema, type GetOutputFileResponse } from "../gen/coagent/v1/coagent_pb";
import { outputFiles } from "../lib/client";
import { FileRow } from "./FileRow";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useState: vi.fn(), useRef: vi.fn(),
}));

afterEach(() => {
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.resetAllMocks();
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}

type Button = { disabled: boolean; onClick: () => void };

function button(node: ReactNode): Button | undefined {
  if (!isValidElement<{ children?: ReactNode } & Partial<Button>>(node)) return undefined;
  if (node.type === "button") return node.props as Button;
  for (const child of Children.toArray(node.props.children)) {
    const found = button(child);
    if (found) return found;
  }
  return undefined;
}

it("ignores duplicate download clicks and clears a later-part error when retry begins", async () => {
  vi.useFakeTimers();
  const slots: unknown[] = [];
  let cursor = 0;
  vi.mocked(useState).mockImplementation((initial?: unknown) => {
    const index = cursor++;
    if (!(index in slots)) slots[index] = initial;
    return [slots[index], (next: unknown) => { slots[index] = next; }];
  });
  vi.mocked(useRef).mockReturnValue({ current: false });
  const row = create(OutputRowSchema, {
    id: 42n, sessionId: 7n, file: { path: "/sent-files/report_.pdf", sizeBytes: 5n },
  });
  const draw = () => {
    cursor = 0;
    return FileRow({ row, at: "", name: "report_.pdf" });
  };
  const click = () => {
    const target = button(draw());
    expect(target).toBeDefined();
    target!.onClick();
  };
  const first = deferred<GetOutputFileResponse>();
  const later = deferred<GetOutputFileResponse>();
  const retry = deferred<GetOutputFileResponse>();
  const read = vi.spyOn(outputFiles, "getOutputFile")
    .mockReturnValueOnce(first.promise)
    .mockReturnValueOnce(later.promise)
    .mockReturnValueOnce(retry.promise);
  const link = { href: "", download: "", click: vi.fn(), remove: vi.fn() };
  vi.stubGlobal("document", { createElement: vi.fn(() => link), body: { append: vi.fn() } });
  const save = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:sent-file");
  vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});

  const initialClick = button(draw())!.onClick;
  initialClick();
  initialClick();
  expect(read).toHaveBeenCalledTimes(1);
  expect(read.mock.calls[0][0]).toEqual({ sessionId: 7n, outputId: 42n, offset: 0n, maxBytes: 1048576 });
  expect(button(draw())?.disabled).toBe(true);
  first.resolve(create(GetOutputFileResponseSchema, { content: new Uint8Array([1, 2]), omittedBytes: 3n }));
  await vi.advanceTimersByTimeAsync(0);
  expect(read).toHaveBeenCalledTimes(2);
  expect(read.mock.calls[1][0].offset).toBe(2n);
  click();
  expect(read).toHaveBeenCalledTimes(2);
  expect(renderToStaticMarkup(draw())).toContain("2 bytes / 5 bytes");

  later.reject(new Error("second chunk failed"));
  await vi.advanceTimersByTimeAsync(0);
  const failed = renderToStaticMarkup(draw());
  expect(failed).toContain('role="alert">second chunk failed');
  expect(failed).toContain("Download</button>");
  expect(button(draw())?.disabled).toBe(false);
  expect(save).not.toHaveBeenCalled();
  expect(link.click).not.toHaveBeenCalled();

  click();
  expect(read).toHaveBeenCalledTimes(3);
  expect(read.mock.calls[2][0].offset).toBe(0n);
  expect(renderToStaticMarkup(draw())).not.toContain('role="alert"');
  expect(button(draw())?.disabled).toBe(true);
  expect(save).not.toHaveBeenCalled();
  retry.resolve(create(GetOutputFileResponseSchema, { content: new Uint8Array([9, 8, 7]), omittedBytes: 0n }));
  await vi.advanceTimersByTimeAsync(0);
  expect(button(draw())?.disabled).toBe(false);
  expect(save).toHaveBeenCalledTimes(1);
  expect(link.download).toBe("report_.pdf");
  expect(link.click).toHaveBeenCalledTimes(1);
  expect(new Uint8Array(await (save.mock.calls[0][0] as Blob).arrayBuffer())).toEqual(new Uint8Array([9, 8, 7]));
});
