import { create } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { describe, expect, it } from "vitest";
import { InputSender, OutputKind, OutputRowSchema, OutputType, SessionInputSchema, ToolCallSchema, ToolCallState } from "../gen/coagent/v1/coagent_pb";
import type { LocalMsg } from "../lib/store";
import { buildItems, parseStep, toolOf, type Item, callsOf } from "./items";

// Local time, so every block falls on one day and no day divider is drawn.
const T0 = new Date(2026, 0, 5, 10, 0).getTime();
const ms = (min: number) => T0 + min * 60_000;

const row = (id: bigint, min: number, extra: { type?: OutputType; kind?: OutputKind; inputId?: bigint } = {}) =>
  create(OutputRowSchema, {
    id,
    type: OutputType.MESSAGE,
    kind: OutputKind.ANSWER,
    content: `row ${id}`,
    createdAt: timestampFromMs(ms(min)),
    ...extra,
  });

const input = (id: bigint, min: number) =>
  create(SessionInputSchema, { id, text: `input ${id}`, receivedAt: timestampFromMs(ms(min)), sender: InputSender.HUMAN });

const sent = (ikey: string, after: bigint, min: number): LocalMsg => ({
  ikey,
  text: ikey,
  at: ms(min),
  after: String(after),
  status: "sending",
});

const keys = (items: Item[]) => items.map((x) => x.key);
const none = new Set<bigint>();

describe("a step's calls", () => {
  it("come from the row, with the trail cut from its text", () => {
    const step = create(OutputRowSchema, {
      content: "Checking the files.\n\n→ old text: `do not parse me`\n",
      toolCalls: [{ id: "call:/1", name: "Read", argument: "src/main.go", state: ToolCallState.COMPLETED }],
    });
    expect(parseStep(step)).toEqual({
      text: "Checking the files.", tools: [{ id: "call:/1", name: "Read", arg: "src/main.go", state: ToolCallState.COMPLETED }],
    });
    expect(parseStep(create(OutputRowSchema, { content: "→ Read: `legacy`" })).tools).toEqual([]);
  });

  it("have the state that the daemon says", () => {
    for (const state of [ToolCallState.UNSPECIFIED, ToolCallState.PENDING, ToolCallState.COMPLETED, ToolCallState.FAILED]) {
      const call = create(ToolCallSchema, { id: "c", name: "Bash", argument: "error failed exit 1", state });
      expect(toolOf(call).state).toBe(state);
    }
  });
});

describe("buildItems", () => {
  it("keeps a sent file between two steps as its own block", () => {
    const file = row(2n, 1, { kind: OutputKind.NOTICE });
    file.file = { $typeName: "coagent.v1.File", path: "/sent-files/report.pdf", sizeBytes: 12n };
    const items = buildItems([
      row(1n, 0, { kind: OutputKind.STEP }), file, row(3n, 2, { kind: OutputKind.STEP }),
    ], [], [], none, 0, null);
    expect(keys(items)).toEqual(["f1", "r2", "f3"]);
    expect(items[1]).toMatchObject({ k: "row", row: file });
  });

  it("merges inputs and rows by time, an input at a row's instant first", () => {
    const items = buildItems([row(1n, 0), row(2n, 2), row(3n, 3)], [input(7n, 1), input(8n, 3)], [], none, 0, null);
    expect(keys(items)).toEqual(["r1", "i7", "r2", "i8", "r3"]);
  });

  it("prints a time only where the minute changes", () => {
    const items = buildItems([row(1n, 0), row(2n, 0.5), row(3n, 1)], [], [], none, 0, null);
    expect(items.map((x) => (x.k === "row" ? x.at : null))).toEqual(["10:00", "", "10:01"]);
  });

  it("draws nothing older than the floor", () => {
    const items = buildItems([row(1n, 0), row(2n, 2)], [input(7n, 1), input(8n, 3)], [], none, ms(1.5), null);
    expect(keys(items)).toEqual(["r2", "i8"]);
  });

  it("puts New above the first row past the read mark, below the input that asked", () => {
    const rows = [row(1n, 0), row(2n, 2), row(3n, 3)];
    expect(keys(buildItems(rows, [input(7n, 1)], [], none, 0, 1n))).toEqual(["r1", "i7", "new", "r2", "r3"]);
  });

  it("draws New once, and not when nothing is unread or nothing is above it", () => {
    const rows = [row(1n, 0), row(2n, 2), row(3n, 3)];
    expect(keys(buildItems(rows, [], [], none, 0, 2n)).filter((k) => k === "new")).toHaveLength(1);
    expect(keys(buildItems(rows, [], [], none, 0, 3n))).not.toContain("new");
    expect(keys(buildItems(rows, [], [], none, 0, null))).not.toContain("new");
    expect(keys(buildItems(rows, [], [], none, 0, 0n))).not.toContain("new");
  });

  it("puts New above a fold of step rows", () => {
    const rows = [row(1n, 0), row(2n, 1, { kind: OutputKind.STEP }), row(3n, 2, { kind: OutputKind.STEP })];
    expect(keys(buildItems(rows, [], [], none, 0, 1n))).toEqual(["r1", "new", "f2"]);
  });

  it("hides the host's copy of a sent message while its input is drawn", () => {
    const rows = [row(1n, 0), row(2n, 1, { inputId: 7n })];
    expect(keys(buildItems(rows, [input(7n, 1)], [], none, 0, null))).toEqual(["r1", "i7"]);
    // Below the floor the input is not drawn, so its copy stands in for it.
    expect(keys(buildItems(rows, [input(7n, 0.5)], [], none, ms(0.75), null))).toEqual(["r2"]);
  });

  it("places a local send after the row that was newest when it was sent, whatever its clock says", () => {
    const rows = [row(1n, 0), row(2n, 5), row(3n, 6)];
    expect(keys(buildItems(rows, [], [sent("a", 1n, 30)], none, 0, null))).toEqual(["r1", "ya", "r2", "r3"]);
    expect(keys(buildItems(rows, [], [sent("a", 3n, -30)], none, 0, null))).toEqual(["r1", "r2", "r3", "ya"]);
    expect(keys(buildItems(rows, [], [sent("a", 0n, 30)], none, 0, null))).toEqual(["ya", "r1", "r2", "r3"]);
  });

  it("orders local sends by the row they follow, then by when they were sent", () => {
    const rows = [row(1n, 0), row(2n, 5)];
    const mine = [sent("c", 2n, 1), sent("b", 1n, 9), sent("a", 1n, 8)];
    expect(keys(buildItems(rows, [], mine, none, 0, null))).toEqual(["r1", "ya", "yb", "r2", "yc"]);
  });

  it("draws a local send just above the next message, below a lifecycle mark before it", () => {
    const rows = [row(1n, 0), row(2n, 1, { type: OutputType.SESSION_CLOSED, kind: OutputKind.NOTICE }), row(3n, 2)];
    expect(keys(buildItems(rows, [], [sent("a", 1n, 0)], none, 0, null))).toEqual(["r1", "r2", "ya", "r3"]);
  });
});

it("takes the lines of a batch, which share one id, for one call", () => {
  const line = (id: string, name: string) => ({ id, name, arg: "", state: ToolCallState.COMPLETED });
  const [read, grep, glob] = [line("a", "Read"), line("b", "Grep"), line("b", "Glob")];
  expect(callsOf([read, grep, glob])).toEqual([[read], [grep, glob]]);
  expect(callsOf([])).toEqual([]);
});
