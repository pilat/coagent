import { create } from "@bufbuild/protobuf";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { GetOutputFileResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { outputFiles } from "./client";
import { downloadFile } from "./download";

const reply = (content: number[], omittedBytes: bigint) => create(GetOutputFileResponseSchema, {
  content: new Uint8Array(content), omittedBytes,
});

beforeEach(() => {
  vi.restoreAllMocks();
  vi.useFakeTimers();
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

function saveTarget() {
  const link = { href: "", download: "", click: vi.fn(), remove: vi.fn() };
  const append = vi.fn();
  vi.stubGlobal("document", { createElement: vi.fn(() => link), body: { append } });
  const save = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:sent-file");
  const revoke = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
  return { link, append, save, revoke };
}

describe("downloadFile", () => {
  it("fetches parts in byte order and saves them under the stored name only when complete", async () => {
    const { link, append, save, revoke } = saveTarget();
    const read = vi.spyOn(outputFiles, "getOutputFile")
      .mockResolvedValueOnce(reply([0, 1], 3n))
      .mockResolvedValueOnce(reply([2], 2n))
      .mockResolvedValueOnce(reply([3, 255], 0n));
    const progress = vi.fn();
    await downloadFile(7n, 42n, "report_.pdf", progress);
    expect(read.mock.calls.map(([r]) => r)).toEqual([
      { sessionId: 7n, outputId: 42n, offset: 0n, maxBytes: 1048576 },
      { sessionId: 7n, outputId: 42n, offset: 2n, maxBytes: 1048576 },
      { sessionId: 7n, outputId: 42n, offset: 3n, maxBytes: 1048576 },
    ]);
    expect(progress.mock.calls).toEqual([[2n], [3n], [5n]]);
    expect(save).toHaveBeenCalledTimes(1);
    const blob = save.mock.calls[0][0] as Blob;
    expect(new Uint8Array(await blob.arrayBuffer())).toEqual(new Uint8Array([0, 1, 2, 3, 255]));
    expect(link.download).toBe("report_.pdf");
    expect(link.href).toBe("blob:sent-file");
    expect(append).toHaveBeenCalledWith(link);
    expect(link.click).toHaveBeenCalledTimes(1);
    expect(link.remove).toHaveBeenCalledTimes(1);
    expect(revoke).not.toHaveBeenCalled();
    vi.runAllTimers();
    expect(revoke).toHaveBeenCalledWith("blob:sent-file");
  });

  it("stops on an empty read with bytes remaining and saves nothing", async () => {
    const { link, save } = saveTarget();
    const read = vi.spyOn(outputFiles, "getOutputFile")
      .mockResolvedValueOnce(reply([1, 2], 2n))
      .mockResolvedValueOnce(reply([], 2n));
    await expect(downloadFile(7n, 42n, "report.pdf", () => {})).rejects.toThrow("before the end");
    expect(read).toHaveBeenCalledTimes(2);
    expect(save).not.toHaveBeenCalled();
    expect(link.click).not.toHaveBeenCalled();
  });

  it("saves nothing when a later read fails, and starts again from zero on retry", async () => {
    const { link, save } = saveTarget();
    const read = vi.spyOn(outputFiles, "getOutputFile")
      .mockResolvedValueOnce(reply([1, 2], 2n))
      .mockRejectedValueOnce(new Error("the copy is gone"));
    await expect(downloadFile(7n, 42n, "report.pdf", () => {})).rejects.toThrow("the copy is gone");
    expect(save).not.toHaveBeenCalled();
    expect(link.click).not.toHaveBeenCalled();
    read.mockResolvedValueOnce(reply([9], 0n));
    await downloadFile(7n, 42n, "report.pdf", () => {});
    expect(read.mock.calls[2][0].offset).toBe(0n);
    const blob = save.mock.calls[0][0] as Blob;
    expect(new Uint8Array(await blob.arrayBuffer())).toEqual(new Uint8Array([9]));
  });
});
