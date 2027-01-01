import { useEffect, useState, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { sessions } from "../lib/client";
import { storedRoot } from "../lib/sessionRows";
import { S, type Root } from "../lib/store";
import { StopButton } from "./StopButton";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useState: vi.fn(), useEffect: vi.fn(), useRef: (current: unknown) => ({ current }),
}));

type Button = ReactElement<{ loading: boolean; children: ReactNode; onClick: (event: { detail: number }) => void }>;

const refusal = vi.hoisted(() => ({ text: "" }));
const press = vi.fn();
vi.mock("./RunActions", () => ({
  useAct: () => ({ act: async (call: () => Promise<unknown>) => call().then(() => true, () => false), error: refusal.text }),
}));

function stopOf(root: Root, pressed = false): Button {
  vi.mocked(useState).mockReturnValue([pressed, press]);
  return (StopButton({ root, inRow: true }) as ReactElement<{ children: Button }>).props.children;
}

afterEach(() => {
  S.roots.clear();
  vi.restoreAllMocks();
  press.mockReset();
});

it.each([0, 1])("accepts a row Stop click with detail %s", (detail) => {
  const root = { ...storedRoot(7n), over: false };
  S.roots.set(root.key, root);
  const stop = vi.spyOn(sessions, "stopSession").mockResolvedValue({} as never);
  stopOf(root).props.onClick({ detail });
  expect(stop).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n });
});

it("does not stop the next row with the second click after Working loses a run", () => {
  const first = { ...storedRoot(7n), over: false };
  const second = { ...storedRoot(8n), over: false };
  S.roots.set(first.key, first);
  S.roots.set(second.key, second);
  const stop = vi.spyOn(sessions, "stopSession").mockResolvedValue({} as never);
  stopOf(first).props.onClick({ detail: 1 });
  S.roots.delete(first.key);
  stopOf(second).props.onClick({ detail: 2 });
  expect(stop).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n });
  stopOf(second).props.onClick({ detail: 0 });
  expect(stop.mock.calls).toEqual([[{ sessionId: 7n }], [{ sessionId: 8n }]]);
});

it("shows that it was pressed until the run stops or the stop is refused", async () => {
  const root = { ...storedRoot(7n), over: false };
  expect(stopOf(root).props.loading).toBe(false);
  expect(stopOf(root, true).props.loading).toBe(true);
  expect(stopOf({ ...root, status: "stopping" }).props.loading).toBe(true);
  const stop = vi.spyOn(sessions, "stopSession").mockResolvedValue({} as never);
  stopOf(root).props.onClick({ detail: 1 });
  await vi.waitFor(() => expect(stop).toHaveBeenCalled());
  await new Promise((done) => setTimeout(done));
  expect(press.mock.calls).toEqual([[true]]);
  stop.mockRejectedValueOnce(new Error("not now"));
  stopOf(root).props.onClick({ detail: 1 });
  await vi.waitFor(() => expect(press.mock.calls).toEqual([[true], [true], [false]]));
});

it("keeps a refusal in sight beside the button, where it moves no row", () => {
  const tooltip = () => StopButton({ root: { ...storedRoot(7n), over: false }, inRow: true }).props as { opened?: boolean; label: string };
  vi.mocked(useState).mockReturnValue([false, press]);
  expect(tooltip()).toMatchObject({ opened: undefined, label: "Stop the current work. The session stays open." });
  refusal.text = "not now";
  expect(tooltip()).toMatchObject({ opened: true, label: "Not stopped: not now" });
  refusal.text = "";
});

it("gives Stop back after ten seconds when new work keeps the run Working", async () => {
  vi.useFakeTimers();
  let leave: void | (() => void);
  vi.mocked(useEffect).mockImplementationOnce((effect) => { leave = effect(); });
  try {
    stopOf({ ...storedRoot(7n), over: false }, true);
    await vi.advanceTimersByTimeAsync(9999);
    expect(press).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    expect(press).toHaveBeenCalledExactlyOnceWith(false);
    leave!();
  } finally {
    vi.useRealTimers();
  }
});
