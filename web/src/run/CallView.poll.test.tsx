import { create } from "@bufbuild/protobuf";
import { useEffect } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { GetToolCallResponseSchema, ToolCallState } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { render } from "../test/render";
import { CallView } from "./CallView";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useEffect: vi.fn() }));
const effects: (() => void | (() => void))[] = [];
const cleanups: (() => void)[] = [];
beforeEach(() => {
  vi.useFakeTimers();
  vi.mocked(useEffect).mockImplementation((effect, deps) => {
    if (typeof deps?.[0] === "bigint") effects.push(effect);
  });
});
afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  effects.length = 0;
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
});
it.each(["pending", "failure"])("reads an ended run's call once on %s", async (result) => {
  const read = vi.spyOn(sessions, "getToolCall");
  if (result === "failure") read.mockRejectedValue(new Error("offline"));
  else read.mockResolvedValue(create(GetToolCallResponseSchema, { toolCall: { state: ToolCallState.PENDING } }));
  render(<CallView owner={1n} id="call" live={false} onState={() => {}} />);
  for (const effect of effects.splice(0)) {
    const cleanup = effect();
    if (typeof cleanup === "function") cleanups.push(cleanup);
  }
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).toHaveBeenCalledTimes(1);
});
