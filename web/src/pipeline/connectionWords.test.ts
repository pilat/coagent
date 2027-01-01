import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { ConnectionOutcome, ConnectionSchema, TestOperator } from "../gen/coagent/v1/coagent_pb";
import { connectionWords, joinWords, labelLines } from "./connectionWords";
import { connect } from "../lib/pipelineEdits";
import { checkedChange } from "../test/pipeline";

const { FAILURE, ALWAYS, SUCCESS } = ConnectionOutcome;
const { CONTAINS, IS_NOT } = TestOperator;

it.each([
  [{}, []],
  [{ on: FAILURE, limit: 3 }, ["On failure · at most 3 times"]],
  [{ limit: 1 }, ["At most once"]],
  [{ test: { value: "{{Review}}", operator: CONTAINS, against: "LGTM" } }, ["If Review contains LGTM"]],
  [
    { on: ALWAYS, test: { value: "{{input.kind}}", operator: IS_NOT, against: "fix" } },
    ["Always · if kind is not fix"],
  ],
  [
    { test: { value: "{{Review.json.verdict}}", operator: CONTAINS, against: "approved" }, limit: 2 },
    ["If Review.verdict contains approved", "at most 2 times"],
  ],
])("says on the canvas what a connection asks: %j", (connection, lines) => {
  expect(labelLines(create(ConnectionSchema, { on: SUCCESS, ...connection }))).toEqual(lines);
});

it("says the same in one line where nothing is drawn", () => {
  expect(connectionWords(create(ConnectionSchema, { from: "Lint", on: SUCCESS }))).toBe("On success");
  expect(
    connectionWords(create(ConnectionSchema, { from: "Lint", on: FAILURE, limit: 3 })),
  ).toBe("On failure, at most 3 times");
});

it("distinguishes starting with the run from following a block on success", () => {
  expect(connectionWords(create(ConnectionSchema, { to: "Implement", on: ConnectionOutcome.SUCCESS })))
    .toBe("When the run starts");
  expect(connectionWords(create(ConnectionSchema, { from: "Lint", to: "Push", on: ConnectionOutcome.SUCCESS })))
    .toBe("On success");
});

it("shows an empty comparison text as two quotes on the canvas", () => {
  const connection = create(ConnectionSchema, {
    from: "Lint", on: ConnectionOutcome.SUCCESS,
    test: { value: "{{Lint}}", operator: IS_NOT, against: "" },
  });
  expect(labelLines(connection)).toEqual(['If Lint is not ""']);
});

it("names the success outcome together with the full condition in the settings", () => {
  const connection = create(ConnectionSchema, {
    from: "Review", to: "Push", on: SUCCESS,
    test: { value: "{{Review}}", operator: CONTAINS, against: "approved" },
  });
  expect(connectionWords(connection)).toBe('On success, if {{Review}} contains "approved"');
});

it("keeps unknown outcomes and operators distinct from success and known tests", () => {
  const future = create(ConnectionSchema, {
    from: "Check",
    on: 42 as ConnectionOutcome,
    test: { value: "{{Check}}", operator: 42 as TestOperator, against: "ok" },
  });
  expect(connectionWords(future)).toContain("Unknown outcome 42");
  expect(connectionWords(future)).toContain("unknown comparison 42");
  const unset = create(ConnectionSchema, { from: "Check", on: SUCCESS, test: { value: "{{Check}}", against: "ok" } });
  expect(connectionWords(unset)).toContain("unknown comparison 0");
});

it("keeps the complete condition in its facts while shortening only the canvas label", () => {
  const connection = create(ConnectionSchema, {
    from: "Review",
    on: SUCCESS,
    test: { value: "{{Review.json.veryLongFieldName}}", operator: CONTAINS, against: "a long exact comparison text" },
  });
  expect(connectionWords(connection)).toContain("{{Review.json.veryLongFieldName}}");
  expect(connectionWords(connection)).toContain("a long exact comparison text");
  expect(labelLines(connection).join(" ")).toContain("…");
});

it("keeps an unset outcome equivalent to success", () => {
  const unset = create(ConnectionSchema, { from: "Lint", to: "Push" });
  expect(connectionWords(unset)).toBe("On success");
  expect(labelLines(unset)).toEqual([]);
});

it("explains when a block starts that several connections lead to, but not one that is only gone back to", () => {
  const joined = connect(checkedChange(), "Implement", "Push").pipeline;
  expect(joinWords(joined, "Push")).toContain("Push waits for Lint and Implement.");
  expect(joinWords(joined, "Push")).toContain("none has ended without leading to it");
  expect(joinWords(joined, "Lint")).toBe("");
});
