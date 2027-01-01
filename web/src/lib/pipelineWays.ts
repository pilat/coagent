import type { Block, Connection, Pipeline } from "../gen/coagent/v1/coagent_pb";

/** The start of the run, as a connection names it. */
export const START = "";

type Way = Pick<Connection, "from" | "to">;

/** Everything that can be reached from `name` along `ways`, nearest first, without going through `closed`. */
function reached(ways: Way[], name: string, closed?: string): Set<string> {
  const found = new Set<string>();
  const open = [name];
  for (let at = open.shift(); at !== undefined; at = open.shift()) {
    for (const { from, to } of ways) {
      if (
        from !== at ||
        to === closed ||
        found.has(to)
      ) continue;
      found.add(to);
      open.push(to);
    }
  }
  return found;
}

/** Whether a way leads back: to a block that every path from the start to its own source passes. */
function leadsBack(ways: Way[], { from, to }: Way): boolean {
  if (from === START) return false;
  return reached(ways, START).has(from) && !reached(ways, START, to).has(from);
}

export const isWayBack = ({ connections }: Pipeline, way: Way) => leadsBack(connections, way);

/** The connections that lead on, without the ways back. */
export const waysOn = (pipeline: Pipeline) =>
  pipeline.connections.filter((connection) => !isWayBack(pipeline, connection));

/** A block and everything that comes after it, without the ways back. */
export const fromBlockOn = (pipeline: Pipeline, name: string) => new Set([name, ...reached(waysOn(pipeline), name)]);

/** The connections of the circle that this one closes and that no limit ends, nearest to its entry first. */
export function openCircle({ connections }: Pipeline, { from, to }: Way): Connection[] {
  const ways = connections.filter(({ limit }) => !limit);
  if (!ways.some((way) => way.from === from && way.to === to)) return [];
  const onward = [to, ...reached(ways, to)];
  if (from !== to && !onward.includes(from)) return [];
  const circle = onward.filter((name) => name === from || reached(ways, name).has(from));
  return ways
    .filter((way) => circle.includes(way.from) && circle.includes(way.to))
    .sort((a, b) => circle.indexOf(a.from) - circle.indexOf(b.from));
}

/** The blocks that can have run before this one, ways back included, nearest first. */
export function blocksBefore({ blocks, connections }: Pipeline, name: string): Block[] {
  const back = connections.map(({ from, to }) => ({ from: to, to: from }));
  return [...reached(back, name)].flatMap((found) =>
    found === name ? [] : (blocks.find((block) => block.name === found) ?? []),
  );
}

/** Whether the two can be connected: once at most, and only so that a run enters every circle at one block. */
export function canConnect(pipeline: Pipeline, from: string, to: string): boolean {
  const { blocks, connections } = pipeline;
  if (!blocks.some(({ name }) => name === to)) return false;
  if (connections.some((connection) => connection.from === from && connection.to === to)) return false;
  const next: Way[] = [...connections, { from, to }];
  const onward = next.filter((way) => !leadsBack(next, way));
  const run = reached(next, START);
  // As the server does, a circle that no run comes to is left alone until something leads to it.
  return onward.every((way) => !run.has(way.from) || !reached(onward, way.to).has(way.from));
}
