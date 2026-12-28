import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { create } from "@bufbuild/protobuf";
import { SubagentSchema } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import { FoldView, ToolLine } from "./Fold";
import { RunContext } from "./RunContext";

vi.mock("./Disclosure", () => ({ Disclosure: ({ children }: { children: ReactNode }) => children }));

afterEach(() => { location.hash = ""; });

it("links each opened call to its subagent or call and marks the selected call", () => {
  location.hash = "#/runs/7/call/7/read";
  const subagent = create(SubagentSchema, { sessionId: 8n, parentId: 7n, taskCallId: "task" });
  const html = render(
    <RunContext value={{ id: "7", live: true, subagents: [subagent] }}>
      <FoldView owner={7n} live={false} steps={[{
        key: "step", at: "12:34", text: "**Think**",
        tools: [{ id: "read", name: "Read", arg: "file" }, { id: "task", name: "Task", arg: "inspect" }],
      }]} />
    </RunContext>,
  );
  expect(html).toContain("12:34");
  expect(html).toContain("<strong>Think</strong>");
  expect(html).toMatch(/href="#\/runs\/7\/call\/7\/read"[^>]*aria-current="true"/);
  expect(html).toContain('href="#/runs/7/subagent/8"');
});

it("keeps long tool names and arguments as wrappable text", () => {
  const name = "tool".repeat(100);
  const arg = "argument".repeat(100);
  const html = render(<ToolLine tool={{ id: "call", name, arg }} />);
  expect(html).toContain(name);
  expect(html).toContain(arg);
  expect(html).not.toContain("data-truncate");
});
