import { ToolCallState } from "../gen/coagent/v1/coagent_pb";
import { describe, expect, it } from "vitest";
import { render } from "../test/render";
import { FoldView, foldWords, type FoldStep } from "./Fold";
import type { Tool } from "./items";

const step = (key: string, ...tools: Tool[]): FoldStep => ({ key, text: "", tools });
const read: Tool = { id: "1", name: "Read", arg: "a.go", state: ToolCallState.COMPLETED };
const bash: Tool = { id: "2", name: "Bash", arg: "make", state: ToolCallState.FAILED };

describe("a closed fold", () => {
  it("counts its steps, tools and errors", () => {
    expect(foldWords([step("a", read)], false)).toEqual({ work: "1 step · 1 tool call", errors: "" });
    expect(foldWords([step("a", read, bash), step("b")], true)).toEqual({
      work: "Working: 2 steps · 2 tool calls",
      errors: "1 failed",
    });
    expect(foldWords([step("a", bash, { ...bash, id: "3" })], false).errors).toBe("2 failed");
  });

  it("shows the latest call only while it is live", () => {
    const steps = [step("a", read), step("b", bash)];
    const live = render(<FoldView steps={steps} owner={7n} live />);
    expect(live).toContain("Bash: make");
    expect(live).toContain("Failed");
    expect(live).not.toContain("a.go");
    expect(render(<FoldView steps={steps} owner={7n} live={false} />)).not.toContain("Bash");
  });
});
