import { create } from "@bufbuild/protobuf";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import {
  GetToolCallResponseSchema,
  SubagentSchema,
  SubagentState,
  ToolCallState,
  type Subagent,
} from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import { CallView } from "./CallView";
import { RunContext } from "./RunContext";
import { useRunRead } from "./useRunRead";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useState: vi.fn(react.useState) };
});
vi.mock("./useRunRead", () => ({ useRunRead: vi.fn(() => "") }));

afterEach(() => vi.restoreAllMocks());

function badge(state: ToolCallState, live: boolean, owner = 1n, subagents: Subagent[] = []) {
  const call = create(GetToolCallResponseSchema, { toolCall: { state } });
  vi.mocked(useState).mockReturnValueOnce([call, vi.fn()]);
  const html = render(
    <RunContext value={{ id: "1", live, subagents }}>
      <CallView owner={owner} id="call" live={live} />
    </RunContext>,
  );
  expect(useRunRead).toHaveBeenLastCalledWith(expect.any(Function), [owner, "call"], live);
  return {
    tone: html.match(/data-tone="([^"]+)"/)?.[1],
    word: html.match(/data-tone="[^"]+">([^<]+)</)?.[1],
  };
}

it("draws an ended run's pending call as idle", () => {
  const shown = badge(ToolCallState.PENDING, false);
  expect(shown.tone).toBe("idle");
  expect(shown.word).toBe("No result");
});

it("draws a killed subagent's pending call as idle in a live run", () => {
  const subagent = create(SubagentSchema, { sessionId: 2n, state: SubagentState.KILLED });
  const shown = badge(ToolCallState.PENDING, true, 2n, [subagent]);
  expect(shown.tone).toBe("idle");
  expect(shown.word).toBe("No result");
});

it("draws a live run's pending call as busy", () => {
  expect(badge(ToolCallState.PENDING, true)).toEqual({ tone: "busy", word: "No result" });
});

it.each([SubagentState.QUEUED, SubagentState.RUNNING])("draws an active subagent's pending call as busy: %s", (state) => {
  const subagent = create(SubagentSchema, { sessionId: 2n, state });
  expect(badge(ToolCallState.PENDING, true, 2n, [subagent])).toEqual({ tone: "busy", word: "No result" });
});

it.each([true, false])("draws a pending call of an unlisted subagent as idle: %s", (live) => {
  const shown = badge(ToolCallState.PENDING, live, 2n);
  expect(shown.tone).toBe("idle");
  expect(shown.word).toBe("No result");
});

it("draws an unspecified call state as unknown and idle", () => {
  const shown = badge(ToolCallState.UNSPECIFIED, false);
  expect(shown.word).toBe("Unknown");
  expect(shown.tone).toBe("idle");
});

it("keeps a completed call done and ok", () => {
  expect(badge(ToolCallState.COMPLETED, false)).toEqual({ tone: "ok", word: "Done" });
});
