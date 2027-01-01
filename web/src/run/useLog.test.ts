import { clone, create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import { useCallback, useEffect, useRef, useState } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  InputSender, InputState, ListInputsResponseSchema, ListOutputResponseSchema, OutputKind, OutputRowSchema,
  RuntimeState, SessionEventType, TailOutputResponseSchema, ToolCallState, type ListInputsResponse, type OutputRow,
} from "../gen/coagent/v1/coagent_pb";
import { output, sessions } from "../lib/client";
import { matchLocal, settleLocal } from "../lib/send";
import { localMsgs, S, saveLocalMsgs } from "../lib/store";
import { carryUnsent } from "./Composer";
import { useLog, type Log } from "./useLog";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(),
  useCallback: vi.fn(), useEffect: vi.fn(), useRef: vi.fn(), useState: vi.fn(),
}));

let log: Log;
let runtime: RuntimeState | undefined;
let effect: () => void | (() => void);
let cleanup: (() => void) | void;

function open() {
  const hook = useLog(1n);
  cleanup = effect();
  return hook;
}

const row = (id: bigint, sessionId = 1n) => create(OutputRowSchema, { id, sessionId });
const page = (rows: OutputRow[], hasMore = false) => create(ListOutputResponseSchema, { rows, hasMore });

beforeEach(() => {
  vi.useFakeTimers();
  vi.mocked(useCallback).mockImplementation((callback) => callback);
  vi.mocked(useRef).mockImplementation((current) => ({ current }));
  vi.mocked(useEffect).mockImplementation((run) => { effect = run; });
  vi.mocked(useState).mockImplementationOnce(() => [0, vi.fn()]).mockImplementationOnce((initial?: unknown) => {
    log = initial as Log;
    return [log, (update: unknown) => { log = (update as (held: Log) => Log)(log); }];
  }).mockImplementationOnce(() => [runtime, (value: unknown) => { runtime = value as RuntimeState | undefined; }]);
  vi.spyOn(sessions, "listInputs").mockResolvedValue(create(ListInputsResponseSchema, { inputs: [{ id: 1n }] }));
});

