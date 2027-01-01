import { fromJson, type JsonValue } from "@bufbuild/protobuf";
import { readFileSync } from "node:fs";
import { expect, it } from "vitest";
import { PipelineSchema } from "../gen/coagent/v1/coagent_pb";
import { isAi } from "./pipeline";
import { connect, removeBlock, savedForm } from "./pipelineEdits";
import { examplePipeline } from "./pipelineNew";

type Fixture = { name: string; before: JsonValue; from: string; to: string; after: JsonValue };

const fixtures: Fixture[] = JSON.parse(readFileSync(new URL("../test/pipelineEditor.json", import.meta.url), "utf8"));

it.each(fixtures)("sends the server-accepted document that $name", ({ before, from, to, after }) => {
  const pipeline = fromJson(PipelineSchema, before);
  const connected = connect(pipeline, from, to).pipeline;
  expect(savedForm(connected)).toEqual(fromJson(PipelineSchema, after));
});

type Removal = { name: string; before: JsonValue; remove: string; after: JsonValue };

const removals: Removal[] = JSON.parse(readFileSync(new URL("../test/pipelineRemoval.json", import.meta.url), "utf8"));

it.each(removals)("sends the server-accepted document that $name", ({ before, remove, after }) => {
  const pipeline = fromJson(PipelineSchema, before);
  expect(savedForm(removeBlock(pipeline, remove))).toEqual(fromJson(PipelineSchema, after));
});

it("sends the server-accepted example once its two scripts are filled in", () => {
  const example = examplePipeline("/work/shop");
  const blocks = example.blocks.map((block) => (isAi(block) ? block : { ...block, script: "true" }));
  const [{ after }] = JSON.parse(readFileSync(new URL("../test/pipelineExample.json", import.meta.url), "utf8"));
  expect(savedForm({ ...example, blocks })).toEqual(fromJson(PipelineSchema, after));
});
