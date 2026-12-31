import type { Connection, Pipeline } from "../gen/coagent/v1/coagent_pb";
import { BLOCK, START_MARK, startSpot } from "./pipelineLayout";
import { isWayBack, START } from "./pipelineWays";

type Spot = { x: number; y: number };
type Size = { width: number; height: number };
type Card = Spot & Size;
type Side = 1 | -1;

/** How a connection is drawn: corner points, where its label's middle lies and where its arrow points. */
export type Route = { points: Spot[]; label: Spot; arrow: "down" | "left" | "right" };

const BEND = 16;
const LANE = 28;
const NEXT_LANE = 16;
const ARROW = 9;

const middle = (card: Card) => card.x + card.width / 2;
const sideOf = (card: Card, side: Side) => (side === 1 ? card.x + card.width : card.x);

/** Whether a straight line between two corners runs through a card. */
const hits = (a: Spot, b: Spot, { x, y, width, height }: Card) =>
  Math.min(a.x, b.x) < x + width &&
  Math.max(a.x, b.x) > x &&
  Math.min(a.y, b.y) < y + height &&
  Math.max(a.y, b.y) > y;

const isClear = (points: Spot[], cards: Card[]) =>
  points.slice(1).every((point, i) => !cards.some((card) => hits(points[i], point, card)));

function labelClear({ label }: Route, cards: Card[], { width, height }: Size): boolean {
  const top = { x: label.x - width / 2, y: label.y - height / 2 };
  const bottom = { x: label.x + width / 2, y: label.y + height / 2 };
  if (
    width &&
    height &&
    cards.some((card) => hits(top, bottom, card))
  ) return false;
  return true;
}

const drawsClear = (route: Route, cards: Card[], size: Size) =>
  labelClear(route, cards, size) && isClear(route.points, cards);

/** Down from one block to the next: across first, so that what divides there does so at once. */
function straightOn(from: Card, to: Card, { width }: Size, joins: boolean, divides: number, followers: number): Route {
  const start = { x: middle(from), y: from.y + from.height };
  const end = { x: middle(to), y: to.y };
  const bend = start.y + BEND;
  const across = Math.abs(end.x - start.x);
  if (across < 2) {
    const above = followers > 1 ? bend : start.y;
    return { points: [start, end], arrow: "down", label: { x: end.x, y: (above + end.y - ARROW) / 2 } };
  }
  const points = [start, { x: start.x, y: bend }, { x: end.x, y: bend }, end];
  const between = across >= width + 2 * BEND;
  const label = { x: between ? (start.x + end.x) / 2 : end.x, y: bend };
  if (!between && joins) label.x = start.x;
  const tight = !between && divides > 1;
  if (divides > 2 || tight) label.x = end.x + Math.sign(end.x - start.x) * (width / 2 - BEND);
  return { points, arrow: "down", label };
}

/** Out at a side, along a free lane beside the blocks and in again; over or under a neighbour that is in the way. */
function around(
  from: Card,
  to: Card,
  others: Card[],
  side: Side,
  nextLane: number,
  labelWidth: number,
  labels: Card[],
): Route {
  const top = Math.min(from.y, to.y);
  const bottom = Math.max(from.y + from.height, to.y + to.height);
  const beside = [from, to, ...others, ...labels].filter(
    ({ y, height }) => y < bottom + BEND && y + height > top - BEND,
  );
  const sides = beside.map((card) => sideOf(card, side) * side);
  const lane = side * Math.max(Math.max(...sides) + LANE, nextLane);
  const levelPast = (at: Card, level: number, direction: Side) => {
    for (const card of [...others].sort((a, b) => direction * (a.y - b.y))) {
      if (!hits({ x: middle(at), y: level }, { x: lane, y: level }, card)) continue;
      level = direction === 1 ? card.y + card.height + BEND : card.y - BEND;
    }
    return level;
  };

  // A block that follows itself is left low and entered high.
  const lean = from === to ? from.height / 4 : 0;
  const out = { x: sideOf(from, side), y: from.y + from.height / 2 + lean };
  const under = levelPast(from, from.y + from.height + BEND, 1);
  const leaves = isClear([out, { x: lane, y: out.y }], others)
    ? [out, { x: lane, y: out.y }]
    : [
        { x: middle(from), y: from.y + from.height },
        { x: middle(from), y: under },
        { x: lane, y: under },
      ];

  const into = { x: sideOf(to, side), y: to.y + to.height / 2 - lean };
  const over = levelPast(to, to.y - BEND, -1);
  const free = isClear([{ x: lane, y: into.y }, into], others);
  const enters = free
    ? [{ x: lane, y: into.y }, into]
    : [
        { x: lane, y: over },
        { x: middle(to), y: over },
        { x: middle(to), y: to.y },
      ];

  const label = { x: lane + side * (labelWidth / 2 - 16), y: (leaves[leaves.length - 1].y + enters[0].y) / 2 };
  const sideways = side === 1 ? "left" : "right";
  return { points: [...leaves, ...enters], label, arrow: free ? sideways : "down" };
}

