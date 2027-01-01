import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { SubagentSchema, SubagentState, ToolCallState, type Subagent } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import { Call } from "./Call";
import type { Tool } from "./items";
import { OpenCalls } from "./openCalls";
import { RunContext } from "./RunContext";

const bash: Tool = { id: "call", name: "Bash", arg: "make", state: ToolCallState.COMPLETED };

function draw(lines: Tool[], { live = true, owner = 1n, subagents = [] as Subagent[], open = [] as string[] } = {}) {
  return render(
    <RunContext value={{ id: "1", live, subagents }}>
      <OpenCalls value={{ open: new Set(open), addressed: "", toggle: () => {} }}>
        <Call lines={lines} owner={owner} />
      </OpenCalls>
    </RunContext>,
  );
}

function badge(state: ToolCallState, live: boolean, owner = 1n, subagents: Subagent[] = []) {
  const html = draw([{ ...bash, state }], { live, owner, subagents });
  return {
    tone: html.match(/data-tone="([^"]+)"/)?.[1],
    word: html.match(/data-tone="[^"]+"[^>]*>([^<]+)</)?.[1],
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
  expect(draw([bash], { live: false })).toMatch(/role="img" aria-label="Done"/);
});

it("is a closed row with its tool, argument and address, and opens under the row", () => {
  const closed = draw([bash]);
  expect(closed).toContain('aria-expanded="false"');
  expect(closed).toContain('title="Bash: make"');
  expect(closed).toContain('href="#/sessions/1/call/1/call"');
  expect(closed).not.toContain("Loading the call…");
  const opened = draw([bash], { open: ["1/call"] });
  expect(opened).toContain('aria-expanded="true"');
  expect(opened.indexOf("Loading the call…")).toBeGreaterThan(opened.indexOf("</button>"));
});

it("opens the lines of a batch as one call", () => {
  const html = draw([bash, { ...bash, name: "Read", arg: "file" }], { open: ["1/call"] });
  expect(html.match(/aria-expanded="true"/g)).toHaveLength(1);
  expect(html.match(/Loading the call…/g)).toHaveLength(1);
  for (const text of ["Bash: make", "Read: file"]) expect(html).toContain(text);
});

it("leads from an open call to the subagent it started", () => {
  const subagent = create(SubagentSchema, { sessionId: 8n, parentId: 1n, taskCallId: "call", description: "inspect" });
  expect(draw([bash], { subagents: [subagent] })).not.toContain("inspect");
  const opened = draw([bash], { subagents: [subagent], open: ["1/call"] });
  expect(opened).toContain('href="#/sessions/1/subagent/8"');
  expect(opened).toContain("inspect");
});

it("keeps long tool names and arguments whole in the title of a row", () => {
  const name = "tool".repeat(100);
  const arg = "argument".repeat(100);
  expect(draw([{ ...bash, name, arg }])).toContain(`title="${name}: ${arg}"`);
});
