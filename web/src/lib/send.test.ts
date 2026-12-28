import { create } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { InputSender, SessionInputSchema } from "../gen/coagent/v1/coagent_pb";
import { files, sessions } from "./client";
import { matchLocal, recoverInterruptedUploads, retryLocal, sendLocal } from "./send";
import { localMsgs, saveLocalMsgs, type LocalMsg } from "./store";

const T0 = Date.UTC(2026, 0, 5, 10);
const MIN = 60_000;

const input = (id: bigint, text: string, at: number, sender = InputSender.HUMAN, senderId = "web") =>
  create(SessionInputSchema, { id, text, receivedAt: timestampFromMs(at), sender, senderId });

const sent = (ikey: string, text: string, at: number): LocalMsg => ({ ikey, text, at, after: "0", status: "sent" });

const ids = (m: Map<string, { id: bigint }>) => Object.fromEntries([...m].map(([k, x]) => [k, x.id]));

beforeEach(() => {
  vi.restoreAllMocks();
  vi.useFakeTimers();
  localStorage.clear();
});

afterEach(() => vi.useRealTimers());

describe("matchLocal", () => {
  it("pairs a send with a human input of the same text", () => {
    const got = matchLocal([input(7n, "other", T0), input(8n, "hi", T0)], [sent("a", "hi", T0)]);
    expect(ids(got)).toEqual({ a: 8n });
  });

  it("accepts an input received up to five minutes before the send, not earlier", () => {
    expect(ids(matchLocal([input(7n, "hi", T0 - 4 * MIN)], [sent("a", "hi", T0)]))).toEqual({ a: 7n });
    expect(ids(matchLocal([input(7n, "hi", T0 - 6 * MIN)], [sent("a", "hi", T0)]))).toEqual({});
  });

  it("matches the oldest send first and uses each input once", () => {
    const mine = [sent("late", "ok", T0 + MIN), sent("early", "ok", T0)];
    expect(ids(matchLocal([input(7n, "ok", T0), input(8n, "ok", T0 + MIN)], mine))).toEqual({ early: 7n, late: 8n });
    expect(ids(matchLocal([input(7n, "ok", T0)], mine))).toEqual({ early: 7n });
  });

  it("ignores input from an orchestrator, an app or a schedule", () => {
    const inputs = [InputSender.SESSION, InputSender.APP, InputSender.SCHEDULE].map((s, i) => input(BigInt(i), "hi", T0, s));
    expect(ids(matchLocal(inputs, [sent("a", "hi", T0)]))).toEqual({});
  });

  it("once this client's id is known, ignores the same text from another client", () => {
    const inputs = [input(7n, "hi", T0, InputSender.HUMAN, "telegram"), input(8n, "hi", T0, InputSender.HUMAN, "web")];
    expect(ids(matchLocal(inputs, [sent("a", "hi", T0)]))).toEqual({ a: 7n });
    localStorage.setItem("coagent.self", "web");
    expect(ids(matchLocal(inputs, [sent("a", "hi", T0)]))).toEqual({ a: 8n });
  });

  it("pairs a file-only send", () => {
    const received = input(7n, "", T0);
    received.files = [{ $typeName: "coagent.v1.File", path: "/input/photo.png", sizeBytes: 12n }];
    const mine = { ...sent("a", "", T0), files: [{ name: "photo.png", size: 12, path: "/input/photo.png" }] };
    expect(ids(matchLocal([received], [mine]))).toEqual({ a: 7n });
  });

  it("distinguishes the same text with and without a file", () => {
    const received = input(8n, "hi", T0);
    received.files = [{ $typeName: "coagent.v1.File", path: "/input/report.pdf", sizeBytes: 12n }];
    const withFile = { ...sent("b", "hi", T0), files: [{ name: "report.pdf", size: 12, path: "/input/report.pdf" }] };
    expect(ids(matchLocal([received, input(7n, "hi", T0)], [sent("a", "hi", T0), withFile]))).toEqual({ a: 7n, b: 8n });
  });

  it("pairs a captionless input with its uploaded file rather than an earlier upload in progress", () => {
    const received = input(7n, "", T0 + MIN);
    received.files = [{ $typeName: "coagent.v1.File", path: "/input/second.png", sizeBytes: 12n }];
    const first: LocalMsg = {
      ...sent("first", "", T0), status: "sending", files: [{ name: "first.png", size: 12 }],
    };
    const second: LocalMsg = {
      ...sent("second", "", T0 + MIN), files: [{ name: "second.png", size: 12, path: "/input/second.png" }],
    };
    expect(ids(matchLocal([received], [first, second]))).toEqual({ second: 7n });
  });

  it("requires each file path in the same position", () => {
    const received = input(7n, "", T0);
    received.files = ["/input/first.png", "/input/second.png"].map((path) => ({
      $typeName: "coagent.v1.File", path, sizeBytes: 12n,
    }));
    for (const paths of [
      ["/input/other.png", "/input/second.png"],
      ["/input/second.png", "/input/first.png"],
    ]) {
      const mine: LocalMsg = {
        ...sent("a", "", T0), files: paths.map((path) => ({ name: path.split("/").pop()!, size: 12, path })),
      };
      expect(ids(matchLocal([received], [mine]))).toEqual({});
    }
  });
});

