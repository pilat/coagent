import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { SlashCommandSchema } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import { Suggestions } from "./Suggestions";

it("keeps skill descriptions on one line and makes the full description available", () => {
  const description = "Description words. ".repeat(30);
  const html = render(<Suggestions groups={{ commands: [], skills: [create(SlashCommandSchema, { text: "/skill sample", description })] }} active={0} onHighlight={() => {}} onAccept={() => {}} />);
  expect(html).toContain(`title="${description}"`);
  expect(html).toContain('data-truncate="end"');
});
