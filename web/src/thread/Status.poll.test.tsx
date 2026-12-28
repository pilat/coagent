import { create } from "@bufbuild/protobuf";
import { useEffect } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { GetSessionStatusResponseSchema, ListBackgroundProcessesResponseSchema, ListSubagentsResponseSchema, SessionEventType, SubagentState } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { S } from "../lib/store";
import { useSubagents } from "../Subagents";
import { BackgroundSection, loadProcesses } from "./Processes";
import { useStatus } from "./Status";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useEffect: vi.fn() }));

const cleanups: (() => void)[] = [];

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(100000);
  vi.mocked(useEffect).mockImplementation((effect) => {
    const cleanup = effect();
    if (typeof cleanup === "function") cleanups.push(cleanup);
  });
});

afterEach(() => {
  cleanups.splice(0).reverse().forEach((cleanup) => cleanup());
  S.hint.clear();
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it.each(["root", "subagent", "background"])("re-reads Status while %s work can change without hints", async (kind) => {
  const key = `poll-${kind}`;
  const read = vi.spyOn(sessions, "getSessionStatus").mockResolvedValue(create(GetSessionStatusResponseSchema, {
    backgroundProcesses: kind === "background" ? [{ id: "bgp_01", state: "running" }] : [],
  }));
  if (kind === "subagent") {
    vi.spyOn(sessions, "listSubagents").mockResolvedValue(create(ListSubagentsResponseSchema, {
      subagents: [{ sessionId: 2n, state: SubagentState.QUEUED }],
    }));
    useSubagents(key, 1n, false);
    await vi.advanceTimersByTimeAsync(0);
  }
  useStatus(key, 1n, kind === "root");
  await vi.advanceTimersByTimeAsync(0);
  expect(read).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(4250);
  expect(read).toHaveBeenCalledTimes(2);
});

it("asks nothing about an ended run", async () => {
  const read = vi.spyOn(sessions, "getSessionStatus");
  useStatus("ended", 1n, false, false);
  await vi.advanceTimersByTimeAsync(8000);
  S.hint.get("ended")?.forEach((hint) => hint(SessionEventType.ACTIVITY));
  await vi.advanceTimersByTimeAsync(1000);
  expect(read).not.toHaveBeenCalled();
});

it("keeps background-list reads on Status replies without a separate interval", async () => {
  const read = vi.spyOn(sessions, "listBackgroundProcesses").mockResolvedValue(create(ListBackgroundProcessesResponseSchema, {
    processes: [{ id: "bgp_01", state: "running" }],
  }));
  await loadProcesses("no-list-poll", 1n);
  read.mockClear();
  const status = create(GetSessionStatusResponseSchema, { backgroundProcesses: [{ id: "bgp_01", state: "running" }] });
  const interval = vi.spyOn(window, "setInterval");
  renderToStaticMarkup(<BackgroundSection rootKey="no-list-poll" rootId={1n} status={status} />);
  await vi.advanceTimersByTimeAsync(0);
  expect(read).toHaveBeenCalledTimes(1);
  expect(interval).not.toHaveBeenCalled();
});

it("coalesces hints with polling and stops polling after the last process ends", async () => {
  const at: number[] = [];
  vi.spyOn(sessions, "getSessionStatus").mockImplementation(async () => {
    at.push(Date.now());
    return create(GetSessionStatusResponseSchema, {
      backgroundProcesses: at.length === 1 ? [{ id: "bgp_01", state: "running" }] : [],
    });
  });
  useStatus("poll-stops", 1n, false);
  await vi.advanceTimersByTimeAsync(1000);
  S.hint.get("poll-stops")?.forEach((hint) => hint(SessionEventType.ACTIVITY));
  await vi.advanceTimersByTimeAsync(3250);
  expect(at).toEqual([100000, 104000]);
  await vi.advanceTimersByTimeAsync(8000);
  expect(at).toHaveLength(2);
});

it("reads at mount immediately and waits 250 ms for hints after a quiet time", async () => {
  const read = vi.spyOn(sessions, "getSessionStatus").mockResolvedValue(create(GetSessionStatusResponseSchema));
  useStatus("quiet-hint", 1n, false);
  await vi.advanceTimersByTimeAsync(0);
  expect(read).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(5000);
  S.hint.get("quiet-hint")?.forEach((hint) => hint(SessionEventType.ACTIVITY));
  await vi.advanceTimersByTimeAsync(249);
  expect(read).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(1);
  expect(read).toHaveBeenCalledTimes(2);
});
