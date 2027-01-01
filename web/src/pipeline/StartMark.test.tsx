import { create } from "@bufbuild/protobuf";
import { ReactFlowProvider } from "@xyflow/react";
import { expect, it } from "vitest";
import { PipelineScheduleSchema } from "../gen/coagent/v1/coagent_pb";
import { placed } from "../lib/pipelineLayout";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { StartMark, type DrawnStart } from "./BlockCard";
import { drawnBlocks, drawnConnections } from "./drawing";

it("grows the start card upward and keeps its connection 36 pixels above the first block", () => {
  const pipeline = placed(checkedChange());
  const [start, first] = drawnBlocks(pipeline, "");
  const [connection] = drawnConnections(pipeline, "");
  expect(start.height).toBe(68);
  expect(first.position).toEqual({ x: 0, y: 0 });
  const bottom = start.position.y + start.height!;
  expect(first.position.y - bottom).toBe(36);
  expect(connection.data?.route.points.map(({ y }) => y)).toEqual([bottom, first.position.y]);
});

it.each([
  [[], "No schedule"],
  [[false], "1 schedule"],
  [[true], "1 schedule, 1 paused"],
  [[false, true], "2 schedules, 1 paused"],
  [[true, true], "2 schedules, 2 paused"],
  [Array<boolean>(20).fill(true), "20 schedules, 20 paused"],
])("counts all schedules and names the paused ones: %j", (paused, words) => {
  const pipeline = checkedChange();
  pipeline.schedules = (paused as boolean[]).map((paused) => create(PipelineScheduleSchema, { paused }));
  const start = drawnBlocks(placed(pipeline), "")[0] as DrawnStart;
  const html = render(
    <ReactFlowProvider>
      <StartMark
        {...start}
        type="start"
        selected={false}
        dragging={false}
        draggable={false}
        selectable
        deletable={false}
        isConnectable={false}
        zIndex={0}
        positionAbsoluteX={0}
        positionAbsoluteY={0}
      />
    </ReactFlowProvider>,
  );
  expect(html).toContain(">2 inputs</span>");
  expect(html).toContain(`>${words}</span>`);
  expect(html).toContain('title="task, base"');
});
