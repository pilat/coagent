import { create } from "@bufbuild/protobuf";
import { ConnectError, Code } from "@connectrpc/connect";
import { beforeEach, expect, it, vi } from "vitest";
import { ListPipelinesResponseSchema, StartRunResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../test/pipeline";
import { pipelines } from "./client";
import { runStart } from "./startRun";

vi.mock("./client", async (original) => ({
  ...await original<typeof import("./client")>(),
  pipelines: { listPipelines: vi.fn(), startRun: vi.fn() },
}));

const pipeline = checkedChange();
const inputs = { task: "A change\nwith two lines" };
beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(pipelines.listPipelines).mockResolvedValue(create(ListPipelinesResponseSchema, { pipelines: [pipeline] }));
  vi.mocked(pipelines.startRun).mockResolvedValue(create(StartRunResponseSchema, { runId: 12n }));
});

it("replays the exact Start after a lost answer without checking the pipeline", async () => {
  const form = runStart();
  vi.mocked(pipelines.startRun).mockRejectedValueOnce(new ConnectError("Lost answer", Code.Unavailable));
  await expect(form.send(pipeline, inputs)).rejects.toThrow("Lost answer");
  vi.mocked(pipelines.listPipelines).mockResolvedValue(create(ListPipelinesResponseSchema));
  await expect(form.send(pipeline, inputs)).resolves.toEqual({ id: "12" });
  const [first, second] = vi.mocked(pipelines.startRun).mock.calls;
  expect(first[0].inputs).toEqual(inputs);
  expect(first[0].idempotencyKey).toBeTruthy();
  expect(second[0]).toEqual(first[0]);
  expect(pipelines.listPipelines).toHaveBeenCalledOnce();
});

it.each([Code.FailedPrecondition, Code.InvalidArgument])("checks the pipeline again after a definite refusal (%s)", async (code) => {
  const form = runStart();
  vi.mocked(pipelines.startRun).mockRejectedValueOnce(new ConnectError("Refused", code));
  await expect(form.send(pipeline, inputs)).rejects.toThrow("Refused");
  await expect(form.send(pipeline, inputs)).resolves.toEqual({ id: "12" });
  expect(pipelines.listPipelines).toHaveBeenCalledTimes(2);
});

it("a changed input makes a new key", async () => {
  const form = runStart();
  vi.mocked(pipelines.startRun).mockRejectedValueOnce(new ConnectError("Lost answer", Code.Unavailable));
  await expect(form.send(pipeline, inputs)).rejects.toThrow();
  form.change();
  await form.send(pipeline, { task: "Changed input" });
  const [first, second] = vi.mocked(pipelines.startRun).mock.calls;
  expect(second[0].idempotencyKey).not.toBe(first[0].idempotencyKey);
  await form.send(pipeline, { task: "Changed input" });
  expect(vi.mocked(pipelines.startRun).mock.calls[2][0].idempotencyKey).not.toBe(second[0].idempotencyKey);
});

it("checks the stored pipeline before starting and returns changes for review", async () => {
  const form = runStart();
  const newer = { ...pipeline, name: "Changed elsewhere" };
  vi.mocked(pipelines.listPipelines).mockResolvedValue(create(ListPipelinesResponseSchema, { pipelines: [newer] }));
  await expect(form.send(pipeline, inputs)).resolves.toMatchObject({ changed: newer });
  expect(pipelines.startRun).not.toHaveBeenCalled();
});

it("reports removal of the shown pipeline without returning a replacement list", async () => {
  const remaining = { ...pipeline, id: pipeline.id + 1n, name: "Another pipeline" };
  vi.mocked(pipelines.listPipelines).mockResolvedValue(create(ListPipelinesResponseSchema, { pipelines: [remaining] }));
  await expect(runStart().send(pipeline, inputs)).resolves.toEqual({ removed: true });
  expect(pipelines.startRun).not.toHaveBeenCalled();
});
