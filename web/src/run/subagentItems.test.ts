import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { describe, expect, it } from "vitest";
import {
  SubagentMessageRole as Role,
  SubagentMessageSchema,
  SubagentRoundEnd as End,
  SubagentRoundStart as Start,
  SubagentSchema, ToolCallState
} from "../gen/coagent/v1/coagent_pb";
import { buildSubagentItems, withEarlier, withNewest, type Page, type SubagentItem } from "./subagentItems";

// Local time, so every block falls on one day and no day divider is drawn.
const at = (minute: number) => timestampFromMs(new Date(2026, 0, 5, 10, minute).getTime());

const message = (id: bigint, init: MessageInitShape<typeof SubagentMessageSchema> = {}) =>
  create(SubagentMessageSchema, { id, role: Role.ASSISTANT, text: `text ${id}`, createdAt: at(0), round: 1n, ...init });

const page = (ids: bigint[], hasMore = false): Page => ({ messages: ids.map((id) => message(id)), hasMore });
const ids = (held: Page | null) => held?.messages.map((m) => m.id);

const subagent = create(SubagentSchema, {
  sessionId: 9n,
  rounds: [
    { seq: 1n, start: Start.SPAWN, startedAt: at(0), end: End.COMPLETED, endedAt: at(5) },
    { seq: 2n, start: Start.FOLLOW_UP, startedAt: at(6), end: End.FAILED, endedAt: at(8) },
  ],
});
const build = (held: Page) => buildSubagentItems(held, subagent, "the run");
const folds = (items: SubagentItem[]) => items.filter((item) => item.k === "fold");

describe("a page of messages", () => {
  it("keeps older pages when it overlaps what is held", () => {
    const held = withNewest(page([1n, 2n, 3n], true), page([3n, 4n], true));
    expect(ids(held)).toEqual([1n, 2n, 3n, 4n]);
    expect(held.hasMore).toBe(true);
  });

  it("drops older pages when messages are missing between", () => {
    const held = withNewest(page([1n, 2n]), page([7n, 8n], true));
    expect(ids(held)).toEqual([7n, 8n]);
    expect(held.hasMore).toBe(true);
  });

  it("changes nothing when it brings nothing new", () => {
    const held = page([1n, 2n, 3n], true);
    expect(withNewest(held, page([2n, 3n], true))).toBe(held);
  });

  it("goes above only the messages it was asked for", () => {
    expect(ids(withEarlier(page([3n, 4n], true), page([1n, 2n]), 3n))).toEqual([1n, 2n, 3n, 4n]);
    expect(ids(withEarlier(page([7n, 8n], true), page([1n, 2n]), 3n))).toEqual([7n, 8n]);
  });
});

describe("a subagent's conversation", () => {
  it("leaves the results of its calls to the calls themselves", () => {
    const calls = [
      { id: "a", name: "Read", argument: "a.go" },
      { id: "b", name: "Grep", argument: "x" },
      { id: "b", name: "Glob", argument: "y" },
    ];
    const messages = [
      message(1n, { toolCalls: calls }),
      message(2n, { role: Role.TOOL, toolCallId: "a", text: "read" }),
      message(3n, { role: Role.TOOL, toolCallId: "b", text: "batch" }),
    ];
    const [fold] = folds(build({ messages, hasMore: false }));
    expect(fold.steps).toHaveLength(1);
    expect(fold.steps[0].tools.map((tool) => tool.name)).toEqual(["Read", "Grep", "Glob"]);
  });

  it("shows a result whose call is not loaded", () => {
    const result = message(2n, { role: Role.TOOL, toolCallId: "a", toolName: "Bash", toolError: true, text: "exit 1" });
    const [fold] = folds(build({ messages: [result], hasMore: true }));
    expect(fold.steps[0].tools).toEqual([{ id: "a", name: "Bash", arg: "", state: ToolCallState.FAILED }]);
  });

  it.each([
    { first: "a call", messages: [message(5n, { toolCalls: [{ id: "c", name: "Bash" }] })] },
    { first: "a result", messages: [message(5n, { role: Role.TOOL, toolCallId: "b", text: "done" }), message(6n, { toolCalls: [{ id: "c", name: "Bash" }] })] },
  ])("keeps a fold apart from an earlier page, so that what is open in it stays: $first first", ({ messages }) => {
    const held = { messages, hasMore: true };
    const earlier = { messages: [message(3n, { toolCalls: [{ id: "a", name: "Read" }] }), message(4n, { toolCalls: [{ id: "b", name: "Grep" }] })], hasMore: false };
    const [before] = folds(build(held));
    const after = folds(build(withEarlier(held, earlier, 5n)!));
    expect(after.map((fold) => fold.key)).toEqual(["f3", before.key]);
    const newest = message(7n, { toolCalls: [{ id: "d", name: "Edit" }] });
    const grown = withNewest(withEarlier(held, earlier, 5n), { messages: [...messages, newest], hasMore: true });
    expect(folds(build(grown)).map((fold) => fold.key)).toEqual(["f3", before.key]);
  });

  it("begins each round with its line and names who asked", () => {
    const messages = [
      message(1n, { role: Role.USER }),
      message(2n, { role: Role.USER }),
      message(3n, { role: Role.USER, round: 2n }),
    ];
    const items = build({ messages, hasMore: false });
    expect(items.flatMap((item) => (item.k === "round" ? [item.text] : []))).toEqual([
      "round 1 · foreground · spawned · 10:00 → 10:05 · 5m · completed",
      "round 2 · foreground · follow-up · 10:06 → 10:08 · 2m · failed",
    ]);
    expect(items.flatMap((item) => (item.k === "input" ? [item.from] : []))).toEqual([
      "Task from the run",
      "Input",
      "Follow-up from the run",
    ]);
  });

  it("does not take the first loaded input for the task while earlier ones are missing", () => {
    const [, input] = build({ messages: [message(5n, { role: Role.USER })], hasMore: true });
    expect(input).toMatchObject({ k: "input", from: "Input" });
  });

  it("marks where compaction took messages from the model", () => {
    const messages = [message(1n, { compacted: true }), message(2n, { compacted: true }), message(3n)];
    const kinds = build({ messages, hasMore: false }).map((item) => item.k);
    expect(kinds).toEqual(["round", "compaction", "answer", "answer", "answer"]);
  });
});
