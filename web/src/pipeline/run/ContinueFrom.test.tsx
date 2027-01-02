import { Children, useRef, type ReactElement, type ReactNode } from "react";
import { create } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { afterEach, expect, it, vi } from "vitest";
import { BlockState, GetRunResponseSchema, RunState } from "../../gen/coagent/v1/coagent_pb";
import { pipelines } from "../../lib/client";
import { deadEndOf } from "../../lib/pipelineRuns";
import { usedUp } from "../../test/run";
import { ContinueFrom, FailureNote } from "./ContinueFrom";

let refusal = "";
vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useRef: vi.fn() }));
vi.mock("../../run/RunActions", () => ({
  useAct: () => ({
    act: async (call: () => Promise<unknown>) => {
      try {
        await call();
        return true;
      } catch (error) {
        refusal = (error as Error).message;
        return false;
      }
    },
    error: refusal,
    busy: false,
  }),
}));

afterEach(() => {
  refusal = "";
  vi.restoreAllMocks();
});

type Button = ReactElement<{ loading: boolean; onClick: (event: { detail: number }) => void }>;

it("links to a failed item's output only when it has the block's address", () => {
  const { FAILED, DONE } = BlockState;
  const walk = create(GetRunResponseSchema, {
    run: { id: 12n, state: RunState.FAILED },
    executions: [
      { id: 1n, block: "Each", state: FAILED, deadEnd: true },
      { id: 2n, block: "Lint", state: FAILED, deadEnd: true, groupExecutionId: 1n, item: 1 },
      { id: 3n, block: "Lint", state: DONE, groupExecutionId: 1n, item: 2 },
    ],
  });
  type About = ReactElement<{ children: ReactNode }>;
  type Text = ReactElement<{ children: [ReactElement, About] }>;
  type Note = ReactElement<{ children: [Text, ReactElement<{ from: { item: number } }>] }>;
  const draw = () => {
    const [text, action] = (FailureNote({ walk, onDone: vi.fn() }) as Note).props.children;
    expect(action.type).toBe(ContinueFrom);
    expect(action.props.from.item).toBe(1);
    return Children.toArray(text.props.children[1].props.children);
  };
  expect(draw()).toEqual([expect.stringContaining("Goes on in this run")]);
  walk.executions.pop();
  expect(draw()[0]).toMatchObject({ props: { href: "#/runs/12/block/Lint" } });
  walk.executions.push({ ...walk.executions[1], id: 3n, state: DONE, deadEnd: false, item: 2 });
  walk.executions[1].sessionId = 40n;
  expect(draw()[0]).toMatchObject({ props: { href: "#/sessions/40" } });
});

it("continues the selected item inside a group", async () => {
  vi.mocked(useRef).mockReturnValue({ current: null });
  const again = vi.spyOn(pipelines, "runAgain").mockResolvedValue({} as never);
  const walk = usedUp();
  const from = { ...deadEndOf(walk)!, groupExecutionId: 20n, item: 2 };
  const onDone = vi.fn();
  const action = ContinueFrom({ walk, from, onDone }) as ReactElement<{ children: [null, Button] }>;
  action.props.children[1].props.onClick({ detail: 1 });
  await vi.waitFor(() => expect(onDone).toHaveBeenCalledOnce());
  expect(again).toHaveBeenCalledExactlyOnceWith({ runId: 12n, block: "Lint", item: 2 });
});

it.each(["run end", "execution"])("releases Continue from after a new %s and submits only once while pending", async (changed) => {
  vi.mocked(useRef).mockImplementationOnce((current) => {
    const ref = { current };
    vi.mocked(useRef).mockReturnValue(ref);
    return ref;
  });
  const again = vi.spyOn(pipelines, "runAgain").mockResolvedValue({} as never);
  const onDone = vi.fn();
  const walk = usedUp();
  const draw = (answer = walk) => (ContinueFrom({ walk: answer, from: deadEndOf(answer)!, onDone }) as ReactElement<{ children: [null, Button] }>).props.children[1];
  const first = draw();
  first.props.onClick({ detail: 1 });
  first.props.onClick({ detail: 2 });
  await vi.waitFor(() => expect(onDone).toHaveBeenCalledOnce());
  expect(again).toHaveBeenCalledExactlyOnceWith({ runId: 12n, block: "Lint", item: 0 });
  expect(draw(usedUp()).props.loading).toBe(true);
  const next = usedUp();
  if (changed === "run end") next.run!.endedAt = timestampFromMs(123_000);
  else next.executions.find(({ deadEnd }) => deadEnd)!.id += 10n;
  expect(draw(next).props.loading).toBe(false);
  draw(next).props.onClick({ detail: 1 });
  expect(again).toHaveBeenCalledTimes(2);
});

it.each(["The run is still running", "The answer was lost"])("rereads after Continue from reports %s", async (message) => {
  vi.mocked(useRef).mockReturnValue({ current: null });
  vi.spyOn(pipelines, "runAgain").mockRejectedValue(new Error(message));
  const onDone = vi.fn();
  const draw = () => (ContinueFrom({ walk: usedUp(), from: deadEndOf(usedUp())!, onDone }) as ReactElement<{
    children: [ReactElement<{ children: string }> | null, Button];
  }>).props.children;
  draw()[1].props.onClick({ detail: 0 });
  await vi.waitFor(() => expect(onDone).toHaveBeenCalledOnce());
  const [error, button] = draw();
  expect(error?.props.children).toBe(message);
  expect(button.props.loading).toBe(false);
});

it("ignores the second click after a quick refusal and accepts a new click", async () => {
  vi.mocked(useRef).mockReturnValue({ current: null });
  const again = vi.spyOn(pipelines, "runAgain").mockRejectedValue(new Error("Continue refused"));
  const onDone = vi.fn();
  const draw = () => (ContinueFrom({ walk: usedUp(), from: deadEndOf(usedUp())!, onDone }) as ReactElement<{
    children: [ReactElement | null, Button];
  }>).props.children[1];
  draw().props.onClick({ detail: 1 });
  await vi.waitFor(() => expect(onDone).toHaveBeenCalledOnce());
  expect(draw().props.loading).toBe(false);
  draw().props.onClick({ detail: 2 });
  expect(again).toHaveBeenCalledOnce();
  draw().props.onClick({ detail: 1 });
  await vi.waitFor(() => expect(onDone).toHaveBeenCalledTimes(2));
  expect(again).toHaveBeenCalledTimes(2);
});
