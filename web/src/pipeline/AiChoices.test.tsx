import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { BlockKind, BlockSchema, ModelSchema } from "../gen/coagent/v1/coagent_pb";
import { S } from "../lib/store";
import { render } from "../test/render";
import { AiFields } from "./AiFields";

afterEach(() => {
  S.models = [];
});

it.each([
  { model: "default", effort: "" },
  { model: "one", effort: "default" },
])("renders inherited choices separately from stored values $model/$effort", ({ model, effort }) => {
  S.models = [create(ModelSchema, { id: model, effortLevels: ["low"] })];
  const block = create(BlockSchema, { name: "Work", kind: BlockKind.AI, ai: { model, effort, message: "Work" } });
  expect(() => render(<AiFields block={block} before={[]} onChange={vi.fn()} />)).not.toThrow();
});
