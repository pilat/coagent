import { getNodesBounds, getViewportForBounds, Position, type Edge, type Node } from "@xyflow/react";
import type { Pipeline, PipelineProblem } from "../gen/coagent/v1/coagent_pb";
import { connectionId, kindName } from "../lib/pipeline";
import { BLOCK, START_MARK, startSpot } from "../lib/pipelineLayout";
import { routes } from "../lib/pipelineRoutes";
import type { DrawnBlock, DrawnStart } from "./BlockCard";
import { labelSize, type DrawnConnection } from "./ConnectionLine";
import { connectionWords } from "./connectionWords";
import type { RunMarks } from "./run/RunMarks";

/** No block can have this name. */
export const START_ID = ":start";

export type Drawn = DrawnBlock | DrawnStart;

/** The smallest zoom, for the wheel as for the whole pipeline. */
export const SMALLEST = 0.15;

type Size = { width: number; height: number };

const HANDLE = 10;

// Known sizes and ends draw the connections at once, without a measured first frame.
// The library looks an end up by its id, and only a null one matches what it has drawn.
function sized(size: Size, isStart = false): Pick<Node, "measured" | "handles" | "width" | "height"> {
  const source = {
    id: null,
    type: "source" as const,
    position: Position.Bottom,
    width: HANDLE,
    height: HANDLE,
    x: (size.width - HANDLE) / 2,
    y: size.height - HANDLE / 2,
  };
  const target = { ...size, id: null, type: "target" as const, position: Position.Top, x: 0, y: 0 };
  return { ...size, measured: size, handles: isStart ? [source] : [target, source] };
}

function drawnStart(pipeline: Pipeline, selected: string, problems: PipelineProblem[]): DrawnStart {
  return {
    id: START_ID,
    type: "start",
    position: startSpot(pipeline),
    selected: selected === START_ID,
    ariaLabel: "Start of the run",
    data: {
      inputs: pipeline.inputs.map(({ name }) => name),
      schedules: pipeline.schedules.length,
      paused: pipeline.schedules.filter(({ paused }) => paused).length,
      problems: problems.filter(({ block, connectionTo }) => !block && !connectionTo).map(({ text }) => text),
      last: !pipeline.connections.some(({ from }) => !from),
    },
    draggable: false,
    deletable: false,
    ...sized(START_MARK, true),
  };
}

export function drawnBlocks(pipeline: Pipeline, selected: string, problems: PipelineProblem[] = [], marks?: RunMarks | null): Drawn[] {
  const blocks = pipeline.blocks.map((block): DrawnBlock => {
    const { name, kind, position } = block;
    const own = problems.filter(({ block }) => block === name).map(({ text }) => text);
    return {
      id: name,
      type: "block",
      position: { x: position?.x ?? 0, y: position?.y ?? 0 },
      selected: selected === name,
      ariaLabel: [name, kindName(kind), marks?.of(name).words, own.length ? `${own.length} problem${own.length === 1 ? "" : "s"}` : ""]
        .filter(Boolean)
        .join(", "),
      domAttributes: { "aria-roledescription": "block" },
      data: { block, problems: own, last: !pipeline.connections.some(({ from }) => from === name) },
      ...sized(BLOCK),
    };
  });
  return [drawnStart(pipeline, selected, problems), ...blocks];
}

export function drawnConnections(
  pipeline: Pipeline,
  selected: string,
  problems: PipelineProblem[] = [],
): DrawnConnection[] {
  const ways = routes(pipeline, labelSize);
  return pipeline.connections.map((connection, i) => {
    const { from, to } = connection;
    const id = connectionId(connection);
    return {
      id,
      type: "connection",
      source: from || START_ID,
      target: to,
      selected: selected === id,
      ariaLabel: `${from || "The start"} to ${to}, ${connectionWords(connection)}`,
      domAttributes: { "aria-roledescription": "connection" } as Edge["domAttributes"],
      data: {
        connection,
        route: ways[i],
        faulty: problems.some(({ block, connectionTo }) => block === from && connectionTo === to),
      },
    };
  });
}

export const nameOf = (id: string) => (id === START_ID ? "" : id);

/** How far connections and their labels reach beyond the blocks, on the left and on the right. */
function roomBeside(blocks: Drawn[], connections: DrawnConnection[]): { left: number; right: number } {
  const lefts = blocks.map(({ position }) => position.x);
  const reach = connections.flatMap(({ data }) => {
    if (!data) return [];
    const half = labelSize(data.connection).width / 2;
    return [...data.route.points.map(({ x }) => x), data.route.label.x - half, data.route.label.x + half];
  });
  return {
    left: Math.max(0, Math.min(...lefts) - Math.min(...lefts, ...reach)),
    right: Math.max(0, Math.max(...lefts, ...reach.map((x) => x - BLOCK.width)) - Math.max(...lefts)),
  };
}

/** Window-pixel padding: side room scales with the fit; the lower-left controls keep their space. */
export function fitPadding(blocks: Drawn[], connections: DrawnConnection[], { width, height }: Size) {
  const { left, right } = roomBeside(blocks, connections);
  const bounds = getNodesBounds(blocks);
  const padding = { top: "24px", right: "24px", bottom: "56px", left: "56px" } as const;
  const { zoom } = getViewportForBounds(
    { ...bounds, width: bounds.width + left + right },
    width,
    height,
    SMALLEST,
    1,
    padding,
  );
  return { ...padding, right: `${24 + right * zoom}px`, left: `${56 + left * zoom}px` } as const;
}
