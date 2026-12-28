import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { BlockKind, PipelineSchema, StartCondition } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import { BlockList } from "./BlockList";

it("keeps the server's AI block order and labels their default models", () => {
  const pipeline = create(PipelineSchema, { blocks: [
    { kind: BlockKind.AI, model: "second" },
    { kind: BlockKind.AI, model: "first" },
  ] });
  const html = render(<BlockList pipeline={pipeline} />);
  expect(html.indexOf("second")).toBeLessThan(html.indexOf("first"));
  expect(html.match(/default model\s*<code[^>]*>/g)).toHaveLength(2);
});

it("names unspecified values without claiming a model is missing", () => {
  const html = render(<BlockList pipeline={create(PipelineSchema, { blocks: [{}] })} />);
  expect.soft(html).toContain("Unknown block 0");
  expect.soft(html).toContain("unknown start 0");
  expect.soft(html).not.toContain("no model configured");
});

it("shows unknown kind and start numbers without AI model details", () => {
  const pipeline = create(PipelineSchema, { blocks: [{
    kind: 7 as BlockKind,
    startCondition: 7 as StartCondition,
    model: "future/model",
  }] });
  const html = render(<BlockList pipeline={pipeline} />);
  expect.soft(html).toContain("Unknown block 7");
  expect.soft(html).toContain("unknown start 7");
  expect.soft(html).not.toContain("future/model");
});

it("does not invent a block for an absent or empty pipeline", () => {
  for (const pipeline of [undefined, create(PipelineSchema)]) {
    const html = render(<BlockList pipeline={pipeline} />);
    expect(html).not.toContain("<li");
    expect(html).not.toContain("no model configured");
  }
});
