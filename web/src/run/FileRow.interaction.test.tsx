import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { GetOutputFileResponseSchema, type GetOutputFileResponse } from "../gen/coagent/v1/coagent_pb";
import { outputFiles } from "../lib/client";
import { downloadFile } from "../lib/download";
import { render } from "../test/render";
import { FileLine, IDLE, oneAtATime } from "./FileRow";

afterEach(() => {
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((yes, no) => {
    resolve = yes;
    reject = no;
  });
  return { promise, resolve, reject };
}

const part = (bytes: number[], omittedBytes: bigint) =>
  create(GetOutputFileResponseSchema, { content: new Uint8Array(bytes), omittedBytes });

it("ignores duplicate download clicks and clears a later-part error when retry begins", async () => {
  vi.useFakeTimers();
  const first = deferred<GetOutputFileResponse>();
  const later = deferred<GetOutputFileResponse>();
  const retry = deferred<GetOutputFileResponse>();
  const read = vi
    .spyOn(outputFiles, "getOutputFile")
    .mockReturnValueOnce(first.promise)
    .mockReturnValueOnce(later.promise)
    .mockReturnValueOnce(retry.promise);
  const link = { href: "", download: "", click: vi.fn(), remove: vi.fn() };
  vi.stubGlobal("document", { createElement: vi.fn(() => link), body: { append: vi.fn() } });
  const save = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:sent-file");
  vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});

  let state = IDLE;
  const click = oneAtATime(
    (progress) => downloadFile(7n, 42n, "report_.pdf", progress),
    (next) => (state = next),
  );
  const draw = () => render(<FileLine name="report_.pdf" size={5n} at="" state={state} onDownload={() => {}} />);
  const disabled = () => /<button[^>]* disabled=""/.test(draw());

  void click();
  void click();
  expect(read).toHaveBeenCalledTimes(1);
  expect(read.mock.calls[0][0]).toEqual({ sessionId: 7n, outputId: 42n, offset: 0n, maxBytes: 1048576 });
  expect(disabled()).toBe(true);
  first.resolve(part([1, 2], 3n));
  await vi.advanceTimersByTimeAsync(0);
  expect(read).toHaveBeenCalledTimes(2);
  expect(read.mock.calls[1][0].offset).toBe(2n);
  void click();
  expect(read).toHaveBeenCalledTimes(2);
  expect(draw()).toContain("2 bytes / 5 bytes");

  later.reject(new Error("second chunk failed"));
  await vi.advanceTimersByTimeAsync(0);
  expect(draw()).toContain('role="alert"');
  expect(draw()).toContain("second chunk failed");
  expect(draw()).toContain(">Download<");
  expect(disabled()).toBe(false);
  expect(save).not.toHaveBeenCalled();
  expect(link.click).not.toHaveBeenCalled();

  void click();
  expect(read).toHaveBeenCalledTimes(3);
  expect(read.mock.calls[2][0].offset).toBe(0n);
  expect(draw()).not.toContain('role="alert"');
  expect(disabled()).toBe(true);
  expect(save).not.toHaveBeenCalled();
  retry.resolve(part([9, 8, 7], 0n));
  await vi.advanceTimersByTimeAsync(0);
  expect(disabled()).toBe(false);
  expect(save).toHaveBeenCalledTimes(1);
  expect(link.download).toBe("report_.pdf");
  expect(link.click).toHaveBeenCalledTimes(1);
  expect(new Uint8Array(await (save.mock.calls[0][0] as Blob).arrayBuffer())).toEqual(new Uint8Array([9, 8, 7]));
});
