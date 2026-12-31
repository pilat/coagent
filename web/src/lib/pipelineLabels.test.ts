import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { BlockKind, ConnectionOutcome, PipelineSchema, TestOperator, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { labelSize } from "../pipeline/ConnectionLine";
import { BLOCK, placed, START_MARK, startSpot } from "./pipelineLayout";
import { routes } from "./pipelineRoutes";

const on = ConnectionOutcome.SUCCESS;
const kind = BlockKind.AI;
const test = (name: string, against: string) => ({
  value: `{{${name}}}`, operator: TestOperator.CONTAINS, against,
});

function clearLabels(stored: Pipeline) {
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
    expect(drawn[index].arrow).toBe("down");
    expect(drawn[index].points.length).toBeLessThanOrEqual(4);
    for (const other of [...cards, ...labels.filter((_, i) => i !== index)]) {
      if (!other.width) continue;
      const overlaps =
        label.x < other.x + other.width && label.x + label.width > other.x &&
        label.y < other.y + other.height && label.y + label.height > other.y;
      expect(overlaps, `Label ${index} covers a card or another label`).toBe(false);
    }
    drawn.forEach(({ points }, other) => {
      if (other === index) return;
      points.slice(1).forEach((point, i) => {
        const before = points[i];
        const crosses =
          Math.min(before.x, point.x) < label.x + label.width &&
          Math.max(before.x, point.x) > label.x &&
          Math.min(before.y, point.y) < label.y + label.height &&
          Math.max(before.y, point.y) > label.y;
        expect(crosses, `Line ${other} crosses label ${index}`).toBe(false);
      });
    });
  });
  return { pipeline, drawn };
}

it("keeps both join conditions readable at their own sources, symmetrically about the target", () => {
  const { pipeline, drawn } = clearLabels(create(PipelineSchema, {
    blocks: ["Review", "Audit", "Merge"].map((name) => ({ name, kind, ai: { message: "Work" } })),
    connections: [
      { to: "Review", on }, { to: "Audit", on },
      { from: "Review", to: "Merge", on, test: test("Review", "LGTM") },
      { from: "Audit", to: "Merge", on, test: test("Audit", "LGTM") },
    ],
  }));
  const [review, audit, merge] = pipeline.blocks.map(({ position }) => position!);
  expect(drawn[2].label.x).toBe(review.x + BLOCK.width / 2);
  expect(drawn[3].label.x).toBe(audit.x + BLOCK.width / 2);
  expect(drawn[2].label.x + drawn[3].label.x).toBe(2 * merge.x + BLOCK.width);
});

it.each([
  ["{{Review.json.longComparisonField}}", "A comparison longer than the canvas shows"],
  ["{{Review}}", "LGTM"],
])("keeps three branch tests on their own straight routes without overlapping: %s", (value, against) => {
  clearLabels(create(PipelineSchema, {
    blocks: ["Review", "One", "Two", "Three"].map((name) => ({ name, kind, ai: { message: "Work" } })),
    connections: [
      { to: "Review", on },
      ...["One", "Two", "Three"].map((to) => ({
        from: "Review", to, on,
        test: {
          value,
          operator: TestOperator.CONTAINS_NOT,
          against,
        },
      })),
    ],
  }));
});
