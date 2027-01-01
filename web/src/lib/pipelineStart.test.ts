import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { BlockSchema, ConnectionTestSchema } from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../test/pipeline";
import { blankPipeline, examplePipeline } from "./pipelineNew";

it("inputs are renamed wherever they are used", async () => {
  const { renameInput } = await import("./pipelineStart");
  const pipeline = checkedChange();
  const untouched = "{{input}} {{input.status}} {{input.tasker}} {{task}} {{task.status}}";
  pipeline.blocks.push(create(BlockSchema, { name: "input" }), create(BlockSchema, { name: "task" }));
  pipeline.blocks[0].ai!.instructions = `{{ input.task }} ${untouched}`;
  pipeline.blocks[0].ai!.message = "{{input.task.json.key}}";
  pipeline.blocks[1].script = "$COAGENT_INPUT_TASK $COAGENT_INPUT_TASK_MORE $COAGENT_BLOCK_TASK";
  pipeline.connections[1].test = create(ConnectionTestSchema, { value: "{{input.task.status}}" });
  pipeline.schedules.push({ ...pipeline.schedules[0], inputs: { task: "", tasker: "Keep it" } });
  const next = renameInput(pipeline, "task", "what to do");
  expect(next.inputs[0].name).toBe("what to do");
  expect(next.blocks[0].ai?.instructions).toBe(`{{ input.what to do }} ${untouched}`);
  expect(next.blocks[0].ai?.message).toBe("{{input.what to do.json.key}}");
  expect(next.blocks[1].script).toBe("$COAGENT_INPUT_WHAT_TO_DO $COAGENT_INPUT_TASK_MORE $COAGENT_BLOCK_TASK");
  expect(next.blocks.slice(-2).map(({ name }) => name)).toEqual(["input", "task"]);
  expect(next.connections[1].test?.value).toBe("{{input.what to do.status}}");
  expect(next.schedules.map(({ inputs }) => inputs)).toEqual([
    { "what to do": "Solve one issue" },
    { "what to do": "", tasker: "Keep it" },
  ]);
});

it("inputs leave the schedules when they are removed, and get a free name when they are added", async () => {
  const { addInput, removeInput } = await import("./pipelineStart");
  const pipeline = checkedChange();
  const next = removeInput(pipeline, "task");
  expect(next.schedules[0].inputs).toEqual({});
  expect(next.blocks).toEqual(pipeline.blocks);
  expect(next.connections).toEqual(pipeline.connections);
  expect(addInput(addInput(next)).inputs.map(({ name }) => name)).toEqual(["base", "input", "input 2"]);
});

it("starts blank and example pipelines with a required multiline task", () => {
  const blank = blankPipeline("/work/shop");
  const example = examplePipeline("/work/shop");
  for (const pipeline of [blank, example]) {
    expect(pipeline.inputs).toEqual([expect.objectContaining({ name: "task", required: true, multiline: true })]);
  }
  expect(example.name).toBe("Implement check push");
  expect(example.blocks[0].ai?.message).toContain("{{input.task}}");
});
