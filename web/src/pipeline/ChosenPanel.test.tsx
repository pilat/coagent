import { create } from "@bufbuild/protobuf";
import { expect, it, vi } from "vitest";
import { PipelineProblemSchema } from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { ChosenPanel } from "./ChosenPanel";
import { START_ID } from "./drawing";
import type { PipelineDraft } from "./usePipelineDraft";

function show(selected: string, old: boolean) {
  const problem = create(PipelineProblemSchema, {
    block: selected === START_ID ? "" : "Lint",
    connectionTo: selected === "Lint>Fix" ? "Fix" : "",
    text:
      selected === START_ID
        ? "The image contains whitespace."
        : selected === "Lint>Fix"
          ? "The limit must end this circle."
          : "The program is empty.",
  });
  const pipeline = checkedChange();
  const work = {
    draft: pipeline,
    stored: pipeline,
    problems: [problem],
    problemsOld: old,
    change: vi.fn(),
  } as unknown as PipelineDraft;
  return render(
    <ChosenPanel
      work={work}
      selected={selected}
      fresh={false}
      onSelect={vi.fn()}
      onRemove={vi.fn()}
      onAdd={vi.fn()}
      onInsert={vi.fn()}
      onConnect={vi.fn()}
    />,
  );
}

it.each([
  ["Lint", "The program is empty."],
  [START_ID, "The image contains whitespace."],
  ["Lint>Fix", "The limit must end this circle."],
])("shows current problems in %s and leaves old problems only in the save list", (selected, text) => {
  expect(show(selected, false)).toContain(text);
  expect(show(selected, true)).not.toContain(text);
});
