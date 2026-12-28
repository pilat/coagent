import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { SubagentSchema } from "../gen/coagent/v1/coagent_pb";
import { ancestorsOf, inTreeOrder, spawnedBy, withUnchanged } from "./useSubagents";

const subagent = (sessionId: bigint, parentId: bigint, taskCallId = "") =>
  create(SubagentSchema, { sessionId, parentId, taskCallId, description: "inspect" });

it("a task call finds its subagent by parent and call id", () => {
  const list = [subagent(3n, 1n, "same"), subagent(4n, 2n, "same"), subagent(5n, 1n, "next")];
  expect(spawnedBy(list, 1n, "same")?.sessionId).toBe(3n);
  expect(spawnedBy(list, 2n, "same")?.sessionId).toBe(4n);
  expect(spawnedBy(list, 1n, "next")?.sessionId).toBe(5n);
  expect(spawnedBy(list, 1n, "unknown")).toBeUndefined();
});

it("a new read replaces only the subagents that changed", () => {
  const held = [subagent(2n, 1n, "a"), subagent(3n, 1n, "b")];
  const list = withUnchanged(held, [subagent(2n, 1n, "a"), subagent(3n, 1n, "c"), subagent(4n, 1n)]);
  expect(list[0]).toBe(held[0]);
  expect(list[1].taskCallId).toBe("c");
  expect(list).toHaveLength(3);
});

it("subagents stand under their parent, otherwise in the daemon's order", () => {
  const list = [subagent(2n, 1n), subagent(3n, 1n), subagent(4n, 2n), subagent(5n, 4n), subagent(6n, 2n)];
  expect(inTreeOrder(list).map((s) => s.sessionId)).toEqual([2n, 4n, 5n, 6n, 3n]);
  expect(ancestorsOf(list, list[3]).map((s) => s.sessionId)).toEqual([2n, 4n]);
  expect(ancestorsOf(list, list[0])).toEqual([]);
});
