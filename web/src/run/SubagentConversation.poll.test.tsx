import { create } from "@bufbuild/protobuf";
import { useEffect, useState } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ListSubagentMessagesResponseSchema, SubagentMessageRole, SubagentMessageSchema, SubagentSchema, SubagentState } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { render } from "../test/render";
import { RunContext } from "./RunContext";
import { SubagentConversation } from "./SubagentConversation";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useEffect: vi.fn(), useState: vi.fn(react.useState) };
});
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
  vi.mocked(useState).mockReturnValueOnce([{ messages: [], hasMore: true }, vi.fn()]);
  const html = render(<RunContext value={{ id: "1", subagents: [subagent], live }}><SubagentConversation subagent={subagent} parent="the run" /></RunContext>);
  expect(/<button[^>]*data-no-anchor="true"[^>]*>.*?Earlier/.test(html)).toBe(true);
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

it("keeps a retained subagent read error out of its conversation's scroll anchor", () => {
  vi.mocked(useState)
    .mockReturnValueOnce([{ messages: [], hasMore: true }, vi.fn()])
    .mockReturnValueOnce([false, vi.fn()])
    .mockReturnValueOnce(["Earlier read failed", vi.fn()]);
  const subagent = create(SubagentSchema, { sessionId: 2n, parentId: 1n });
  const html = render(<SubagentConversation subagent={subagent} parent="the run" />);
  expect(html).toContain("Earlier read failed");
  const alert = html.match(/<div[^>]*role="alert"[^>]*>/)?.[0] ?? "";
  expect(alert.includes('data-no-anchor="true"')).toBe(true);
});

it("keeps a subagent day line and its wrapper out of the conversation's scroll anchor", () => {
  const messages = [43200n, 129600n].map((seconds, i) => create(SubagentMessageSchema, {
    id: BigInt(i + 1),
    role: SubagentMessageRole.ASSISTANT,
    text: `Answer ${i + 1}`,
    createdAt: { seconds, nanos: 0 },
  }));
  vi.mocked(useState).mockReturnValueOnce([{ messages, hasMore: false }, vi.fn()]);
  const subagent = create(SubagentSchema, { sessionId: 2n, parentId: 1n });
  const html = render(<SubagentConversation subagent={subagent} parent="the run" />);
  const day = html.match(/(<div[^>]*>)(<div[^>]*role="separator"[^>]*>)/);
  expect(day?.[1].includes('data-no-anchor="true"')).toBe(true);
  expect(day?.[2].includes('data-no-anchor="true"')).toBe(true);
  expect(html.match(/data-no-anchor="true"/g)).toHaveLength(2);
});
