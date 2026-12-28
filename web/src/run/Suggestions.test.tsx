import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { SlashCommandSchema } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import { Suggestions } from "./Suggestions";

it("keeps skill descriptions on one line and makes the full description available", () => {
  const description = "Description words. ".repeat(30);
  const html = render(<Suggestions groups={{ commands: [], skills: [create(SlashCommandSchema, { text: "/skill sample", description })] }} active={0} onHighlight={() => {}} onAccept={() => {}} />);
  const paragraphs = html.match(/<p\b[^>]*>[^<]*<\/p>/g) ?? [];
  const ownElement = paragraphs.find((element) => element.endsWith(`>${description}</p>`));
  expect(ownElement).toBeDefined();
  expect(ownElement).toContain(`title="${description}"`);
  expect(ownElement).toContain('data-truncate="end"');
});
