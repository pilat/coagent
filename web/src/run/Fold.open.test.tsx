import { expect, it } from "vitest";
import { ToolCallState } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import { FoldView } from "./Fold";
import { OpenCalls } from "./openCalls";

const steps = [{
  key: "step", at: "12:34", text: "**Think**",
  tools: [{ id: "read", name: "Read", arg: "file", state: ToolCallState.COMPLETED }],
}];

const fold = (...open: string[]) => render(
  <OpenCalls value={{ open: new Set(open), addressed: "", toggle: () => {} }}>
    <FoldView owner={7n} live={false} steps={steps} />
  </OpenCalls>,
);

it("is open while one of its calls is, and shows the step around it", () => {
  const html = fold("7/read");
  expect(html).toContain("12:34");
  expect(html).toContain("<strong>Think</strong>");
  expect(html).toContain('data-call="7/read"');
});

it("stays closed for a call of the same id in another session", () => {
  expect(fold("8/read")).not.toContain("data-call");
});
