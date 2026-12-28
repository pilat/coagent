import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { SlashCommandSchema } from "../gen/coagent/v1/coagent_pb";
import { keyAction } from "./composerKeys";

const stop = create(SlashCommandSchema, { text: "/stop" });
const status = create(SlashCommandSchema, { text: "/status" });
const compact = create(SlashCommandSchema, { text: "/compact", takesArguments: true });
const options = [stop, status, compact];

const press = (key: string, more: { shiftKey?: boolean; isComposing?: boolean } = {}) => ({
  key,
  shiftKey: false,
  isComposing: false,
  ...more,
});

it("sends on Enter while no list is open", () => {
  expect(keyAction(press("Enter"), "hello", [], 0)).toEqual({ kind: "send" });
});

it("accepts the highlighted command on Enter and on Tab", () => {
  expect(keyAction(press("Enter"), "/st", options, 1)).toEqual({ kind: "accept", command: status });
  expect(keyAction(press("Tab"), "/st", options, 1)).toEqual({ kind: "accept", command: status });
});

it("sends a command typed in full on Enter, unless it takes arguments or another one is highlighted", () => {
  expect(keyAction(press("Enter"), "/stop", options, 0)).toEqual({ kind: "send" });
  expect(keyAction(press("Enter"), "/compact", options, 2)).toEqual({ kind: "accept", command: compact });
  expect(keyAction(press("Enter"), "/stop", options, 1)).toEqual({ kind: "accept", command: status });
});

it("completes a command typed in full on Tab", () => {
  expect(keyAction(press("Tab"), "/stop", options, 0)).toEqual({ kind: "accept", command: stop });
});

it("moves the highlight with the arrows and wraps at both ends", () => {
  expect(keyAction(press("ArrowDown"), "/", options, 0)).toEqual({ kind: "highlight", index: 1 });
  expect(keyAction(press("ArrowDown"), "/", options, 2)).toEqual({ kind: "highlight", index: 0 });
  expect(keyAction(press("ArrowUp"), "/", options, 0)).toEqual({ kind: "highlight", index: 2 });
});

it("closes the list on Escape", () => {
  expect(keyAction(press("Escape"), "/st", options, 0)).toEqual({ kind: "close" });
});

it("leaves Shift+Enter to the browser, with and without a list", () => {
  expect(keyAction(press("Enter", { shiftKey: true }), "hello", [], 0)).toBeNull();
  expect(keyAction(press("Enter", { shiftKey: true }), "/st", options, 0)).toBeNull();
});

it.each(["ArrowDown", "ArrowUp", "Escape", "Tab", "a"])("leaves %s to the browser while no list is open", (key) => {
  expect(keyAction(press(key), "hello", [], 0)).toBeNull();
});

it.each(["Enter", "Tab", "ArrowDown", "Escape"])("does nothing on %s while a word is being composed", (key) => {
  expect(keyAction(press(key, { isComposing: true }), "/st", options, 0)).toBeNull();
  expect(keyAction(press(key, { isComposing: true }), "hello", [], 0)).toBeNull();
});
