import { useRef, type ReactElement } from "react";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { afterEach, expect, it, vi } from "vitest";
import { pipelines } from "../../lib/client";
import { usedUp } from "../../test/run";
import { ContinueFrom } from "./ContinueFrom";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useRef: vi.fn() }));
vi.mock("../../run/RunActions", () => ({
  useAct: () => ({ act: async (call: () => Promise<unknown>) => call().then(() => true), error: "", busy: false }),
}));

afterEach(() => vi.restoreAllMocks());

type Button = ReactElement<{ loading: boolean; onClick: () => void }>;

it.each(["run end", "execution"])("releases Continue from after a new %s and submits only once while pending", async (changed) => {
  vi.mocked(useRef).mockImplementationOnce((current) => {
    const ref = { current };
    vi.mocked(useRef).mockReturnValue(ref);
    return ref;
  });
  const again = vi.spyOn(pipelines, "runAgain").mockResolvedValue({} as never);
  const onDone = vi.fn();
  const walk = usedUp();
  const draw = (answer = walk) => (ContinueFrom({ walk: answer, block: "Lint", onDone }) as ReactElement<{ children: [null, Button] }>).props.children[1];
  const first = draw();
  first.props.onClick();
  first.props.onClick();
  await vi.waitFor(() => expect(onDone).toHaveBeenCalledOnce());
  expect(again).toHaveBeenCalledExactlyOnceWith({ runId: 12n, block: "Lint" });
  expect(draw(usedUp()).props.loading).toBe(true);
  const next = usedUp();
  if (changed === "run end") next.run!.endedAt = timestampFromMs(123_000);
  else next.executions.find(({ deadEnd }) => deadEnd)!.id += 10n;
  expect(draw(next).props.loading).toBe(false);
  draw(next).props.onClick();
  expect(again).toHaveBeenCalledTimes(2);
});
