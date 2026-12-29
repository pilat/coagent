import { expect, it } from "vitest";
import { OutputType } from "../gen/coagent/v1/coagent_pb";
import { firstLine } from "./preview";

it.each([
  ["created_at", "created_at"],
  ["_done_ now", "done now"],
  ["_private created_at", "_private created_at"],
  ["_created_at_ now", "created_at now"],
  ["__done__ now", "done now"],
])("keeps identifiers and removes paired underscore emphasis in %s", (content, expected) => {
  expect(firstLine({ type: OutputType.MESSAGE, content })).toBe(expected);
});
