import { expect, it } from "vitest";
import { labelSize } from "../pipeline/ConnectionLine";
import { checkedChange } from "../test/pipeline";
import { placed } from "./pipelineLayout";
import { routes } from "./pipelineRoutes";

it("keeps the accepted acceptance caption and return coordinates", () => {
  const pipeline = placed(checkedChange());
  const drawn = routes(pipeline, labelSize);
  expect(drawn[3]).toEqual({
    points: [{ x: 120, y: 176 }, { x: 120, y: 192 }, { x: 256, y: 192 }, { x: 256, y: 224 }],
    label: { x: 256, y: 192 },
    arrow: "down",
  });
  expect(labelSize(pipeline.connections[3])).toEqual({ width: 178, height: 21 });
  expect(drawn[4]).toEqual({
    points: [{ x: 376, y: 256 }, { x: 404, y: 256 }, { x: 404, y: 144 }, { x: 240, y: 144 }],
    label: { x: 388, y: 200 },
    arrow: "left",
  });
});
