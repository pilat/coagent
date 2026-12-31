import { create } from "@bufbuild/protobuf";
import { ReactFlowProvider } from "@xyflow/react";
import { expect, it } from "vitest";
import { PipelineScheduleSchema } from "../gen/coagent/v1/coagent_pb";
import { placed } from "../lib/pipelineLayout";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { StartMark, type DrawnStart } from "./BlockCard";
import { drawnBlocks } from "./drawing";

it.each([
  [[], "No schedule"],
  [[false], "1 schedule"],
  [[true], "1 schedule, paused"],
  [[false, true], "2 schedules, 1 paused"],
  [[true, true], "2 schedules, paused"],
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
  expect(html.replace(/<[^>]*>/g, "")).toContain(` · ${words}`);
  if ((paused as boolean[]).some(Boolean)) expect(html).toContain(`style="flex:none"> · ${words}</span>`);
});
