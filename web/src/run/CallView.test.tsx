import { create } from "@bufbuild/protobuf";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { GetToolCallResponseSchema, ToolCallState } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import { CallView } from "./CallView";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useState: vi.fn(react.useState) };
});
vi.mock("./useRunRead", () => ({ useRunRead: vi.fn(() => "") }));

afterEach(() => vi.restoreAllMocks());

function view(call: Parameters<typeof create<typeof GetToolCallResponseSchema>>[1], live = true) {
  vi.mocked(useState).mockReturnValueOnce([create(GetToolCallResponseSchema, call), vi.fn()]);
  return render(<CallView owner={1n} id="call" live={live} onState={() => {}} />);
}

it("shows every argument by its name, the result, and how much of each was cut", () => {
  const html = view({
    toolCall: { state: ToolCallState.COMPLETED }, arguments: JSON.stringify({ command: "make", timeout: 5 }),
    result: "built\nall of it", omittedResultBytes: 2048n,
  });
  for (const text of ["command", "make", "timeout", ">5<", "Result", "built\nall of it", "The last 2 KB are not shown."]) {
    expect(html).toContain(text);
  }
  const cut = view({ toolCall: { state: ToolCallState.COMPLETED }, arguments: '{"text": "half', omittedArgumentBytes: 10n });
  for (const text of ["Arguments", "half", "The last 10 bytes are not shown.", "It returned nothing."]) expect(cut).toContain(text);
});

it.each([
  { live: true, words: "No result yet." },
  { live: false, words: "No result was stored." },
])("says that there is no result, for good once the run has ended: $words", ({ live, words }) => {
  const html = view({ toolCall: { state: ToolCallState.PENDING }, arguments: '{"command":"make"}' }, live);
  expect(html).toContain(words);
  expect(html).toContain("make");
  expect(html).not.toContain(">Result<");
});

it("offers to copy an argument and the result", () => {
  const html = view({ toolCall: { state: ToolCallState.FAILED }, arguments: '{"command":"make"}', result: "exit 1\nfailed" });
  for (const label of ["Copy command", "Copy Result"]) expect(html).toContain(`aria-label="${label}"`);
});

it("shows an empty result's sentence without offering to copy the placeholder", () => {
  const html = view({ toolCall: { state: ToolCallState.COMPLETED }, arguments: '{"command":"make"}', result: "" });
  expect(html).toContain("It returned nothing.");
  expect(html).toContain('aria-label="Copy command"');
  expect(html.includes('aria-label="Copy Result"')).toBe(false);
});
