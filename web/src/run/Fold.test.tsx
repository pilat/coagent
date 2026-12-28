import { describe, expect, it } from "vitest";
import { render } from "../test/render";
import { FoldView, foldWords, type FoldStep } from "./Fold";
import type { Tool } from "./items";

const step = (key: string, ...tools: Tool[]): FoldStep => ({ key, text: "", tools });
const read: Tool = { id: "1", name: "Read", arg: "a.go" };
const bash: Tool = { id: "2", name: "Bash", arg: "make", err: true };

describe("a closed fold", () => {
  it("counts its steps, tools and errors", () => {
    expect(foldWords([step("a", read)], false)).toEqual({ work: "Worked through 1 step · 1 tool", errors: "" });
    expect(foldWords([step("a", read, bash), step("b")], true)).toEqual({
      work: "Working through 2 steps · 2 tools",
      errors: "1 error",
    });
    expect(foldWords([step("a", bash, bash)], false).errors).toBe("2 errors");
  });

  it("shows the latest call only while it is live", () => {
    const steps = [step("a", read), step("b", bash)];
    const live = render(<FoldView steps={steps} owner={7n} live />);
    expect(live).toContain("Bash: make");
    expect(live).not.toContain("a.go");
    expect(render(<FoldView steps={steps} owner={7n} live={false} />)).not.toContain("Bash");
  });
});
