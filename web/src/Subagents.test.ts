import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { SubagentSchema } from "./gen/coagent/v1/coagent_pb";
import { spawnedBy } from "./Subagents";

it("a task call finds its subagent by parent and call id", () => {
  const list = [
    create(SubagentSchema, { sessionId: 3n, parentId: 1n, taskCallId: "same", description: "inspect" }),
    create(SubagentSchema, { sessionId: 4n, parentId: 2n, taskCallId: "same", description: "inspect" }),
    create(SubagentSchema, { sessionId: 5n, parentId: 1n, taskCallId: "next", description: "inspect" }),
  ];
  expect(spawnedBy(list, "1", "same")).toBe("3");
  expect(spawnedBy(list, "2", "same")).toBe("4");
  expect(spawnedBy(list, "1", "next")).toBe("5");
  expect(spawnedBy(list, "1", "unknown")).toBe("");
});
