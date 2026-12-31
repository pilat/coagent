import { create } from "@bufbuild/protobuf";
import { getNodesBounds, getViewportForBounds, ReactFlow, type FitViewOptions } from "@xyflow/react";
import { beforeEach, expect, it, vi } from "vitest";
import { BlockKind, ConnectionOutcome, PipelineSchema, TestOperator } from "../gen/coagent/v1/coagent_pb";
import { placed } from "../lib/pipelineLayout";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { Canvas } from "./Canvas";
import { labelSize } from "./ConnectionLine";
import { drawnBlocks, drawnConnections } from "./drawing";

const size = vi.hoisted(() => ({ width: 1180, height: 720 }));
vi.mock("@xyflow/react", async (original) => ({
  ...await original<typeof import("@xyflow/react")>(),
  ReactFlow: vi.fn(() => null),
  useReactFlowStoreApi: () => ({ viewportStore: { getState: () => size } }),
}));

beforeEach(() => {
  Object.assign(size, { width: 1180, height: 720 });
  vi.clearAllMocks();
});

function options(pipeline = placed(checkedChange())) {
  render(<Canvas pipeline={pipeline} selected="" onSelect={() => {}} />);
  const calls = vi.mocked(ReactFlow).mock.calls as unknown as [{ fitViewOptions: FitViewOptions }][];
  return calls.at(-1)![0].fitViewOptions;
}

const wide = () => placed(create(PipelineSchema, {
  blocks: ["Review", "One", "Two", "Three", "Four", "Five"].map((name) => ({
    name, kind: BlockKind.BASH, script: "true",
  })),
  connections: [
    { to: "Review", on: ConnectionOutcome.SUCCESS },
    ...["One", "Two", "Three", "Four", "Five"].map((to) => ({
      from: "Review", to, on: ConnectionOutcome.SUCCESS,
      test: {
        value: "{{Review.json.longComparisonField}}",
        operator: TestOperator.CONTAINS_NOT,
        against: "A comparison longer than the canvas shows",
      },
    })),
  ],
}));

it("keeps the accepted pixel padding at zoom one and never fits above one", () => {
  const fit = options();
  expect(fit.padding).toEqual({ top: "24px", right: "52px", bottom: "56px", left: "56px" });
  expect(fit.maxZoom).toBe(1);
});

it("scales side room to the final zoom so a wide drawing uses the available window", () => {
  const pipeline = wide();
  const fit = options(pipeline);
  const blocks = drawnBlocks(pipeline, "");
  const bounds = getNodesBounds(blocks);
  const reach = drawnConnections(pipeline, "").flatMap(({ data }) => {
    const { route, connection } = data!;
    const half = labelSize(connection).width / 2;
    return [...route.points.map(({ x }) => x), route.label.x - half, route.label.x + half];
  });
  const left = Math.min(bounds.x, ...reach);
  const right = Math.max(bounds.x + bounds.width, ...reach);
  const view = getViewportForBounds(bounds, size.width, size.height, fit.minZoom, fit.maxZoom, fit.padding);
  expect(view.zoom).toBeLessThan(1);
  expect(Math.abs(view.x + left * view.zoom - 56)).toBeLessThan(2);
  expect(Math.abs(size.width - view.x - right * view.zoom - 24)).toBeLessThan(2);
  expect(Math.abs((right - left) * view.zoom - (size.width - 80))).toBeLessThan(4);
});

it("reads the actual size when fitting, and scales side room when height limits zoom", () => {
  const pipeline = placed(checkedChange());
  const fit = options(pipeline);
  size.height = 300;
  const bounds = getNodesBounds(drawnBlocks(pipeline, ""));
  const zoom = (size.height - 80) / bounds.height;
  expect(fit.padding).toEqual({
    top: "24px", right: `${24 + 28 * zoom}px`, bottom: "56px", left: "56px",
  });
});
