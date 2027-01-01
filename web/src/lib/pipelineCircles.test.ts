import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { BlockKind, ConnectionOutcome, PipelineSchema, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { connect, disconnect, removeBlock } from "./pipelineEdits";
import { blocksBefore, canConnect } from "./pipelineWays";
import { checkedChange } from "../test/pipeline";

const { SUCCESS, FAILURE } = ConnectionOutcome;

it("finds what a block can use: what ran before it, also in an earlier round, the nearest first", () => {
  const before = (name: string) => blocksBefore(checkedChange(), name).map(({ name }) => name);
  expect(before("Lint")).toEqual(["Implement", "Fix"]);
  expect(before("Push")).toEqual(["Lint", "Implement", "Fix"]);
  expect(before("Implement")).toEqual([]);
});

it("connects back only to a block that every path has passed", () => {
  expect(canConnect(checkedChange(), "Push", "Lint")).toBe(true);
  const around = connect(checkedChange(), "Implement", "Push").pipeline;
  expect(canConnect(around, "Push", "Lint")).toBe(false);
  expect(canConnect(around, "Push", "Implement")).toBe(true);
  expect(canConnect(disconnect(checkedChange(), "Lint>Fix"), "Lint", "Fix")).toBe(true);
});

function document(ways: string[]): Pipeline {
  const names = [...new Set(ways.flatMap((way) => way.split(">")).filter(Boolean))];
  return create(PipelineSchema, {
    name: "Circles",
    blocks: names.map((name) => ({ name, kind: BlockKind.BASH, script: "true" })),
    connections: ways.map((way) => {
      const [from, to] = way.split(">");
      return { from, to, on: from === "A" || from === "B" ? FAILURE : SUCCESS };
    }),
  });
}

function unbounded(pipeline: Pipeline): boolean {
  const ways = pipeline.connections.filter(({ limit }) => !limit);
  const visiting = new Set<string>();
  const visited = new Set<string>();
  const walk = (name: string): boolean => {
    if (visiting.has(name)) return true;
    if (visited.has(name)) return false;
    visiting.add(name);
    if (ways.some(({ from, to }) => from === name && walk(to))) return true;
    visiting.delete(name);
    visited.add(name);
    return false;
  };
  return pipeline.blocks.some(({ name }) => walk(name));
}

it("bounds the circle joined by removing the block that carried its only limit", () => {
  const original = document([">A", "A>B", "B>C", "C>A"]);
  original.connections.forEach((connection) => {
    connection.on = SUCCESS;
    connection.limit = connection.from === "C" ? 3 : 0;
  });
  const removed = removeBlock(original, "C");
  expect(unbounded(removed)).toBe(false);
  expect(removed.connections.find(({ from, to }) => from === "B" && to === "A")?.limit).toBe(3);
});

it("limits the asking connection when removing a block joins a circle", () => {
  const original = document([">A", "A>B", "B>C", "C>A"]);
  original.connections.find(({ from }) => from === "C")!.limit = 3;
  const removed = removeBlock(original, "C");
  expect(unbounded(removed)).toBe(false);
  expect(removed.connections.find(({ from, to }) => from === "A" && to === "B")?.limit).toBe(3);
});

it("limits every circle when two paths through one block are closed together", () => {
  const open = document([">A", "A>B", "A>C", "B>D", "C>D"]);
  const closed = connect(open, "D", "A");
  expect(unbounded(closed.pipeline)).toBe(false);
  expect(closed.pipeline.connections.filter(({ limit }) => limit).map(({ from }) => from)).toEqual(["A", "A"]);
  expect(unbounded(disconnect(closed.pipeline, "D>A"))).toBe(false);
});

it("limits a circle inside a circle without using its limit for the outer way", () => {
  const first = connect(document([">A", "A>B", "B>C", "B>D", "C>D"]), "C", "B").pipeline;
  const second = connect(first, "D", "A").pipeline;
  expect(unbounded(second)).toBe(false);
  expect(second.connections.filter(({ limit }) => limit).map(({ from, to }) => `${from}>${to}`)).toEqual([
    "A>B",
    "B>C",
  ]);
});

it("chooses the asking connection nearest the real entry when a forward connection closes a circle", () => {
  const open = document([">A", "A>Exit", "B>A"]);
  open.connections.find(({ from }) => from === "A")!.on = SUCCESS;
  const closed = connect(open, "A", "B");
  expect(closed.limited).toBe("A>B");
  expect(closed.pipeline.connections.find(({ from, to }) => from === "B" && to === "A")?.limit).toBe(0);
  expect(unbounded(closed.pipeline)).toBe(false);
});

it("leaves no unbounded circle for any connection the operator is offered", () => {
  const names = ["A", "B", "C", "D"];
  const root = document([">A", "A>B", "A>C", "B>D", "C>D"]);
  const visit = (pipeline: Pipeline, left: number) => {
    if (!left) return;
    for (const from of names) {
      for (const to of names) {
        if (!canConnect(pipeline, from, to)) continue;
        const closed = connect(pipeline, from, to).pipeline;
        expect(unbounded(closed), `${from}>${to}`).toBe(false);
        visit(closed, left - 1);
      }
    }
  };
  visit(root, 3);
});