const lengthOf = ({ points }: Route) =>
  points.slice(1).reduce((sum, p, i) => sum + Math.abs(p.x - points[i].x) + Math.abs(p.y - points[i].y), 0);

/** Every connection's route, by position in the list; prefers a clear side lane. */
export function routes(pipeline: Pipeline, labelSize: (connection: Connection) => Size): Route[] {
  const named = pipeline.connections.filter((connection) => labelSize(connection).width);
  const cards = new Map<string, Card>([[START, { ...startSpot(pipeline), ...START_MARK }]]);
  for (const { name, position } of pipeline.blocks) {
    cards.set(name, { x: position?.x ?? 0, y: position?.y ?? 0, ...BLOCK });
  }
  const lanes = { [1]: -Infinity, [-1]: -Infinity };
  const labels: Card[] = [];
  return pipeline.connections.map((connection) => {
    const from = cards.get(connection.from) ?? cards.get(START)!;
    const to = cards.get(connection.to) ?? from;
    const all = [...cards.values()];
    const others = all.filter((card) => card !== from && card !== to);
    const size = labelSize(connection);
    const { width } = size;
    const keep = (route: Route) => {
      if (width) labels.push({ ...size, x: route.label.x - width / 2, y: route.label.y - size.height / 2 });
      return route;
    };
    const joins = named.filter(({ to }) => to === connection.to).length > 1;
    const divides = named.filter(({ from }) => from === connection.from).length;
    const followers = pipeline.connections.filter(({ from }) => from === connection.from).length;
    const on = straightOn(from, to, size, joins, divides, followers);
    const below = to.y - from.y - from.height >= BEND + ARROW;
    if (
      below &&
      !isWayBack(pipeline, connection) &&
      drawsClear(on, all, size) &&
      labelClear(on, labels, size)
    ) return keep(on);
    const right = around(from, to, others, 1, lanes[1], width, labels);
    const left = around(from, to, others, -1, lanes[-1], width, labels);
    const obstacles = [...all, ...labels];
    const leftClear = drawsClear(left, obstacles, size);
    const rightClear = drawsClear(right, obstacles, size);
    const takeLeft = leftClear === rightClear ? lengthOf(left) < lengthOf(right) : leftClear;
    const route = takeLeft ? left : right;
    const side = takeLeft ? -1 : 1;
    if (!width) lanes[side] = Math.max(...route.points.map(({ x }) => x * side)) + NEXT_LANE;
    return keep(route);
  });
}

/** The corners as a line that turns in small arcs and stops `short` of its end. */
export function pathOf(points: Spot[], short: number): string {
  const last = points[points.length - 1];
  const before = points[points.length - 2];
  short = Math.min(short, Math.abs(last.x - before.x) + Math.abs(last.y - before.y));
  const end = {
    x: last.x - Math.sign(last.x - before.x) * short,
    y: last.y - Math.sign(last.y - before.y) * short,
  };
  const corners = [...points.slice(0, -1), end];
  return corners
    .map((p, i) => {
      if (!i) return `M${p.x} ${p.y}`;
      const next = corners[i + 1];
      if (!next) return `L${p.x} ${p.y}`;
      const from = corners[i - 1];
      const inward = Math.min(10, (Math.abs(p.x - from.x) + Math.abs(p.y - from.y)) / 2);
      const outward = Math.min(10, (Math.abs(next.x - p.x) + Math.abs(next.y - p.y)) / 2);
      const a = { x: p.x - Math.sign(p.x - from.x) * inward, y: p.y - Math.sign(p.y - from.y) * inward };
      const b = { x: p.x + Math.sign(next.x - p.x) * outward, y: p.y + Math.sign(next.y - p.y) * outward };
      return `L${a.x} ${a.y}Q${p.x} ${p.y} ${b.x} ${b.y}`;
    })
    .join("");
}
