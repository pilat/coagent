import type { Connection, Pipeline } from "../gen/coagent/v1/coagent_pb";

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
