import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { ConnectionTestSchema } from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../test/pipeline";
import { inputUsers, missingInputs, references, variables } from "./pipelineData";

it("offers a script's whole log first, but not as a variable, and no exit status for an AI", () => {
  const { blocks } = checkedChange();
  const [lint, implement] = references([blocks[1], blocks[0]]);
  expect(lint.items.map(({ text }) => text)).toEqual([
    "{{Lint.log}}",
    "{{Lint}}",
    "{{Lint.errors}}",
    "{{Lint.status}}",
    "{{Lint.json.field}}",
  ]);
  expect(implement.items.map(({ text }) => text)).toEqual(["{{Implement}}", "{{Implement.json.field}}"]);
  expect(variables([blocks[1]]).map(({ text }) => text)).toEqual([
    "COAGENT_BLOCK_LINT",
    "COAGENT_BLOCK_LINT_ERRORS",
    "COAGENT_BLOCK_LINT_STATUS",
  ]);
});

it("lists missing template names once, followed by unmatched script names", () => {
  const pipeline = checkedChange();
  pipeline.inputs[0].name = "release-branch";
  pipeline.blocks[0].ai!.message = "{{input.task}} {{input.release-branch}} {{input.release_branch}} {{task}}";
  pipeline.blocks[0].ai!.instructions = "{{ input.task.json.field }} {{input.more work}}";
  pipeline.blocks[1].script = "echo ${COAGENT_INPUT_TASK} $COAGENT_INPUT_LOCAL $COAGENT_INPUT_RELEASE_BRANCH";
  pipeline.connections[3].test = create(ConnectionTestSchema, { value: "{{input.task}} {{input.build}}" });
  expect(missingInputs(pipeline)).toEqual(["task", "release_branch", "build", "LOCAL"]);
  expect(inputUsers(pipeline, "task")).toContain("Lint");
  expect(inputUsers(pipeline, "more work")).toEqual([]);
});

it.each(["release branch", "RELEASE-BRANCH"])("only the declared input %s owns the script variable", (name) => {
  const pipeline = checkedChange();
  pipeline.inputs[0].name = name;
  pipeline.blocks[0].ai!.message = "{{input.release-branch}}";
  pipeline.blocks[1].script = "echo $COAGENT_INPUT_RELEASE_BRANCH";
  expect(missingInputs(pipeline)).toContain("release-branch");
  expect(inputUsers(pipeline, "release-branch")).toEqual(["Implement"]);
  expect(inputUsers(pipeline, name)).toEqual(["Lint"]);
});
