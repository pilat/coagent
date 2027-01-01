import { create } from "@bufbuild/protobuf";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { GetBackgroundProcessOutputResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { useRunRead } from "./useRunRead";
import { render } from "../test/render";
import { ProcessOutput } from "./ProcessOutput";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useState: vi.fn(react.useState) };
});
vi.mock("./useRunRead", () => ({ useRunRead: vi.fn(() => "") }));
afterEach(() => vi.restoreAllMocks());

it("explains the box start and offers an explicit read for any non-live run", () => {
  const html = render(<ProcessOutput sessionId={1n} id="process" live={false} ended />);
  expect(html).toContain("starts its project&#x27;s box");
  expect(html).toContain("Read the output");
  expect(html).not.toContain("Loading output…");
  expect(html).toContain("process");
});

it("names the process and shows a pending repeat read after an error", () => {
  vi.mocked(useState).mockReturnValueOnce([2, vi.fn()]).mockReturnValueOnce([null, vi.fn()])
    .mockReturnValueOnce([true, vi.fn()]);
  vi.mocked(useRunRead).mockReturnValueOnce("Earlier read failed");
  const html = render(<ProcessOutput sessionId={1n} id="sample-process" live={false} ended />);
  expect(html).toContain("sample-process");
  expect(html).toContain("Loading output…");
  expect(html).not.toContain("Earlier read failed");
});

it("offers an explicit output read for a resting session", () => {
  const html = render(<ProcessOutput sessionId={1n} id="process" live={false} ended={false} resting />);
  expect(html).not.toContain("Loading output…");
  expect(html).toContain("Read the output");
  expect(html).toContain("starts its project&#x27;s box");
});

it("waits for the session's state without offering an output read", () => {
  const html = render(<ProcessOutput sessionId={1n} id="process" live={false} ended={false} />);
  expect(html).toContain("Loading output…");
  expect(html).not.toContain("Read the output");
});

it("draws a running process pane of an ended run as idle", () => {
  const got = create(GetBackgroundProcessOutputResponseSchema, { process: { id: "process", state: "running" } });
  vi.mocked(useState).mockReturnValueOnce([0, vi.fn()]).mockReturnValueOnce([got, vi.fn()]);
  const html = render(<ProcessOutput sessionId={1n} id="process" live={false} ended />);
  expect(html.match(/data-tone="([^"]+)"/)?.[1]).toBe("idle");
  expect(html).toContain(">Running</span>");
});