describe("sending input files", () => {
  it("keeps a plain message's stored shape without files", async () => {
    const upload = vi.spyOn(files, "uploadFile");
    const send = vi.spyOn(sessions, "sendInput").mockResolvedValue({} as never);
    const delivering = sendLocal("7", 7n, "hello", 3n);
    expect(localMsgs("7")[0]).not.toHaveProperty("files");
    await delivering;
    expect(localMsgs("7")[0]).toMatchObject({ text: "hello", after: "3", status: "sent" });
    expect(localMsgs("7")[0]).not.toHaveProperty("files");
    expect(upload).not.toHaveBeenCalled();
    expect(send).toHaveBeenCalledWith({
      sessionId: 7n, text: "hello", idempotencyKey: localMsgs("7")[0].ikey, filePaths: [],
    });
  });

  it("uploads before sending and reuses the saved path on retry from the row's first key", async () => {
    const upload = vi.spyOn(files, "uploadFile").mockResolvedValue({ path: "/input/report.pdf" } as never);
    const send = vi.spyOn(sessions, "sendInput").mockRejectedValueOnce(new Error("refused")).mockResolvedValue({} as never);
    const body = new File(["report"], "report.pdf");
    const delivering = sendLocal("7", 7n, "review", 3n, [body]);
    const firstDraw = localMsgs("7")[0];
    expect(firstDraw.files?.[0].path).toBeUndefined();
    expect(send).not.toHaveBeenCalled();
    await delivering;
    expect(upload).toHaveBeenCalledWith({ sessionId: 7n, name: "report.pdf", content: new TextEncoder().encode("report") });
    expect(localMsgs("7")[0]).toMatchObject({ status: "failed", files: [{ path: "/input/report.pdf" }] });
    await retryLocal("7", 7n, firstDraw.ikey);
    expect(upload).toHaveBeenCalledTimes(1);
    expect(send).toHaveBeenNthCalledWith(2, {
      sessionId: 7n, text: "review", idempotencyKey: firstDraw.ikey, filePaths: ["/input/report.pdf"],
    });
    expect(localMsgs("7")[0].status).toBe("sent");
  });

  it("marks an upload cut off by a reload as failed and refuses retry without its bytes", async () => {
    const interrupted: LocalMsg = {
      ...sent("upload", "", T0), status: "sending", files: [{ name: "report.pdf", size: 6 }],
    };
    const text: LocalMsg = { ...sent("text", "hi", T0), status: "sending" };
    const uploaded: LocalMsg = {
      ...sent("uploaded", "", T0), status: "sending", files: [{ name: "done.pdf", size: 4, path: "/input/done.pdf" }],
    };
    saveLocalMsgs("7", [interrupted, text, uploaded]);
    saveLocalMsgs("8", [text]);
    saveLocalMsgs("9", [uploaded]);
    saveLocalMsgs("10", [{ ...interrupted, status: "failed" }]);
    localStorage.setItem("unrelated", "keep");
    const write = vi.spyOn(localStorage, "setItem");
    recoverInterruptedUploads();
    expect(write.mock.calls.map(([key]) => key)).toEqual(["coagent.sent.7"]);
    expect(localMsgs("8")).toEqual([text]);
    expect(localMsgs("9")).toEqual([uploaded]);
    expect(localMsgs("10")).toEqual([{ ...interrupted, status: "failed" }]);
    expect(localMsgs("7")).toEqual([
      { ...interrupted, status: "failed", error: "The file is no longer in this page. Discard this message and add it again." },
      text, uploaded,
    ]);
    const upload = vi.spyOn(files, "uploadFile");
    const send = vi.spyOn(sessions, "sendInput");
    await retryLocal("7", 7n, interrupted.ikey);
    expect(upload).not.toHaveBeenCalled();
    expect(send).not.toHaveBeenCalled();
    expect(localMsgs("7")[0]).toMatchObject({ status: "failed", error: "The file is no longer in this page. Discard this message and add it again." });
    expect(localStorage.getItem("unrelated")).toBe("keep");
  });
});