afterEach(() => {
  cleanup?.();
  cleanup = undefined;
  runtime = undefined;
  S.hint.clear();
  localStorage.clear();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it("keeps only the addressed run and closes the tail at its first replacement row", async () => {
  const read = vi.spyOn(output, "listOutput").mockResolvedValue(page([row(10n)]));
  const closed = vi.fn();
  const tooFar = vi.fn();
  const tail = vi.spyOn(output, "tailOutput").mockImplementation(async function* () {
    try {
      yield create(TailOutputResponseSchema, { event: { case: "state", value: { state: RuntimeState.RUNNING } } });
      yield create(TailOutputResponseSchema, { event: { case: "output", value: row(11n) } });
      yield create(TailOutputResponseSchema, { event: { case: "output", value: row(12n, 2n) } });
      tooFar();
      yield create(TailOutputResponseSchema, { event: { case: "output", value: row(13n, 2n) } });
    } finally {
      closed();
    }
  });
  open();
  expect(log).toHaveProperty("next", 0n);
  await vi.advanceTimersByTimeAsync(0);
  expect(log.rows.map((r) => [r.id, r.sessionId])).toEqual([[10n, 1n], [11n, 1n]]);
  expect(log).toMatchObject({ next: 2n, ended: true, loading: false });
  expect(log.inputs.map((input) => input.id)).toEqual([1n]);
  expect(runtime).toBeUndefined();
  expect(closed).toHaveBeenCalledOnce();
  expect(tooFar).not.toHaveBeenCalled();
  expect(tail).toHaveBeenCalledExactlyOnceWith({ sessionId: 1n, afterId: 10n }, expect.anything());
  expect(read).toHaveBeenCalledOnce();
  expect(sessions.listInputs).toHaveBeenCalledTimes(2);
  expect(sessions.listInputs).toHaveBeenLastCalledWith({ sessionId: 1n, limit: 100 }, expect.anything());
});

it("reads the cleared run's final inputs before reporting its replacement", async () => {
  let finish!: (value: ListInputsResponse) => void;
  vi.mocked(sessions.listInputs).mockResolvedValueOnce(create(ListInputsResponseSchema))
    .mockImplementationOnce(() => new Promise((resolve) => { finish = resolve; }));
  vi.spyOn(output, "listOutput").mockResolvedValue(page([row(10n)]));
  vi.spyOn(output, "tailOutput").mockImplementation(async function* () {
    yield create(TailOutputResponseSchema, { event: { case: "output", value: row(11n, 2n) } });
  });
  open();
  await vi.advanceTimersByTimeAsync(0);
  expect(sessions.listInputs).toHaveBeenCalledTimes(2);
  expect(sessions.listInputs).toHaveBeenLastCalledWith({ sessionId: 1n, limit: 100 }, expect.anything());
  expect(log.next).toBe(0n);
  finish(create(ListInputsResponseSchema, { inputs: [{ id: 2n, text: "Taken before clear" }] }));
  await vi.advanceTimersByTimeAsync(0);
  expect(log.inputs.map((input) => input.text)).toContain("Taken before clear");
  expect(log).toMatchObject({ next: 2n, ended: true });
});

it("retries the final inputs through the tail's backoff and settles an accepted send before carrying", async () => {
  const at = Date.now();
  const text = "Taken before clear";
  saveLocalMsgs("1", [{ ikey: "accepted", text, status: "failed", error: "Response lost", at, after: "10" }]);
  vi.mocked(sessions.listInputs).mockResolvedValueOnce(create(ListInputsResponseSchema))
    .mockRejectedValueOnce(new Error("Final inputs unavailable"))
    .mockResolvedValueOnce(create(ListInputsResponseSchema, {
      inputs: [{ id: 2n, text, sender: InputSender.HUMAN, receivedAt: timestampFromDate(new Date(at)) }],
    }));
  vi.spyOn(output, "listOutput").mockResolvedValue(page([row(10n)]));
  const tail = vi.spyOn(output, "tailOutput").mockImplementation(async function* () {
    yield create(TailOutputResponseSchema, { event: { case: "output", value: row(11n, 2n) } });
  });
  open();
  await vi.advanceTimersByTimeAsync(0);
  expect(sessions.listInputs).toHaveBeenCalledTimes(2);
  expect(log).toMatchObject({ next: 0n, ended: false });
  await vi.advanceTimersByTimeAsync(999);
  expect(log.next).toBe(0n);
  expect(tail).toHaveBeenCalledOnce();
  await vi.advanceTimersByTimeAsync(1);
  expect(tail).toHaveBeenNthCalledWith(2, { sessionId: 1n, afterId: 10n }, expect.anything());
  expect(sessions.listInputs).toHaveBeenCalledTimes(3);
  expect(log).toMatchObject({ next: 2n, ended: true });
  settleLocal("1", matchLocal(log.inputs, localMsgs("1")));
  expect(carryUnsent("1", "2")).toBe(true);
  expect(localMsgs("1")).toEqual([]);
  expect(localMsgs("2")).toEqual([]);
});

it("drops a hint read that answers after the final inputs", async () => {
  let replace!: () => void;
  let finishHint!: (value: ListInputsResponse) => void;
  const pending = create(ListInputsResponseSchema, { inputs: [{ id: 1n, state: InputState.PENDING }] });
  const handled = create(ListInputsResponseSchema, { inputs: [{ id: 1n, state: InputState.HANDLED }] });
  vi.mocked(sessions.listInputs).mockResolvedValueOnce(pending)
    .mockImplementationOnce(() => new Promise((resolve) => { finishHint = resolve; }))
    .mockResolvedValueOnce(handled);
  vi.spyOn(output, "listOutput").mockResolvedValue(page([row(10n)]));
  vi.spyOn(output, "tailOutput").mockImplementation(async function* () {
    await new Promise<void>((resolve) => { replace = resolve; });
    yield create(TailOutputResponseSchema, { event: { case: "output", value: row(11n, 2n) } });
  });
  open();
  await vi.advanceTimersByTimeAsync(0);
  S.hint.get("1")?.forEach((hint) => hint(SessionEventType.ACTIVITY));
  await vi.advanceTimersByTimeAsync(250);
  expect(sessions.listInputs).toHaveBeenCalledTimes(2);
  replace();
  await vi.advanceTimersByTimeAsync(0);
  expect(log.next).toBe(2n);
  expect(log.inputs[0].state).toBe(InputState.HANDLED);
  finishHint(pending);
  await vi.advanceTimersByTimeAsync(0);
  expect(log.inputs[0].state).toBe(InputState.HANDLED);
  S.hint.get("1")?.forEach((hint) => hint(SessionEventType.ACTIVITY));
  await vi.advanceTimersByTimeAsync(250);
  expect(sessions.listInputs).toHaveBeenCalledTimes(3);
});

it("stops reading an address whose first read was refused, including later hints", async () => {
  const read = vi.spyOn(output, "listOutput").mockRejectedValue(new ConnectError("No such run", Code.FailedPrecondition));
  const tail = vi.spyOn(output, "tailOutput");
  open();
  await vi.advanceTimersByTimeAsync(0);
  S.hint.get("1")?.forEach((hint) => hint(SessionEventType.ACTIVITY));
  await vi.advanceTimersByTimeAsync(1000);
  expect(log).toMatchObject({ loading: false, error: "No such run", missing: true });
  expect(read).toHaveBeenCalledOnce();
  expect(sessions.listInputs).toHaveBeenCalledOnce();
  expect(tail).not.toHaveBeenCalled();
});

it("keeps a final first-read error distinct from a missing session", async () => {
  vi.spyOn(output, "listOutput").mockRejectedValue(new ConnectError("Read interrupted", Code.DeadlineExceeded));
  const tail = vi.spyOn(output, "tailOutput");
  open();
  await vi.advanceTimersByTimeAsync(0);
  expect(log).toMatchObject({ loading: false, error: "Read interrupted", missing: false });
  expect(tail).not.toHaveBeenCalled();
});

it.each([Code.Unavailable, Code.Internal])("tries a passing first-read error again, by itself or at once (%s)", async (code) => {
  const read = vi.spyOn(output, "listOutput").mockRejectedValueOnce(new ConnectError("restarting", code))
    .mockRejectedValueOnce(new ConnectError("restarting", code)).mockResolvedValue(page([row(10n)]));
  const tail = vi.spyOn(output, "tailOutput").mockImplementation(async function* () {
    yield create(TailOutputResponseSchema, { event: { case: "output", value: row(11n) } });
  });
  const hook = open();
  await vi.advanceTimersByTimeAsync(999);
  expect(read).toHaveBeenCalledOnce();
  // Still loading: a page that took this for the read log would miss where the unread output begins.
  expect(log).toMatchObject({ loading: true, error: "Cannot load the conversation: restarting. Trying again…" });
  await vi.advanceTimersByTimeAsync(1);
  expect(read).toHaveBeenCalledTimes(2);
  expect(tail).not.toHaveBeenCalled();
  hook.retry();
  await vi.advanceTimersByTimeAsync(0);
  expect(read).toHaveBeenCalledTimes(3);
  expect(log).toMatchObject({ loading: false, error: null });
  expect(log.rows.map((r) => r.id)).toEqual([10n, 11n]);
});

it("clears an Earlier error on retry and still pages the addressed run after replacement", async () => {
  const read = vi.spyOn(output, "listOutput")
    .mockResolvedValueOnce(page([row(10n)], true))
    .mockRejectedValueOnce(new Error("earlier unavailable"))
    .mockResolvedValueOnce(page([row(9n)]));
  vi.spyOn(output, "tailOutput").mockImplementation(async function* () {
    yield create(TailOutputResponseSchema, { event: { case: "output", value: row(11n, 2n) } });
  });
  const hook = open();
  await vi.advanceTimersByTimeAsync(0);
  hook.loadEarlier();
  await vi.advanceTimersByTimeAsync(0);
  expect(log.error).toBe("earlier unavailable");
  hook.loadEarlier();
  expect(log.error).toBeNull();
  await vi.advanceTimersByTimeAsync(0);
  expect(log.rows.map((r) => r.id)).toEqual([9n, 10n]);
  expect(log.breaks).toEqual(new Set([10n]));
  expect(log).toMatchObject({ next: 2n, ended: true, earlier: false, loadingEarlier: false });
  expect(read).toHaveBeenLastCalledWith({ sessionId: 1n, beforeId: 10n, limit: 100 }, expect.anything());
});

it.each([
  { what: "later work", sessionId: 1n, next: 0n },
  { what: "replacement", sessionId: 2n, next: 2n },
])("re-reads unfinished tool calls when $what arrives", async ({ sessionId, next }) => {
  const pending = create(OutputRowSchema, {
    id: 10n, sessionId: 1n, kind: OutputKind.STEP, toolCalls: [{ id: "call", state: ToolCallState.PENDING }],
  });
  const done = clone(OutputRowSchema, pending);
  done.toolCalls[0].state = ToolCallState.FAILED;
  const read = vi.spyOn(output, "listOutput").mockResolvedValueOnce(page([pending])).mockResolvedValueOnce(page([done]));
  vi.spyOn(output, "tailOutput").mockImplementation(async function* () {
    yield create(TailOutputResponseSchema, {
      event: { case: "output", value: create(OutputRowSchema, { id: 11n, sessionId, kind: OutputKind.ANSWER }) },
    });
  });
  open();
  await vi.advanceTimersByTimeAsync(0);
  expect(log.rows[0].toolCalls[0].state).toBe(ToolCallState.FAILED);
  expect(log).toMatchObject({ ended: true, next });
  expect(read).toHaveBeenLastCalledWith({ sessionId: 1n, afterId: 9n, limit: 1 }, expect.anything());
});
