import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { ConnectionOutcome, ConnectionSchema, TestOperator } from "../gen/coagent/v1/coagent_pb";
import { connectionWords, labelLines } from "./connectionWords";

const { FAILURE, ALWAYS } = ConnectionOutcome;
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
  expect(labelLines(create(ConnectionSchema, connection))).toEqual(lines);
});

it("says the same in one line where nothing is drawn", () => {
  expect(connectionWords(create(ConnectionSchema, { from: "Lint" }))).toBe("On success");
  expect(
    connectionWords(create(ConnectionSchema, { from: "Lint", on: FAILURE, limit: 3 })),
  ).toBe("On failure, at most 3 times");
});

it("distinguishes starting with the run from following a block on success", () => {
  expect(connectionWords(create(ConnectionSchema, { to: "Implement" }))).toBe("When the run starts");
  expect(connectionWords(create(ConnectionSchema, { from: "Lint", to: "Push" }))).toBe("On success");
});

it("names the success outcome together with the full condition in the settings", () => {
  const connection = create(ConnectionSchema, {
    from: "Review", to: "Push", test: { value: "{{Review}}", operator: CONTAINS, against: "approved" },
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
  const unset = create(ConnectionSchema, { from: "Check", test: { value: "{{Check}}", against: "ok" } });
  expect(connectionWords(unset)).toContain("unknown comparison 0");
});

it("keeps the complete condition in its facts while shortening only the canvas label", () => {
  const connection = create(ConnectionSchema, {
    from: "Review",
    test: { value: "{{Review.json.veryLongFieldName}}", operator: CONTAINS, against: "a long exact comparison text" },
  });
  expect(connectionWords(connection)).toContain("{{Review.json.veryLongFieldName}}");
  expect(connectionWords(connection)).toContain("a long exact comparison text");
  expect(labelLines(connection).join(" ")).toContain("…");
});
