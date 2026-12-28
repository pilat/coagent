import { create } from "@bufbuild/protobuf";
import { useEffect } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ListSubagentMessagesResponseSchema, SubagentSchema, SubagentState } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { render } from "../test/render";
import { RunContext } from "./RunContext";
import { SubagentConversation } from "./SubagentConversation";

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

it.each([false, true])("polls a running subagent only while its run is live: %s", async (live) => {
  const read = vi.spyOn(sessions, "listSubagentMessages").mockResolvedValue(create(ListSubagentMessagesResponseSchema));
  const subagent = create(SubagentSchema, { sessionId: 2n, parentId: 1n, state: SubagentState.RUNNING });
  render(<RunContext value={{ id: "1", subagents: [subagent], live }}><SubagentConversation subagent={subagent} parent="the run" /></RunContext>);
  for (const effect of effects.splice(0)) {
    const cleanup = effect();
    if (typeof cleanup === "function") cleanups.push(cleanup);
  }
  await vi.advanceTimersByTimeAsync(12000);
  expect(read).toHaveBeenCalledTimes(live ? 4 : 1);
  cleanups.splice(0).forEach((cleanup) => cleanup());
  await vi.advanceTimersByTimeAsync(8000);
  expect(read).toHaveBeenCalledTimes(live ? 4 : 1);
});
