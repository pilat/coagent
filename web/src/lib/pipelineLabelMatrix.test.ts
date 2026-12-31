import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { BlockKind, ConnectionOutcome, PipelineSchema, TestOperator, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { labelSize } from "../pipeline/ConnectionLine";
import { BLOCK, placed, START_MARK, startSpot } from "./pipelineLayout";
import { routes } from "./pipelineRoutes";

const on = ConnectionOutcome.SUCCESS;
const longTest = (name: string) => ({
  value: `{{${name}.json.longComparisonField}}`,
  operator: TestOperator.CONTAINS_NOT,
  against: "A comparison longer than the canvas shows",
});
const blocks = (names: string[]) => names.map((name) => ({ name, kind: BlockKind.BASH, script: "true" }));

function clearLabels(stored: Pipeline) {
  const document = stored.connections.map(({ from, to, limit }) => `${from}>${to}/${limit}`).join(", ");
  const pipeline = placed(stored);
  const drawn = routes(pipeline, labelSize);
  const cards = [
    { ...startSpot(pipeline), ...START_MARK },
    ...pipeline.blocks.map(({ position }) => ({ ...position!, ...BLOCK })),
  ];
  const labels = drawn.map(({ label }, index) => {
    const size = labelSize(pipeline.connections[index]);
    return { x: label.x - size.width / 2, y: label.y - size.height / 2, ...size };
  });
  labels.forEach((label, index) => {
    if (!label.width) return;
    for (const other of [...cards, ...labels.filter((_, i) => i !== index)]) {
      if (!other.width) continue;
      const overlaps =
        label.x < other.x + other.width && label.x + label.width > other.x &&
        label.y < other.y + other.height && label.y + label.height > other.y;
      expect(overlaps, `Label ${index} covers a label or card in ${document}`).toBe(false);
    }
  });
  return { pipeline, drawn };
}

it("keeps long labels clear when a split and a join share their sources", () => {
  clearLabels(create(PipelineSchema, {
    blocks: blocks(["Review", "Audit", "Merge", "Other"]),
    connections: [
      { to: "Review", on }, { to: "Audit", on },
      ...[["Review", "Merge"], ["Review", "Other"], ["Audit", "Merge"]].map(([from, to]) => ({
        from, to, on, test: longTest(from),
      })),
    ],
  }));
});

it("keeps a middle label below the shared bend even when its neighbours have no labels", () => {
  const { pipeline, drawn } = clearLabels(create(PipelineSchema, {
    blocks: blocks(["Review", "One", "Two", "Three"]),
    connections: [
      { to: "Review", on },
      ...["One", "Two", "Three"].map((to) => ({
        from: "Review", to, on, test: to === "Two" ? longTest("Review") : undefined,
      })),
    ],
  }));
  const label = drawn[2].label;
  const size = labelSize(pipeline.connections[2]);
  const bend = drawn[1].points[1].y;
  expect(label.y - size.height / 2).toBeGreaterThan(bend);
  expect(drawn[2].points).toHaveLength(2);
});

it("keeps full label rectangles clear in splits, joins and mixed layouts, with returns and self-loops", () => {
  const cases: { followers: number; joins: number; namedSplit: boolean }[] = [];
  for (let followers = 1; followers <= 5; followers++) {
    cases.push({ followers, joins: 0, namedSplit: true });
    for (let joins = 1; joins <= 4; joins++) cases.push({ followers, joins, namedSplit: true });
  }
  for (let followers = 1; followers <= 4; followers++) cases.push({ followers, joins: 1, namedSplit: false });
  for (const { followers, joins, namedSplit } of cases) {
    for (const returns of [0, 1, 2]) {
      const sources = Array.from({ length: followers }, (_, i) => `Source${i + 1}`);
      const targets = Array.from({ length: joins }, (_, i) => `Target${i + 1}`);
      const last = targets.at(-1) ?? sources.at(-1)!;
      const condition = (from: string, to: string) => ({
        from, to, on: ConnectionOutcome.FAILURE, test: longTest(from), limit: 3,
      });
      const connections = [
        { to: "Root", on },
        ...sources.map((to) => namedSplit ? condition("Root", to) : { from: "Root", to, on }),
        ...sources.flatMap((from) => targets.map((to) => condition(from, to))),
      ];
      if (returns) connections.push(condition(last, "Root"));
      if (returns === 2) connections.push(condition(last, last));
      clearLabels(create(PipelineSchema, {
        blocks: blocks(["Root", ...sources, ...targets]),
        connections,
      }));
    }
  }
});
