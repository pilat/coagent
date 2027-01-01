import { create } from "@bufbuild/protobuf";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  BlockKind,
  PipelineProblemSchema,
  PipelineSchema,
  SavePipelineResponseSchema,
  type Pipeline,
  type SavePipelineResponse,
} from "../gen/coagent/v1/coagent_pb";
import { pipelines } from "../lib/client";
import { P } from "../lib/pipelines";
import { renameBlock } from "../lib/pipelineEdits";
import { checkedChange } from "../test/pipeline";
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
  loadAll: vi.fn(async () => {}),
}));

const cleanups: (() => void)[] = [];

function mounted(initial = checkedChange(), first?: Pipeline) {
  let listed = initial;
  const refresh = vi.fn();
  const hook = draftHook(() => usePipelineDraft(listed, first, refresh));
  cleanups.push(hook.close);
  return {
    ...hook,
    refresh,
    list: (next: Pipeline) => {
      listed = next;
    },
  };
}

function deferred() {
  let resolve!: (response: SavePipelineResponse) => void;
  const promise = new Promise<SavePipelineResponse>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

beforeEach(() => {
  vi.spyOn(pipelines, "listPipelines").mockResolvedValue({ pipelines: [] } as never);
  vi.spyOn(pipelines, "savePipeline").mockImplementation(async (request) =>
    create(SavePipelineResponseSchema, {
      pipeline: { ...request.pipeline, id: request.pipeline?.id || 8n, revision: 4n },
    }),
  );
});

afterEach(() => {
  cleanups.splice(0).forEach((close) => close());
  Object.assign(P, { pipelines: [], ready: false, error: "", workDirs: [] });
  vi.restoreAllMocks();
});

it("keeps edited work through an equal periodic read and ignores served-only changes", () => {
  const view = mounted();
  view.draw().change({ ...view.draw().draft, name: "My change" });
  const poll = checkedChange();
  poll.blocks[0].runningEffort = "high";
  view.list(poll);
  expect(view.draw().draft.name).toBe("My change");
  expect(view.draw().dirty).toBe(true);
  expect(view.draw().stale).toBe(false);
});

it("adopts its own save while the parent list is still old and reads again itself", async () => {
  const view = mounted();
  view.draw().change({ ...view.draw().draft, name: "Saved change" });
  await view.draw().save();
  expect(view.draw().draft.name).toBe("Saved change");
  expect(view.draw().dirty).toBe(false);
  expect(view.draw().stale).toBe(false);
  expect(view.draw().canUndo).toBe(false);
  expect(view.refresh).toHaveBeenCalledOnce();
  view.list({ ...checkedChange(), name: "Saved change", revision: 4n });
  expect(view.draw().stale).toBe(false);
});

it("makes one document when Save is pressed twice before a new pipeline answers", async () => {
  const pending = deferred();
  const call = vi.mocked(pipelines.savePipeline).mockReturnValue(pending.promise);
  const blank = create(PipelineSchema, { workDir: "/work/shop", name: "New pipeline" });
  const first = { ...checkedChange(), id: 0n, revision: 0n };
  const view = mounted(blank, first);
  const work = view.draw();
  const one = work.save();
  const two = work.save();
  expect(call).toHaveBeenCalledOnce();
  pending.resolve(create(SavePipelineResponseSchema, { pipeline: { ...first, id: 8n, revision: 1n } }));
  await Promise.all([one, two]);
  await work.save();
  expect(call).toHaveBeenCalledOnce();
  expect(view.draw().draft.id).toBe(8n);
  expect(view.draw().dirty).toBe(false);
});

it("keeps the image through save, undo and discard", async () => {
  const stored = { ...checkedChange(), image: "node:22" };
  const view = mounted(stored);
  view.draw().change({ ...view.draw().draft, image: "python:3" }, "image");
  expect(view.draw().draft.image).toBe("python:3");
  view.draw().discard();
  expect(view.draw().draft.image).toBe("node:22");
  view.draw().undo();
  expect(view.draw().draft.image).toBe("python:3");
  view.draw().undo();
  expect(view.draw().draft.image).toBe("node:22");
  view.draw().change({ ...view.draw().draft, image: "" }, "image");
  await view.draw().save();
  const request = vi.mocked(pipelines.savePipeline).mock.calls[0][0];
  expect(request.pipeline?.image).toBe("");
  expect(view.draw().draft.image).toBe("");
  expect(view.draw().canUndo).toBe(false);
});

it("discards changes to an example back to its opening draft and can undo that discard", () => {
  const blank = create(PipelineSchema, { workDir: "/work/shop", name: "New pipeline" });
  const first = { ...checkedChange(), id: 0n, revision: 0n };
  const view = mounted(blank, first);
  view.draw().change({ ...view.draw().draft, name: "My example" });
  view.draw().discard();
  expect(view.draw().draft).toEqual(first);
  expect(view.draw().dirty).toBe(true);
  view.draw().undo();
  expect(view.draw().draft.name).toBe("My example");
});

it("keeps an opening example when Undo has no earlier change", () => {
  const blank = create(PipelineSchema, { workDir: "/work/shop", name: "New pipeline" });
  const first = { ...checkedChange(), id: 0n, revision: 0n };
  const view = mounted(blank, first);
  expect(view.draw().canUndo).toBe(false);
  view.draw().undo();
  expect(view.draw().draft).toEqual(first);
  expect(view.draw().dirty).toBe(true);
});

it("keeps the submitted draft while Save is pending even if Undo is invoked", async () => {
  const pending = deferred();
  vi.mocked(pipelines.savePipeline).mockReturnValue(pending.promise);
  const view = mounted();
  view.draw().change({ ...view.draw().draft, name: "Submitted" });
  const saving = view.draw().save();
  view.draw().undo();
  expect(view.draw().draft.name).toBe("Submitted");
  pending.resolve(
    create(SavePipelineResponseSchema, { pipeline: { ...checkedChange(), name: "Submitted", revision: 4n } }),
  );
  await saving;
  expect(view.draw().draft.name).toBe("Submitted");
});

it("keeps last-save problems after editing without treating them as current", async () => {
  const problem = create(PipelineProblemSchema, { block: "Lint", text: "The program is empty." });
  vi.mocked(pipelines.savePipeline).mockResolvedValue(create(SavePipelineResponseSchema, { problems: [problem] }));
  const view = mounted();
  view.draw().change({ ...view.draw().draft, name: "Changed name" });
  await view.draw().save();
  expect(view.draw().problems).toEqual([problem]);
  expect(view.draw().problemsOld).toBe(false);
  view.draw().change({ ...view.draw().draft, image: "node:22" }, "image");
  expect(view.draw().problems).toEqual([problem]);
  expect(view.draw().problemsOld).toBe(true);
});

it("undoes a rename together with the references it changed", () => {
  const view = mounted();
  const before = checkedChange();
  view.draw().change(renameBlock(view.draw().draft, "Lint", "Code check"));
  expect(view.draw().draft.blocks[3].ai?.message).toContain("Code check");
  view.draw().undo();
  expect(view.draw().draft.blocks).toEqual(before.blocks);
  expect(view.draw().draft.connections).toEqual(before.connections);
  expect(view.draw().dirty).toBe(false);
});

it("keeps a refusal historical after editing and undoing or discarding", async () => {
  const problem = create(PipelineProblemSchema, { block: "Lint", text: "The program is empty." });
  vi.mocked(pipelines.savePipeline).mockResolvedValue(create(SavePipelineResponseSchema, { problems: [problem] }));
  const view = mounted();
  view.draw().change({ ...view.draw().draft, name: "Changed name" });
  await view.draw().save();
  view.draw().change({ ...view.draw().draft, image: "node:22" }, "image");
  view.draw().undo();
  expect(view.draw().problems).toEqual([problem]);
  expect(view.draw().problemsOld).toBe(true);
  view.draw().discard();
  expect(view.draw().problems).toEqual([problem]);
  expect(view.draw().problemsOld).toBe(true);
});

it("keeps another tab's revision until Keep editing or Load that version is chosen", () => {
  const view = mounted();
  view.draw().change({ ...view.draw().draft, name: "Mine" });
  view.list({ ...checkedChange(), name: "Theirs", revision: 4n });
  expect(view.draw().draft.name).toBe("Mine");
  expect(view.draw().stale).toBe(true);
  view.draw().keep();
  expect(view.draw().stale).toBe(false);
  view.draw().discard();
  expect(view.draw().draft.name).toBe("Theirs");
  expect(view.draw().dirty).toBe(false);
});

it("drops the refused save's error on Keep editing", async () => {
  const view = mounted();
  vi.mocked(pipelines.savePipeline).mockRejectedValueOnce(new Error("revision conflict"));
  view.draw().change({ ...view.draw().draft, name: "Mine" });
  await view.draw().save();
  expect(view.draw().error).not.toBe("");
  view.list({ ...checkedChange(), name: "Theirs", revision: 4n });
  view.draw().keep();
  expect(view.draw().error).toBe("");
});

it("refuses an unknown block kind in words without sending a lossy document", async () => {
  const stored = checkedChange();
  stored.blocks[1].kind = 99 as BlockKind;
  const view = mounted(stored);
  view.draw().change({ ...view.draw().draft, name: "Changed name" });
  await view.draw().save();
  expect(pipelines.savePipeline).not.toHaveBeenCalled();
  expect(
    view
      .draw()
      .problems.map(({ text }) => text)
      .join(" "),
  ).toMatch(/unknown|newer|cannot edit/i);
  expect(view.draw().draft.blocks[1].kind).toBe(99);
});
