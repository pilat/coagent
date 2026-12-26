import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { useEffect } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ListCommandsResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { discovery } from "./client";
import { useCommands } from "./commands";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useEffect: vi.fn() }));

const effects: (() => void | (() => void))[] = [];
const cleanups: (() => void)[] = [];

function Menu({ sid }: { sid: bigint }) {
  const list = useCommands(sid);
  return <p>{[...list.commands, ...list.skills].map((c) => c.text).join(",")}</p>;
}

// Effects run after the render, as in a browser: an update during a static render loops.
function open(sid: bigint) {
  const html = renderToStaticMarkup(<Menu sid={sid} />);
  for (const effect of effects.splice(0)) {
    const cleanup = effect();
    if (typeof cleanup === "function") cleanups.push(cleanup);
  }
  return html;
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.mocked(useEffect).mockImplementation((effect) => void effects.push(effect));
});

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it("asks again after an unavailable command list and then stops", async () => {
  const read = vi.spyOn(discovery, "listCommands")
    .mockRejectedValueOnce(new ConnectError("try again", Code.Unavailable))
    .mockResolvedValue(create(ListCommandsResponseSchema, {
      commands: [{ text: "/stop" }], skills: [{ text: "/skill read-guide" }],
    }));
  open(41n);
  await vi.advanceTimersByTimeAsync(0);
  expect(read).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(4000);
  expect(read).toHaveBeenCalledTimes(2);
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).toHaveBeenCalledTimes(2);
  expect(open(41n)).toBe("<p>/stop,/skill read-guide</p>");
});

it("keeps the list it already has while a re-read fails", async () => {
  const read = vi.spyOn(discovery, "listCommands")
    .mockResolvedValueOnce(create(ListCommandsResponseSchema, { commands: [{ text: "/stop" }] }))
    .mockRejectedValue(new ConnectError("try again", Code.Unavailable));
  open(42n);
  await vi.advanceTimersByTimeAsync(0);
  expect(open(42n)).toBe("<p>/stop</p>");
  await vi.advanceTimersByTimeAsync(4000);
  expect(read).toHaveBeenCalledTimes(3);
  expect(open(42n)).toBe("<p>/stop</p>");
});
