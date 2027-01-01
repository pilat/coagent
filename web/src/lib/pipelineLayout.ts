import { create } from "@bufbuild/protobuf";
import { PositionSchema, type Block, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { waysOn } from "./pipelineWays";

/** The size of a drawn block, and the distance from one to the next in a row and in a column. */
export const BLOCK = { width: 240, height: 64 };
export const PITCH = { x: 272, y: 112 };

/** The start of the run is as wide as a block, so that the first connection is straight. */
export const START_MARK = { width: BLOCK.width, height: 68, above: 104 };

type Spot = { x: number; y: number };

/** How many blocks stand before each one on its longest path. */
function depths(pipeline: Pipeline): Map<string, number> {
  const { blocks } = pipeline;
  const connections = waysOn(pipeline);
  const depth = new Map(blocks.map(({ name }) => [name, 0]));
  // A path is shorter than the number of blocks, unless a refused pipeline runs in a circle.
  for (let i = 1; i < blocks.length; i++) {
    for (const { from, to } of connections) {
      const before = depth.get(from);
      if (before !== undefined) depth.set(to, Math.min(blocks.length, Math.max(depth.get(to) ?? 0, before + 1)));
    }
  }
  return depth;
}

/** The blocks in the order in which they can run. */
export function inOrder(pipeline: Pipeline): Block[] {
  const depth = depths(pipeline);
  return [...pipeline.blocks].sort((a, b) => depth.get(a.name)! - depth.get(b.name)!);
}

/** Rows from the start down; in a row the blocks stand under those they come after. */
export function arranged(pipeline: Pipeline): Pipeline {
  const depth = depths(pipeline);
  const ways = waysOn(pipeline);
  const spots = new Map<string, Spot>();
  const middleOfSources = (name: string) => {
    const xs = ways.filter(({ to }) => to === name).flatMap(({ from }) => spots.get(from)?.x ?? []);
    return xs.length ? xs.reduce((sum, x) => sum + x, 0) / xs.length : 0;
  };
  for (let row = 0; row <= Math.max(0, ...depth.values()); row++) {
    const names = pipeline.blocks.map(({ name }) => name).filter((name) => depth.get(name) === row);
    const middle = new Map(names.map((name) => [name, middleOfSources(name)]));
    names.sort((a, b) => middle.get(a)! - middle.get(b)!);
    const centre = names.reduce((sum, name) => sum + middle.get(name)!, 0) / (names.length || 1);
    names.forEach((name, i) => {
      spots.set(name, { x: Math.round(centre + (i - (names.length - 1) / 2) * PITCH.x), y: row * PITCH.y });
    });
  }
  return {
    ...pipeline,
    blocks: pipeline.blocks.map((block) => ({ ...block, position: create(PositionSchema, spots.get(block.name)) })),
  };
}

const isCovered = (position: Spot | undefined, { x, y }: Spot) =>
  !!position && Math.abs(position.x - x) < BLOCK.width + 16 && Math.abs(position.y - y) < BLOCK.height + 16;

const isTaken = ({ blocks }: Pipeline, spot: Spot) => blocks.some(({ position }) => isCovered(position, spot));

export function nextFree(pipeline: Pipeline, from: Spot) {
  let x = Math.round(from.x);
  while (isTaken(pipeline, { x, y: from.y })) x += PITCH.x;
  return create(PositionSchema, { x, y: Math.round(from.y) });
}

export function freeSpot(pipeline: Pipeline, after: string) {
  const above = pipeline.blocks.find(({ name }) => name === after)?.position;
  if (above) return nextFree(pipeline, { x: above.x, y: above.y + PITCH.y });
  const places = pipeline.blocks.flatMap(({ position }) => position ?? []);
  const top = Math.min(...places.map(({ y }) => y));
  if (!places.length) return create(PositionSchema);
  return nextFree(pipeline, { x: Math.min(...places.filter(({ y }) => y === top).map(({ x }) => x)), y: top });
}

/** Moves these blocks down by a row, and with them those that they would cover. */
export function movedDown(pipeline: Pipeline, names: Iterable<string>): Pipeline {
  const moving = new Set(names);
  const down = ({ x, y }: Spot) => create(PositionSchema, { x, y: y + PITCH.y });
  // The set grows while it is walked, so that what is pushed pushes on.
  for (const name of moving) {
    const spot = pipeline.blocks.find((block) => block.name === name)?.position;
    if (!spot) continue;
    const inTheWay = pipeline.blocks.filter(({ position }) => isCovered(position, down(spot)));
    inTheWay.forEach((block) => moving.add(block.name));
  }
  const blocks = pipeline.blocks.map((block) =>
    moving.has(block.name) && block.position ? { ...block, position: down(block.position) } : block,
  );
  return { ...pipeline, blocks };
}

/** Gives a place to every block that has none; the others stay where they are. */
export function placed(pipeline: Pipeline): Pipeline {
  const missing = inOrder(pipeline).filter(({ position }) => !position);
  if (!missing.length) return pipeline;
  if (missing.length === pipeline.blocks.length) return arranged(pipeline);
  const ways = waysOn(pipeline);
  return missing.reduce<Pipeline>((next, { name }) => {
    const source = ways.find(({ to, from }) =>
      to === name && next.blocks.some((block) => block.name === from && block.position),
    );
    const position = freeSpot(next, source?.from ?? "");
    return { ...next, blocks: next.blocks.map((block) => (block.name === name ? { ...block, position } : block)) };
  }, pipeline);
}

/** The start stands above the blocks that begin with the run. */
export function startSpot({ blocks, connections }: Pipeline): Spot {
  const first = new Set(connections.filter(({ from }) => !from).map(({ to }) => to));
  const places = blocks.flatMap(({ position }) => position ?? []);
  if (!places.length) return { x: 0, y: 0 };
  const under = blocks.filter(({ name }) => first.has(name)).flatMap(({ position }) => position ?? []);
  const xs = (under.length ? under : places).map(({ x }) => x);
  return {
    x: xs.reduce((sum, x) => sum + x, 0) / xs.length,
    y: Math.min(...places.map(({ y }) => y)) - START_MARK.above,
  };
}
