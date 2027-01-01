import { create, equals } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { BlockKind, PipelineSchema, PositionSchema, TestOperator } from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../test/pipeline";
import { renameBlock, savedForm } from "./pipelineEdits";

it("keeps input references when repairing a reserved block name but renames its script variables", () => {
  const original = renameBlock(checkedChange(), "Lint", "input");
  original.blocks[3].ai!.message = "{{input.task}} {{ input . task }}";
  original.blocks[2].script = "$COAGENT_BLOCK_INPUT ${COAGENT_BLOCK_INPUT_ERRORS} COAGENT_BLOCK_INPUT_STATUS";
  original.connections[2].test = {
    $typeName: "coagent.v1.ConnectionTest",
    value: "{{input.task}}",
    operator: TestOperator.IS,
    against: "{{input.task}}",
  };
  const repaired = renameBlock(original, "input", "Plan");
  expect(repaired.blocks[3].ai!.message).toBe(original.blocks[3].ai!.message);
  expect(repaired.connections[2].test).toEqual(original.connections[2].test);
  expect(repaired.blocks[2].script).toBe("$COAGENT_BLOCK_PLAN ${COAGENT_BLOCK_PLAN_ERRORS} COAGENT_BLOCK_PLAN_STATUS");
});

it("keeps every writable field and absent position after changing only a block name", () => {
  const original = checkedChange();
  original.image = "registry.example.com/team/image:22";
  original.inputs[0].help = "Keep <this> literally\nTwo lines";
  original.schedules[0].paused = true;
  original.schedules[0].inputs.base = "main";
  original.schedules[0].note = "Previous run active";
  original.schedules[0].lastRunId = 12n;
  original.blocks[0].ai!.effort = "high";
  original.blocks[0].ai!.instructions = "Keep {{Lint}} and **text**";
  original.blocks[1].position = create(PositionSchema, { x: 0, y: -8 });
  original.connections[2].test = {
    $typeName: "coagent.v1.ConnectionTest",
    value: "{{Lint.json.count}}",
    operator: TestOperator.IS,
    against: "{{Lint}}",
  };
  const next = savedForm(renameBlock(original, "Push", "Publish"));
  const expected = create(PipelineSchema, original);
  expected.blocks[2].name = "Publish";
  expected.connections[2].to = "Publish";
  expected.workDir = "";
  expected.schedules[0].note = "";
  expected.schedules[0].lastRunId = 0n;
  expect(equals(PipelineSchema, next, expected)).toBe(true);
  expect(next.blocks[0].position).toBeUndefined();
  expect(next.blocks[1].position).toEqual(original.blocks[1].position);
});

it("rewrites parsed references and full environment names without rewriting similar text", () => {
  const original = checkedChange();
  original.blocks.push(
    create(PipelineSchema, {
      blocks: [{ name: "Lint2", kind: BlockKind.BASH, script: "true" }],
    }).blocks[0],
  );
  original.connections.push({ ...original.connections[0], from: "Implement", to: "Lint2" });
  original.connections.push({ ...original.connections[0], from: "Lint2", to: "Lint" });
  original.blocks[3].ai!.message = "{{Lint}} {{ Lint . errors }} {{Lint2}} {{Lint.json.path.0}}";
  original.blocks[3].ai!.instructions = "{{Lint.log}} {{Linter}}";
  original.blocks[2].script = [
    "$COAGENT_BLOCK_LINT ${COAGENT_BLOCK_LINT_ERRORS} COAGENT_BLOCK_LINT_STATUS",
    "$COAGENT_BLOCK_LINT2 COAGENT_BLOCK_LINT_EXTRA xCOAGENT_BLOCK_LINT",
    "{{Lint}}",
  ].join("\n");
  original.connections[2].test = {
    $typeName: "coagent.v1.ConnectionTest",
    value: "{{ Lint . json . path }} {{Lint2}}",
    operator: TestOperator.IS,
    against: "{{Lint}}",
  };
  const renamed = renameBlock(original, "Lint", "Code check");
  expect(renamed.blocks[3].ai!.message).toBe(
    "{{Code check}} {{ Code check . errors }} {{Lint2}} {{Code check.json.path.0}}",
  );
  expect(renamed.blocks[3].ai!.instructions).toBe("{{Lint.log}} {{Linter}}");
  expect(renamed.blocks[2].script).toBe(
    [
      "$COAGENT_BLOCK_CODE_CHECK ${COAGENT_BLOCK_CODE_CHECK_ERRORS} COAGENT_BLOCK_CODE_CHECK_STATUS",
      "$COAGENT_BLOCK_LINT2 COAGENT_BLOCK_LINT_EXTRA xCOAGENT_BLOCK_LINT",
      "{{Lint}}",
    ].join("\n"),
  );
  expect(renamed.connections[2].test!.value).toBe("{{ Code check . json . path }} {{Lint2}}");
  expect(renamed.connections[2].test!.against).toBe("{{Lint}}");
});
