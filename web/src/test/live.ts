import { create } from "@bufbuild/protobuf";
import { vi } from "vitest";
import {
  ListModelsResponseSchema,
  ListPipelinesResponseSchema,
  ListProjectsResponseSchema,
  ListRunsResponseSchema,
  ListSessionsResponseSchema,
  StreamSessionEventsResponseSchema,
} from "../gen/coagent/v1/coagent_pb";

let leave: (() => void) | undefined;
let forget: (() => void) | undefined;

export async function closeLivePage() {
  leave?.();
  forget?.();
  await vi.advanceTimersByTimeAsync(0);
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.resetModules();
  localStorage.clear();
}

export const ready = () => create(StreamSessionEventsResponseSchema, { sessionId: 0n });
export const stopped = (signal?: AbortSignal) => new Promise<void>((done) => {
  if (signal?.aborted) done();
  else signal?.addEventListener("abort", () => done(), { once: true });
});

export async function livePage() {
  vi.useFakeTimers();
  vi.resetModules();
  const auth = await import("../lib/token");
  auth.forgetToken();
  forget = auth.forgetToken;
  const api = await import("../lib/client");
  const store = await import("../lib/store");
  const { startLive } = await import("../lib/live");
  const projects = vi.spyOn(api.discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema));
  const pipelines = vi.spyOn(api.pipelines, "listPipelines").mockResolvedValue(create(ListPipelinesResponseSchema));
  vi.spyOn(api.pipelines, "listRuns").mockResolvedValue(create(ListRunsResponseSchema));
  const sessions = vi.spyOn(api.sessions, "listSessions").mockResolvedValue(create(ListSessionsResponseSchema, {
    sessions: [{ id: 7n, title: "Ready" }],
  }));
  const models = vi.spyOn(api.discovery, "listModels").mockResolvedValue(create(ListModelsResponseSchema));
  const stream = vi.spyOn(api.output, "streamSessionEvents").mockImplementation(async function* (_request, options) {
    yield ready();
    await stopped(options?.signal);
  });
  const mount = () => {
    leave = startLive();
    return leave;
  };
  const { P } = await import("../lib/pipelines");
  return { auth, store, mount, projects, pipelines, P, sessions, models, stream };
}

