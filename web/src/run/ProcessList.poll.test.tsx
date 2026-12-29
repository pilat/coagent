import { create } from "@bufbuild/protobuf";
import { useEffect, type DependencyList } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { GetSessionStatusResponseSchema, type GetSessionStatusResponse, ListBackgroundProcessesResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { render } from "../test/render";
import { ProcessList, useProcesses } from "./ProcessList";
import { RunContext } from "./RunContext";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useEffect: vi.fn() }));
let last: DependencyList | undefined;
let effect: (() => void | (() => void)) | undefined;
let cleanup: (() => void) | void;
beforeEach(() => {
  vi.useFakeTimers();
  vi.mocked(useEffect).mockImplementation((next, deps) => {
    if (typeof deps?.[0] !== "bigint") return;
    if (!last || deps.some((value, i) => value !== last![i])) effect = next;
    last = deps;
  });
});
afterEach(() => {
  cleanup?.();
  cleanup = undefined;
  effect = undefined;
  last = undefined;
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
});
function Processes({ live, status }: { live: boolean; status: GetSessionStatusResponse }) {
  return <ProcessList {...useProcesses(1n, status, live, !live)} />;
}

function open(live: boolean) {
  const status = create(GetSessionStatusResponseSchema, { backgroundProcesses: [{ id: "process", state: "running" }] });
  render(<RunContext value={{ id: "1", subagents: [], live }}><Processes live={live} status={status} /></RunContext>);
  if (effect) {
    cleanup?.();
    cleanup = effect();
    effect = undefined;
  }
}
it.each(["running", "failure"])("reads an ended run's process list only once on %s", async (result) => {
  const read = vi.spyOn(sessions, "listBackgroundProcesses");
  if (result === "failure") read.mockRejectedValue(new Error("offline"));
  else read.mockResolvedValue(create(ListBackgroundProcessesResponseSchema, { processes: [{ id: "process", state: "running" }] }));
  open(false);
  await vi.advanceTimersByTimeAsync(20000);
  open(false);
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).toHaveBeenCalledTimes(1);
});
it("reads with each live Status reply and has no independent timer", async () => {
  const read = vi.spyOn(sessions, "listBackgroundProcesses").mockResolvedValue(create(ListBackgroundProcessesResponseSchema));
  open(true);
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).toHaveBeenCalledTimes(1);
  open(true);
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).toHaveBeenCalledTimes(2);
});
