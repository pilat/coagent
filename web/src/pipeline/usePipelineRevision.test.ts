import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { PipelineAuthor } from "../gen/coagent/v1/coagent_pb";
import { pipelines } from "../lib/client";
import { checkedChange, savedPipelineResponse } from "../test/pipeline";
import { draftHook } from "../test/draftHook";
import { usePipelineDraft } from "./usePipelineDraft";

vi.mock("react", async (original) => ({
  ...(await original<typeof import("react")>()),
  useState: vi.fn(),
  useRef: vi.fn(),
  useMemo: vi.fn(),
  useEffect: vi.fn(),
}));
vi.mock("../lib/store", async (original) => ({
  ...(await original<typeof import("../lib/store")>()),
  emit: vi.fn(),
}));

const cleanups: (() => void)[] = [];

beforeEach(() => {
  vi.spyOn(pipelines, "listPipelines").mockResolvedValue({ pipelines: [] } as never);
  vi.spyOn(pipelines, "savePipeline").mockImplementation(async ({ pipeline }) =>
    savedPipelineResponse(pipeline, pipeline?.id || 8n, (pipeline?.revision ?? 0n) + 1n),
  );
});

afterEach(() => {
  cleanups.splice(0).forEach((close) => close());
  vi.restoreAllMocks();
});

it("saves its previously accepted content over another tab's version after Keep editing", async () => {
  let listed = { ...checkedChange(), revision: 1n };
  const view = draftHook(() => usePipelineDraft(listed));
  cleanups.push(view.close);
  view.draw().change({ ...view.draw().draft, name: "Mine" });
  await view.draw().save();
  expect(view.draw().draft.revision).toBe(2n);
  view.draw().change({ ...view.draw().draft, name: "Temporary" });
  listed = { ...view.draw().stored, name: "Theirs", revision: 3n };
  view.draw().change({ ...view.draw().draft, name: "Mine" });
  expect(view.draw().stale).toBe(true);
  view.draw().keep();
  expect(view.draw().stale).toBe(false);
  expect(view.draw().dirty).toBe(true);
  await view.draw().save();
  expect(pipelines.savePipeline).toHaveBeenCalledTimes(2);
  expect(vi.mocked(pipelines.savePipeline).mock.calls.at(-1)?.[0].pipeline).toMatchObject({
    name: "Mine",
    revision: 3n,
  });
  expect(view.draw().draft.revision).toBe(4n);
});

it("keeps the accepted foreign revision through Undo while still noticing a later version", () => {
  let listed = { ...checkedChange(), revision: 1n };
  const view = draftHook(() => usePipelineDraft(listed));
  cleanups.push(view.close);
  view.draw().change({ ...view.draw().draft, image: "node:22" }, "image");
  view.draw().change({ ...view.draw().draft, name: "Mine" }, "name");
  listed = { ...listed, name: "Theirs", revision: 2n };
  expect(view.draw().stale).toBe(true);
  view.draw().keep();
  view.draw().undo();
  expect(view.draw().draft.image).toBe("node:22");
  expect(view.draw().draft.name).toBe("Checked change");
  expect(view.draw().dirty).toBe(true);
  expect(view.draw().stale).toBe(false);
  listed = { ...listed, revision: 3n };
  expect(view.draw().stale).toBe(true);
});

it("keeps an unsaved draft through a chat save and restores the operator's version only from the clean canvas", async () => {
  const base = checkedChange();
  let listed = base;
  const view = draftHook(() => usePipelineDraft(listed));
  cleanups.push(view.close);
  view.draw().change({ ...base, name: "My draft" });
  listed = {
    ...base, name: "From chat", revision: 4n, savedBy: PipelineAuthor.PROJECT_CHAT,
    previous: { ...base, revision: 4n },
  };
  expect(view.draw().draft.name).toBe("My draft");
  expect(view.draw().stale).toBe(true);
  await view.draw().restore();
  expect(pipelines.savePipeline).not.toHaveBeenCalled();

  view.draw().discard();
  expect(view.draw().draft.name).toBe("From chat");
  await view.draw().restore();
  expect(pipelines.savePipeline).toHaveBeenCalledWith({
    workDir: base.workDir,
    pipeline: expect.objectContaining({ name: base.name, revision: 4n, schedules: base.schedules }),
  });
  expect(view.draw().stored).toMatchObject({ name: base.name, revision: 5n });
  expect(view.draw().stored.previous).toBeUndefined();
});
