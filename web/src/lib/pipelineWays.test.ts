import { describe, expect, it } from "vitest";
import { create } from "@bufbuild/protobuf";
import {
  BlockKind,
  ConnectionSchema,
  ConnectionOutcome,
  PipelineSchema,
  PositionSchema,
  TestOperator,
  type Pipeline,
} from "../gen/coagent/v1/coagent_pb";
import { labelSize as connectionLabelSize } from "../pipeline/ConnectionLine";
import { checkedChange } from "../test/pipeline";
import { arranged, BLOCK, inOrder, placed, START_MARK, startSpot } from "./pipelineLayout";
import { routes } from "./pipelineRoutes";
import { isWayBack, waysOn } from "./pipelineWays";

const names = (blocks: { name: string }[]) => blocks.map(({ name }) => name);
const spotsOf = ({ blocks }: Pipeline) => blocks.map(({ position }) => position!);
const noLabel = () => ({ width: 0, height: 0 });

it("tells the ways back: connections to a block that every path has passed", () => {
  const pipeline = checkedChange();
  expect(pipeline.connections.filter((c) => isWayBack(pipeline, c))).toMatchObject([{ from: "Fix", to: "Lint" }]);
  expect(waysOn(pipeline)).toHaveLength(4);
});

it.each([
  [[["", "I"], ["I", "L"], ["I", "Z"], ["L", "L", 1], ["L", "I", 1]], ["L>L", "L>I"]],
  [[["", "T"], ["T", "F"], ["T", "Z"], ["F", "G"], ["F", "T", 2], ["G", "F", 2]], ["F>T", "G>F"]],
  [[["", "X"], ["X", "Y", 2], ["Y", "Z"], ["Z", "Y", 2], ["Z", "X", 2]], ["Z>Y", "Z>X"]],
])("matches the server's ways back in %j", (edges, expected) => {
  const connections = edges.map(([from, to, limit]) => ({
    on: ConnectionOutcome.SUCCESS,
    from: String(from), to: String(to), limit: Number(limit ?? 0),
  }));
  const names = [...new Set(connections.flatMap(({ from, to }) => [from, to]).filter(Boolean))];
  const pipeline = create(PipelineSchema, { blocks: names.map((name) => ({ name })), connections });
  expect(connections.filter((c) => isWayBack(pipeline, c)).map(({ from, to }) => `${from}>${to}`)).toEqual(expected);
});

describe("the layout", () => {
  it("puts blocks in rows below the start, side by side where a run divides", () => {
    const pipeline = arranged(checkedChange());
    const [implement, lint, push, fix] = spotsOf(pipeline);
    expect(lint.y).toBeGreaterThan(implement.y);
    expect([push.y, push.x < lint.x, fix.x > lint.x]).toEqual([fix.y, true, true]);
    expect(startSpot(pipeline).y).toBeLessThan(implement.y);
    expect(names(inOrder(pipeline))).toEqual(["Implement", "Lint", "Push", "Fix"]);
  });

  it("moves no block that has a place, and covers none", () => {
    const pipeline = arranged(checkedChange());
    const blocks = pipeline.blocks.map((b) => (b.name === "Fix" ? { ...b, position: undefined } : b));
    const spots = spotsOf(placed({ ...pipeline, blocks }));
    expect(spots.slice(0, 3)).toEqual(spotsOf(pipeline).slice(0, 3));
    expect(new Set(spots.map(({ x, y }) => `${x} ${y}`)).size).toBe(4);
  });

  it("keeps zero as a stored place and fills missing places deterministically without overlap", () => {
    const pipeline = checkedChange();
    pipeline.blocks[0].position = create(PositionSchema);
    pipeline.blocks[2].position = create(PositionSchema, { x: 272, y: 112 });
    const first = placed(pipeline);
    expect(first).toEqual(placed(create(PipelineSchema, pipeline)));
    expect(first.blocks[0].position).toEqual(pipeline.blocks[0].position);
    expect(first.blocks[2].position).toEqual(pipeline.blocks[2].position);
    const spots = spotsOf(first);
    for (let i = 0; i < spots.length; i++) {
      for (let j = i + 1; j < spots.length; j++) {
        const apart =
          Math.abs(spots[i].x - spots[j].x) >= BLOCK.width ||
          Math.abs(spots[i].y - spots[j].y) >= BLOCK.height;
        expect(apart).toBe(true);
      }
    }
  });
});

