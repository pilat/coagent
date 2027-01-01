import { expect, it } from "vitest";
import { checkedChange } from "../test/pipeline";
import { references, variables } from "./pipelineData";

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
