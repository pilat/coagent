import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { PositionSchema } from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../test/pipeline";
import { PITCH, placed } from "./pipelineLayout";

it("keeps shared stored places and puts a new block below its source on a free spot", () => {
  const pipeline = checkedChange();
  const source = create(PositionSchema, { x: 48, y: 80 });
  const below = create(PositionSchema, { x: source.x, y: source.y + PITCH.y });
  pipeline.blocks[0].position = source;
  pipeline.blocks[1].position = source;
  pipeline.blocks[2].position = below;
  const drawing = placed(pipeline);
  expect(drawing.blocks.slice(0, 3).map((block) => block.position)).toEqual([source, source, below]);
  expect(drawing.blocks[3].position).toMatchObject({ x: below.x + PITCH.x, y: below.y });
  expect(pipeline.blocks[3].position).toBeUndefined();
});