describe("the routes", () => {
  const pipeline = arranged(checkedChange());

  it("run straight down between blocks under each other, and back beside them", () => {
    const [, down, , , back] = routes(pipeline, noLabel);
    const right = Math.max(...spotsOf(pipeline).map(({ x }) => x)) + BLOCK.width;
    expect(down).toMatchObject({ arrow: "down" });
    expect(down.points).toHaveLength(2);
    expect(back.arrow).toBe("left");
    expect(Math.max(...back.points.map(({ x }) => x))).toBeGreaterThan(right);
  });

  it("go around a block that stands in the way", () => {
    const [start] = pipeline.connections;
    const over = { ...start, from: "Implement", to: "Push" };
    const inColumn = pipeline.blocks.map((b) =>
      b.name === "Push" ? { ...b, position: { ...b.position!, x: 0 } } : b,
    );
    const [route] = routes({ ...pipeline, blocks: inColumn, connections: [over] }, noLabel);
    expect(route.points.length).toBeGreaterThan(2);
  });

  it("takes the other side when a self-loop label blocks the next return's exit", () => {
    const stored = arranged(checkedChange());
    stored.connections.splice(-1, 0, create(ConnectionSchema, {
      from: "Fix", to: "Fix", limit: 1, on: ConnectionOutcome.SUCCESS,
    }));
    const [loop, back] = routes(stored, connectionLabelSize).slice(-2);
    const { width, height } = connectionLabelSize(stored.connections.at(-2)!);
    back.points.slice(1).forEach((point, index) => {
      const before = back.points[index];
      const crosses =
        Math.min(before.x, point.x) < loop.label.x + width / 2 &&
        Math.max(before.x, point.x) > loop.label.x - width / 2 &&
        Math.min(before.y, point.y) < loop.label.y + height / 2 &&
        Math.max(before.y, point.y) > loop.label.y - height / 2;
      expect(crosses, "The return leaves Fix through the self-loop's label").toBe(false);
    });
    expect(loop.arrow).toBe("left");
    expect(back.arrow).toBe("right");
  });

  it.each([1, -1])("keeps two labelled ways back clear of each other's label on side %i", (side) => {
    const stored = create(PipelineSchema, {
      blocks: [
        { name: "Implement", position: { x: 0, y: 0 } },
        { name: "Review", position: { x: 0, y: 160 } },
        { name: "Push", position: { x: -320 * side, y: 320 } },
        { name: "Fix", position: { x: 320 * side, y: 320 } },
      ],
      connections: [
        { to: "Implement", on: ConnectionOutcome.SUCCESS },
        { from: "Implement", to: "Review", on: ConnectionOutcome.SUCCESS },
        { from: "Review", to: "Push", on: ConnectionOutcome.SUCCESS },
        { from: "Review", to: "Fix", on: ConnectionOutcome.SUCCESS },
        { from: "Fix", to: "Review", limit: 3, on: ConnectionOutcome.SUCCESS },
        { from: "Fix", to: "Implement", on: ConnectionOutcome.FAILURE, limit: 2 },
      ],
    });
    const back = routes(stored, connectionLabelSize).slice(-2);
    const sizes = stored.connections.slice(-2).map(connectionLabelSize);
    for (const [index, route] of back.entries()) {
      const other = back[1 - index];
      const size = sizes[1 - index];
      route.points.slice(1).forEach((point, i) => {
        const before = route.points[i];
        const crosses =
          Math.min(before.x, point.x) < other.label.x + size.width / 2 &&
          Math.max(before.x, point.x) > other.label.x - size.width / 2 &&
          Math.min(before.y, point.y) < other.label.y + size.height / 2 &&
          Math.max(before.y, point.y) > other.label.y - size.height / 2;
        expect(crosses, `Way back ${index + 1} crosses the other's label`).toBe(false);
      });
    }
    const single = routes({ ...stored, connections: stored.connections.slice(0, -1) }, connectionLabelSize).at(-1)!;
    expect(single).toEqual(back[0]);
    const lane = side === 1 ? 320 + BLOCK.width + 28 : -320 - 28;
    expect(single.points[1].x).toBe(lane);
    const unlabelled = routes(stored, noLabel).slice(-2);
    expect(Math.abs(unlabelled[1].points[1].x - unlabelled[0].points[1].x)).toBe(16);
  });

  it("keeps the next way back beyond the first label when the outer card boundary moves inward", () => {
    const stored = create(PipelineSchema, {
      blocks: [
        { name: "Implement", position: { x: 0, y: 0 } },
        { name: "Review", position: { x: 0, y: 120 } },
        { name: "Push", position: { x: -320, y: 320 } },
        { name: "Fix", position: { x: 400, y: 320 } },
        { name: "Outer", position: { x: 562, y: 0 } },
      ],
      connections: [
        { to: "Implement", on: ConnectionOutcome.SUCCESS },
        { from: "Implement", to: "Review", on: ConnectionOutcome.SUCCESS },
        { from: "Review", to: "Push", on: ConnectionOutcome.SUCCESS },
        { from: "Review", to: "Fix", on: ConnectionOutcome.SUCCESS },
        { from: "Fix", to: "Implement", on: ConnectionOutcome.FAILURE, limit: 2 },
        { from: "Fix", to: "Review", limit: 3, on: ConnectionOutcome.SUCCESS },
        { from: "Implement", to: "Outer", on: ConnectionOutcome.SUCCESS },
      ],
    });
    const [first, second] = routes(stored, connectionLabelSize).slice(4, 6);
    const size = connectionLabelSize(stored.connections[4]);
    second.points.slice(1).forEach((point, index) => {
      const before = second.points[index];
      const crosses =
        Math.min(before.x, point.x) < first.label.x + size.width / 2 &&
        Math.max(before.x, point.x) > first.label.x - size.width / 2 &&
        Math.min(before.y, point.y) < first.label.y + size.height / 2 &&
        Math.max(before.y, point.y) > first.label.y - size.height / 2;
      expect(crosses, "The second way back crosses the first label").toBe(false);
    });
  });

  it("keeps a three-line outcome, test and limit label clear of cards at default places", () => {
    const stored = create(PipelineSchema, {
      blocks: [
        { name: "A", kind: BlockKind.BASH, script: "true" },
        { name: "B", kind: BlockKind.BASH, script: "true" },
      ],
      connections: [
        { to: "A", on: ConnectionOutcome.SUCCESS },
        {
          from: "A",
          to: "B",
          on: ConnectionOutcome.FAILURE,
          limit: 3,
          test: { value: "{{A}}", operator: TestOperator.CONTAINS, against: "approved" },
        },
      ],
    });
    const positioned = placed(stored);
    const before = create(PipelineSchema, positioned);
    const size = connectionLabelSize(positioned.connections[1]);
    expect(size.height).toBe(51);
    const route = routes(positioned, connectionLabelSize)[1];
    const cards = [
      { ...startSpot(positioned), ...START_MARK },
      ...positioned.blocks.map(({ position }) => ({ ...position!, ...BLOCK })),
    ];
    for (const card of cards) {
      const overlaps =
        route.label.x - size.width / 2 < card.x + card.width &&
        route.label.x + size.width / 2 > card.x &&
        route.label.y - size.height / 2 < card.y + card.height &&
        route.label.y + size.height / 2 > card.y;
      expect(overlaps, "The full connection label must not cover a card").toBe(false);
    }
    expect(positioned).toEqual(before);
  });

  it.each([0, 140])("keeps stored rows clear of third cards with a %i px step down", (step) => {
    const names = ["A", "B", "C", "D"];
    const stored = create(PipelineSchema, {
      blocks: names.map((name, index) => ({ name, position: { x: index * 260, y: index * step } })),
      connections: [
        { to: "A", on: ConnectionOutcome.SUCCESS },
        ...names.flatMap((from, index) => names.slice(index + 1).map((to) => ({
          from, to, on: ConnectionOutcome.SUCCESS,
        }))),
        { from: "D", to: "A", limit: 1, on: ConnectionOutcome.SUCCESS },
      ],
    });
    routes(stored, noLabel).forEach(({ points }, index) => {
      const { from, to } = stored.connections[index];
      for (const block of stored.blocks) {
        if (block.name === from || block.name === to) continue;
        const { x, y } = block.position!;
        points.slice(1).forEach((point, i) => {
          const before = points[i];
          const crosses =
            Math.min(before.x, point.x) < x + BLOCK.width &&
            Math.max(before.x, point.x) > x &&
            Math.min(before.y, point.y) < y + BLOCK.height &&
            Math.max(before.y, point.y) > y;
          expect(crosses, `${from}>${to} crosses ${block.name}`).toBe(false);
        });
      }
    });
  });

  it.each([false, true])("keeps a side exit below staggered outer cards, following card: %s", (following) => {
    const stored = create(PipelineSchema, {
      blocks: [
        { name: "T", position: { x: 0, y: 0 } },
        { name: "A", position: { x: 0, y: 400 } },
        { name: "R1", position: { x: 400, y: 400 } },
        { name: "R2", position: { x: 800, y: 460 } },
        { name: "L1", position: { x: -400, y: 400 } },
        { name: "L2", position: { x: -800, y: 460 } },
        ...(following ? [{ name: "Below", position: { x: 0, y: 600 } }] : []),
      ],
      connections: [
        { to: "T", on: ConnectionOutcome.SUCCESS },
        ...["A", "R1", "R2", "L1", "L2", ...(following ? ["Below"] : [])].map((to) => ({
          from: "T", to, on: ConnectionOutcome.SUCCESS,
        })),
        { from: "A", to: "T", on: ConnectionOutcome.FAILURE, limit: 1 },
      ],
    });
    const route = routes(stored, noLabel)[stored.connections.length - 1];
    for (const block of stored.blocks) {
      if (block.name === "A" || block.name === "T") continue;
      const { x, y } = block.position!;
      route.points.slice(1).forEach((point, index) => {
        const before = route.points[index];
        const crosses =
          Math.min(before.x, point.x) < x + BLOCK.width &&
          Math.max(before.x, point.x) > x &&
          Math.min(before.y, point.y) < y + BLOCK.height &&
          Math.max(before.y, point.y) > y;
        expect(crosses, `A>T crosses ${block.name}`).toBe(false);
      });
    }
  });
});
