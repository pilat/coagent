import { Code, ConnectError } from "@connectrpc/connect";
import { useEffect } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it, vi } from "vitest";
import { useReread } from "./useReread";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useEffect: vi.fn() }));
let cleanup: (() => void) | undefined;

function Probe({ read }: { read: (signal: AbortSignal) => Promise<boolean> }) {
  useReread(read, []);
  return null;
}

afterEach(() => {
  cleanup?.();
  cleanup = undefined;
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it("backs off after failures, caps the delay, and resets after a successful read", async () => {
  vi.useFakeTimers();
  let effect!: () => void | (() => void);
  vi.mocked(useEffect).mockImplementation((next) => { effect = next; });
  const read = vi.fn().mockRejectedValue(new Error("Offline"));
  renderToStaticMarkup(<Probe read={read} />);
  cleanup = effect() || undefined;
  await vi.advanceTimersByTimeAsync(0);
  for (const delay of [4000, 8000, 15000, 15000]) {
    const calls = read.mock.calls.length;
    await vi.advanceTimersByTimeAsync(delay - 1);
    expect(read).toHaveBeenCalledTimes(calls);
    await vi.advanceTimersByTimeAsync(1);
    expect(read).toHaveBeenCalledTimes(calls + 1);
  }
  read.mockResolvedValueOnce(true);
  await vi.advanceTimersByTimeAsync(15000);
  read.mockRejectedValue(new Error("Offline again"));
  const calls = read.mock.calls.length;
  await vi.advanceTimersByTimeAsync(3999);
  expect(read).toHaveBeenCalledTimes(calls);
  await vi.advanceTimersByTimeAsync(1);
  expect(read).toHaveBeenCalledTimes(calls + 1);
  await vi.advanceTimersByTimeAsync(3999);
  expect(read).toHaveBeenCalledTimes(calls + 1);
  await vi.advanceTimersByTimeAsync(1);
  expect(read).toHaveBeenCalledTimes(calls + 2);
});

it("does not retry a refusal", async () => {
  vi.useFakeTimers();
  let effect!: () => void | (() => void);
  vi.mocked(useEffect).mockImplementation((next) => { effect = next; });
  const read = vi.fn().mockRejectedValue(new ConnectError("Refused", Code.FailedPrecondition));
  renderToStaticMarkup(<Probe read={read} />);
  cleanup = effect() || undefined;
  await vi.advanceTimersByTimeAsync(60000);
  expect(read).toHaveBeenCalledOnce();
});
