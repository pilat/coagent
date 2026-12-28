import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { expect, it } from "vitest";
import {
  SubagentRoundEnd as End,
  SubagentRoundSchema,
  SubagentRoundStart as Start,
  SubagentSchema,
} from "../gen/coagent/v1/coagent_pb";
import { roundLine, span, subagentName } from "./rounds";

const at = (hour: number, minute: number) => timestampFromMs(new Date(2026, 0, 5, hour, minute).getTime());

const round = (init: MessageInitShape<typeof SubagentRoundSchema>) =>
  create(SubagentRoundSchema, {
    seq: 2n,
    start: Start.FOLLOW_UP,
    startedAt: at(21, 23),
    end: End.COMPLETED,
    endedAt: at(21, 33),
    ...init,
  });

it("a round's line says how it started, how long it took and how it ended", () => {
  expect(roundLine([round({})], 2n)).toBe("round 2 · foreground · follow-up · 21:23 → 21:33 · 10 m · completed");
  expect(roundLine([round({ end: End.FAILED, incomplete: true })], 2n)).toBe(
    "round 2 · foreground · follow-up · 21:23 → 21:33 · 10 m · failed, incomplete",
  );
  expect(roundLine([], 2n)).toBe("round 2");
});

it("a round names what was never recorded", () => {
  const lost = round({ start: Start.UNRECORDED, startedAt: undefined, end: End.UNRECORDED, endedAt: undefined });
  expect(roundLine([lost], 2n)).toBe(
    "round 2 · foreground · start not recorded · start time not recorded → end time not recorded · end not recorded",
  );
});

it("names a round's recorded background mode", () => {
  expect(roundLine([round({ background: true })], 2n)).toContain("round 2 · background ·");
});

it("a round in progress has no length in its line", () => {
  expect(span(round({ end: End.OPEN, endedAt: undefined }))).toBe("21:23 → now");
});

it("a subagent goes by its description, then by its agent type", () => {
  expect(subagentName(create(SubagentSchema, { description: "inspect", agentType: "explore" }))).toBe("inspect");
  expect(subagentName(create(SubagentSchema, { agentType: "explore" }))).toBe("explore");
  expect(subagentName(create(SubagentSchema, {}))).toBe("subagent");
});
