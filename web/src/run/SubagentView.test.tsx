import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { SubagentRoundEnd, SubagentSchema, SubagentState } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import { RunContext } from "./RunContext";
import { SubagentList } from "./SubagentList";
import { SubagentView } from "./SubagentView";

const subagents = [
  create(SubagentSchema, { sessionId: 2n, parentId: 1n, depth: 1, description: "inspect", agentType: "explore", model: "local", state: SubagentState.RUNNING }),
  create(SubagentSchema, { sessionId: 3n, parentId: 2n, depth: 2, description: "nested", state: SubagentState.COMPLETED }),
];

it("links what is above a subagent inside the addressed run and names its metadata", () => {
  const html = render(
    <RunContext value={{ id: "1", subagents, live: false }}><SubagentView id="2" error="" /></RunContext>,
  );
  for (const word of ["inspect", "explore", "local", "You cannot message a subagent."]) expect(html).toContain(word);
  expect(html).toMatch(/<a[^>]*href="#\/sessions\/1"[^>]*>Write to the session</);
  const child = render(<RunContext value={{ id: "1", subagents, live: false }}><SubagentView id="3" error="" /></RunContext>);
  expect(child).toContain('aria-label="Above in the session"');
  expect(child).toContain('href="#/sessions/1/subagent/2"');
  expect(child).toContain('href="#/sessions/1"');
});

it("names an unknown subagent and an empty list", () => {
  expect(render(<SubagentView id="unknown" error="" />)).toContain("This session has no such subagent.");
  expect(render(<SubagentList error="" />)).toMatch(/Subagents<\/span><span[^>]*>none</);
});

it("names the last of several rounds, and all of them in the title, even when their messages are not loaded, including reconstructed round zero", () => {
  const subagent = create(SubagentSchema, {
    sessionId: 2n, parentId: 1n,
    rounds: [{ seq: 0n, end: SubagentRoundEnd.UNRECORDED }, { seq: 1n, end: SubagentRoundEnd.COMPLETED }],
  });
  const html = render(<RunContext value={{ id: "1", live: false, subagents: [subagent] }}><SubagentView id="2" error="" /></RunContext>);
  expect(html).toContain("Round 2 of 2, completed");
  expect(html).toContain('title="round 0: end not recorded · round 1: completed"');
});

it("shows a long subagent name as text and leaves its latest call quiet when the run ended", () => {
  const description = "long".repeat(100) + "<script>bad()</script>";
  const list = [create(SubagentSchema, {
    sessionId: 2n, parentId: 1n, state: SubagentState.RUNNING, description,
    latestToolCall: { id: "call", name: "Bash", argument: "live command" },
  })];
  const html = render(<RunContext value={{ id: "1", subagents: list, live: false }}><SubagentList error="" /></RunContext>);
  expect(html).toContain("long".repeat(100));
  expect(html).not.toContain("<script>");
  expect(html).not.toContain("live command");
});
