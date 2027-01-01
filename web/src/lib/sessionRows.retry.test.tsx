import { create } from "@bufbuild/protobuf";
import { useEffect } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { expect, it, vi } from "vitest";
import { ListSessionDetailsResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "./client";
import { useDetails } from "./sessionRows";

const redraw = vi.hoisted(() => vi.fn());
vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useEffect: vi.fn(), useState: (initial: unknown) => [initial, vi.fn()], useReducer: () => [0, redraw] };
});

it("reads the stored details again soon after a failure, unless the page was left", async () => {
  vi.useFakeTimers();
  try {
    vi.spyOn(sessions, "listSessionDetails").mockRejectedValue(new Error("restarting"));
    let leave: void | (() => void);
    vi.mocked(useEffect).mockImplementation((effect) => { leave = effect(); });
    const open = async () => {
      renderToStaticMarkup(<Probe />);
      await vi.advanceTimersByTimeAsync(0);
    };
    await open();
    await vi.advanceTimersByTimeAsync(5000);
    expect(redraw).toHaveBeenCalledOnce();
    redraw.mockClear();
    await open();
    leave!();
    await vi.advanceTimersByTimeAsync(5000);
    expect(redraw).not.toHaveBeenCalled();
  } finally {
    vi.useRealTimers();
    vi.restoreAllMocks();
  }
});

function Probe() {
  useDetails();
  return null;
}

it("keeps a late answer from an old read out of the cached details", async () => {
  const older = create(ListSessionDetailsResponseSchema, { sessions: [{ id: 7n, title: "Older" }] });
  const newer = create(ListSessionDetailsResponseSchema, { sessions: [{ id: 8n, title: "Newer" }] });
  let answer!: (value: typeof older) => void;
  vi.spyOn(sessions, "listSessionDetails")
    .mockImplementationOnce(() => new Promise((done) => { answer = done; }))
    .mockResolvedValue(newer);
  let leave: void | (() => void);
  vi.mocked(useEffect).mockImplementation((effect) => { leave = effect(); });
  let observed: ReturnType<typeof useDetails>;
  function Reader() {
    observed = useDetails();
    return null;
  }
  try {
    renderToStaticMarkup(<Reader />);
    leave!();
    renderToStaticMarkup(<Reader />);
    await Promise.resolve();
    answer(older);
    await Promise.resolve();
    renderToStaticMarkup(<Reader />);
    expect(observed!.details).toEqual(newer.sessions);
    leave!();
  } finally {
    vi.restoreAllMocks();
  }
});
