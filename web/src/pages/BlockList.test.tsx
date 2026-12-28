import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { PipelineSchema } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import { BlockList } from "./BlockList";

it("keeps the server's block order and names unspecified values", () => {
  const pipeline = create(PipelineSchema, { blocks: [{ model: "second" }, { model: "first" }] });
  const html = render(<BlockList pipeline={pipeline} />);
  expect(html.indexOf("second")).toBeLessThan(html.indexOf("first"));
  expect(html.match(/Unknown block/g)).toHaveLength(2);
  expect(html.match(/unknown start/g)).toHaveLength(2);
});

it("does not invent a block for an absent or empty pipeline", () => {
  for (const pipeline of [undefined, create(PipelineSchema)]) {
    const html = render(<BlockList pipeline={pipeline} />);
    expect(html).not.toContain("<li");
    expect(html).not.toContain("no model configured");
  }
});
